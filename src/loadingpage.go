package main

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"sync"
	"time"
)

const loadingPageRetryInterval = 250 * time.Millisecond
const loadingPageStartupGrace = 10 * time.Second
var startTime = time.Now()

// LoadingServer serves a "Loading, please wait" page on a subset of a group's
// ports while a wakeTrigger=web group is off, releasing the ports as soon as
// the group starts so the service containers can bind them.
type LoadingServer struct {
	group LazyGroup

	onWake func() // called in a goroutine when the page is hit; starts the containers

	mu        sync.Mutex
	serving   bool
	woken     bool // a start decision has already been made this off-session
	listeners []net.Listener
	done      chan struct{}
}

// JS reload chain: first reload after StartupWait, then every 3 seconds;
// the "woken" query param keeps the two delays distinct across reloads.
var loadingPageTemplate = template.Must(template.New("loadingpage").Parse(`<!DOCTYPE html>
<html>
<head>
<title>{{.GroupName}}</title>
<meta charset="utf-8">
<script>
(function() {
	var firstDelay = {{.StartupWait}};
	var reloadDelay = 3;
	var delay = location.search.includes("woken=1") ? reloadDelay : firstDelay;
	setTimeout(function() {
		window.location.replace(window.location.pathname + "?woken=1");
	}, delay * 1000);
})();
</script>
</head>
<body>
<h1>{{.GroupName}} is starting, please wait.</h1>
<p>This service is currently loading.</p>
</body>
</html>
`))

type loadingPageData struct {
	GroupName   string
	StartupWait int
}

func newLoadingServer(lg LazyGroup) *LoadingServer {
	return &LoadingServer{group: lg}
}

// serve binds the configured ports (with retry) and starts the accept loops.
func (ls *LoadingServer) serve() {
	if ls == nil {
		return
	}
	ls.mu.Lock()
	if ls.serving || ls.woken || time.Since(startTime) < loadingPageStartupGrace {
		ls.mu.Unlock()
		return
	}
	ls.serving = true
	ls.done = make(chan struct{})
	done := ls.done
	ports := make([]uint16, len(ls.group.loadingPagePorts))
	copy(ports, ls.group.loadingPagePorts)
	ls.mu.Unlock()

	for _, port := range ports {
		go ls.listenAndAccept(port, done)
	}
}

func (ls *LoadingServer) reset() {
	if ls == nil {
		return
	}
	ls.mu.Lock()
	defer ls.mu.Unlock()
	ls.woken = false
}

func (ls *LoadingServer) tryStart() bool {
	if ls == nil {
		return true
	}
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if ls.woken || !ls.serving {
		return false
	}
	ls.woken = true
	ls.serving = false
	close(ls.done)
	for _, l := range ls.listeners {
		l.Close()
	}
	ls.listeners = nil
	debugLogger.Println("[" + ls.group.groupName + "] released loading page port(s)")
	return true
}

func (ls *LoadingServer) listenAndAccept(port uint16, done chan struct{}) {
	addr := fmt.Sprintf(":%d", port)
	var l net.Listener
	for {
		var err error
		l, err = net.Listen("tcp", addr)
		if err == nil {
			break
		}
		debugLogger.Println("["+ls.group.groupName+"] loading page could not bind", addr, "yet:", err)
		select {
		case <-done:
			return
		case <-time.After(loadingPageRetryInterval):
		}
	}

	ls.mu.Lock()
	if !ls.serving {
		// stopped while we were retrying
		ls.mu.Unlock()
		l.Close()
		return
	}
	ls.listeners = append(ls.listeners, l)
	ls.mu.Unlock()

	infoLogger.Println("["+ls.group.groupName+"] serving loading page on port", port)
	if err := http.Serve(l, ls.handler()); err != nil && !errors.Is(err, net.ErrClosed) {
		debugLogger.Println("["+ls.group.groupName+"] loading page listener on port", port, "stopped:", err)
	}
}

func (ls *LoadingServer) handler() http.Handler {
	var page bytes.Buffer
	data := loadingPageData{
		GroupName:   ls.group.groupName,
		StartupWait: ls.group.loadingPageStartupWait,
	}
	if err := loadingPageTemplate.Execute(&page, data); err != nil {
		check(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ls.mu.Lock()
		serving := ls.serving
		ls.mu.Unlock()
		if !serving {
			// group already woken; drop stale keep-alive connections so the
			// browser retries on a fresh one and reaches the service
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					conn.Close()
				}
			}
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// the service will serve this port once it's up; a cached copy would shadow it
		w.Header().Set("Cache-Control", "no-store")
		w.Write(page.Bytes())
		// start containers in the background so the response isn't delayed
		if ls.tryStart() && ls.onWake != nil {
			go ls.onWake()
		}
	})
}
