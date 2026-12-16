# Using Lazytainer with linuxserver/socket-proxy

Every other example mounts `/var/run/docker.sock` directly into the lazytainer
container. That gives lazytainer full control over your Docker daemon. This
example uses [linuxserver/socket-proxy](https://github.com/linuxserver/docker-socket-proxy)
instead: only socket-proxy touches the real socket, and lazytainer talks to it
over `DOCKER_HOST=tcp://socket-proxy:2375` with only the API endpoints it
actually needs enabled.

The traffic monitoring itself is unchanged - `whoami1` still shares
lazytainer's network namespace, and lazytainer still watches traffic on
lazytainer's ports.

## What socket-proxy allows

| Variable                       | Why                                                          |
| ------------------------------ | ------------------------------------------------------------ |
| `CONTAINERS=1`                 | list containers and read their labels                        |
| `ALLOW_START`, `ALLOW_STOP`    | wake and sleep containers                                    |
| `ALLOW_PAUSE`, `ALLOW_UNPAUSE` | only used if you switch `sleepMethod` to `pause` (see below) |
| `VERSION=1`, `PING=1`          | the Docker client's version negotiation on startup           |
| `POST=0`                       | denies every other write endpoint                            |

## Running it

```sh
# cd into this directory
docker compose up --build
```
