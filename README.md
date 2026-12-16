# Lazytainer - Lazy Load Containers

Putting your containers to sleep
[![Docker Release](https://github.com/vmorganp/Lazytainer/actions/workflows/release.yml/badge.svg)](https://github.com/vmorganp/Lazytainer/actions/workflows/release.yml)

---


Wake them up by going to their page:

https://github.com/user-attachments/assets/0665218e-b690-4066-9322-442a270d8d18

Or by giving them any generic network traffic:

https://github.com/vmorganp/Lazytainer/assets/31448722/91af5528-6fee-4837-b4d8-11c03e792e94

## Quick Explanation

Monitors network traffic to containers. If there is traffic, the container runs, otherwise the container is stopped/paused. for more details check out the [Configuration](##Configuration) section.

## Want to test it?

1. Clone the project
   ```
   git clone https://github.com/vmorganp/Lazytainer
   cd Lazytainer
   ```
2. Start the stack
   ```sh
   # if "docker compose" doesn't work, try "docker-compose"
   docker compose up
   ```
   This will create 2 containers that you can reach through a third "lazytainer" container
3. View the running container by navigating to its web ui at `http://localhost:81`. You should see some information about the container
4. Close the tab and wait until the logs say "stopped container"
5. Navigate again to `http://localhost:81`, it should be a dead page
6. Navigate to `http://localhost:81` several times, enough to generate some network traffic, and it should start
7. To clean up, run
   ```sh
   docker-compose down
   ```

## Configuration

### Note:

Lazytainer does not "automatically" start and stop all of your containers. You must apply a label to them and proxy their traffic through the Lazytainer container.

### Examples

For examples of lazytainer in action, check out the [Examples](./examples/)

### Groups

Lazytainer starts and stops other containers in "groups" of one or more other containers. To assign a container to a lazytainer group, a label must be added. The label will look like this.

```yaml
yourContainerThatWillSleep:
  # ... configuration omitted for brevity
  labels:
    - "lazytainer.group=<yourGroupName>"
```

To configure a group, add labels to the lazytainer container like this. Note that each is required to have a port(s) specified. These ports must also be forwarded on the lazytainer container

```yaml
lazytainer:
  # ... configuration omitted for brevity
  ports:
    - 81:81 # used by group1 and group2
    - 82:82 # used by group2
  labels:
    # Configuration items are formatted like this
    - "lazytainer.group.<yourGroupName>.<property>=value"
    # configuration for group 1
    - "lazytainer.group.group1.ports=81"
    # configuration for group 2
    - "lazytainer.group.group2.ports=81,82"
```

Group properties that can be changed include:

| Name                   | description                                                                                                                                                                                                          | required | default       |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------- | ------------- |
| ports                  | Network ports associated with a group, can be comma separated. Should be the INTERNAL port, not the EXPOSED port. ex: service running on `8080` but exposed on `80` should have port set to `8080`                   | Yes      | n/a           |
| inactiveTimeout        | Time (seconds) before container is stopped when there is insufficient network activity                                                                                                                               | No       | 30            |
| minPacketThreshold     | Minimum count of network packets for container to be on                                                                                                                                                              | No       | 30            |
| pollRate               | How frequently (seconds) to check network activity                                                                                                                                                                   | No       | 30            |
| sleepMethod            | How to put the container to sleep. Can be `stop` or `pause`                                                                                                                                                          | No       | `stop`        |
| netInterface           | Network interface to listen on                                                                                                                                                                                       | No       | `eth0`        |
| ignoreActiveClients    | Determine container activity based on only packet count, ignoring connected client count.                                                                                                                            | No       | false         |
| wakeTrigger            | How the group is woken from the off state. `packetCount` counts rx packets on the group's ports; `web` serves a "Loading, please wait" page and wakes only on hits to that page. See [Wake Triggers](#wake-triggers) | No       | `packetCount` |
| loadingPagePorts       | Comma-separated subset of the group's `ports` that serve the loading page. Every port listed here must also appear in `ports`. Only used when `wakeTrigger=web`; defaults to all group ports                         | No       | all `ports`   |
| loadingPageStartupWait | Seconds to wait before the _first_ auto-reload of the loading page. Takes precedence over the `LOADING_PAGE_STARTUP_WAIT` env var                                                                                    | No       | 10            |

### Wake Triggers

Lazytainer separates how a sleeping group gets woken up into two mutually
exclusive mechanisms, selected with `wakeTrigger`:

- **`packetCount` (default):** the original behavior. Lazytainer counts rx
  packets on the group's ports and starts the group once
  `minPacketThreshold` packets arrive within the inactivity window. No loading
  page is served; while the group is off, its ports are dead and only traffic
  that reaches them (e.g. via a reverse proxy or retrying client) can wake it.
- **`web`:** lazytainer binds the ports listed in `loadingPagePorts` itself
  while the group is off and serves a temporary per-group "Loading, please wait"
  page. The page auto-reloads (first reload after `loadingPageStartupWait`
  seconds, then every 3 seconds). A request to the page is the
  _only_ wake trigger in this mode — packet traffic cannot start the group while
  it is off. Once the group is up, lazytainer still counts rx packets on the
  group's ports and uses them (with `minPacketThreshold`) to decide whether the
  group stays on or shuts down. The first request starts the group immediately:
  lazytainer releases the ports on the spot so the service containers can bind
  them.

```yaml
lazytainer:
  # ... configuration omitted for brevity
  ports:
    - 81:81
    - 82:82
  labels:
    - "lazytainer.group.website.ports=81,82,3306"
    - "lazytainer.group.website.wakeTrigger=web"
    - "lazytainer.group.website.loadingPagePorts=81,82" # optional, defaults to all group ports
    - "lazytainer.group.website.loadingPageStartupWait=10" # optional, default 10
```

Notes and limitations:

- **HTTP only.** The loading page is an HTTP server; only use
  `wakeTrigger=web` for groups whose loading-page ports carry HTTP traffic.
- **Failed starts are not recovered in v1.** If the service fails to start or
  crashes before binding the port, the port stays free and the loading page is
  gone (browsers will see connection refused) until the group is started
  again. There is no watchdog.
- **Slow starts can break the auto-reload chain.** The first page hit frees
  the ports right away; if the service takes longer than
  `loadingPageStartupWait` seconds to bind, the first auto-reload hits
  connection refused and the page's reload script is gone with it. Reload
  manually in that case.
- **`wakeTrigger=web` requires `sleepMethod=stop`.** A paused container keeps
  its ports bound, so the loading page could never serve. Lazytainer refuses
  this combination at startup.
- Hitting the loading page (even once) is enough to start the group; with
  `wakeTrigger=web`, packet traffic plays no part in _starting_ the group, but
  `minPacketThreshold` and packet counting still govern when an up group shuts
  back down.

The default first-reload delay can also be set globally via environment
variable (the per-group `loadingPageStartupWait` label takes precedence):

```yaml
lazytainer:
  # ... configuration omitted for brevity
  environment:
    - LOADING_PAGE_STARTUP_WAIT=15
```

### Additional Configuration

#### Verbose Logging

For more verbose logging, you can apply the environment variable `VERBOSE=true` to lazytainer:

```yaml
lazytainer:
  # ... configuration omitted for brevity
  environment:
    - VERBOSE=true
```

#### ipv4/ipv6 toggles

To disable ipv4 or ipv6, pass environment variables:

```yaml
lazytainer:
  # ... configuration omitted for brevity
  environment:
    - IPV6_DISABLED=true
    - IPV4_DISABLED=true
```

#### Volumes

If using lazytainer, you MUST provide the following volume to lazytainer

```yaml
lazytainer:
  # ... configuration omitted for brevity
  volumes:
    - /var/run/docker.sock:/var/run/docker.sock:ro
```
