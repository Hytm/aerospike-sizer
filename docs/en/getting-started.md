# Getting started

*English · [Français](../fr/getting-started.md)* · [Documentation index](README.md)

## Requirements

- Go 1.27 to build. The Go standard library is the only dependency of the binary;
  `staticcheck` is a Go tool of the module, fetched by `make lint`.
- macOS for the background service: `sizer deploy`, `status` and `uninstall` drive launchd. The
  server itself (`sizer serve`) is plain Go and runs anywhere Go builds it.

## Build and run

```bash
make build
```

builds `bin/sizer`. The version embedded in the binary is `git describe` (or `dev`).

```bash
make run
```

builds and runs the server in the foreground on <http://127.0.0.1:7311> (`DEV_ADDR`). A server
started this way never takes the traffic of the installed service, which listens on another port.

## Install the service

```bash
make deploy
```

builds the binary and installs it as a launchd user agent listening on <http://127.0.0.1:7310>.
Run it again after every change: the new version takes over without downtime (see below).

```bash
make status
```

prints the state of both instances. `./bin/sizer uninstall` stops both instances and removes the
agents; the binaries and the logs stay.

## Commands

| Command | What it does |
| --- | --- |
| `sizer serve [-slot a\|b]` | Run the web interface; `-slot` names the launchd instance (set by the plist) |
| `sizer deploy` | Install this binary as the launchd service, handing over without downtime |
| `sizer status` | Show the state of the two launchd instances |
| `sizer uninstall` | Remove the launchd agents |
| `sizer version` | Print the version |

## Environment

| Variable | Meaning | Default |
| --- | --- | --- |
| `SIZER_ADDR` | Listen address | `127.0.0.1:7310` |
| `SIZER_STATE` | Service state: one copy of the binary per instance | `~/Library/Application Support/sizer` |
| `SIZER_OFFLINE` | `1`: reference prices only, no live price lookup (any other value is ignored) | unset |
| `SIZER_SHARED_PORTS` | `1`: `SO_REUSEPORT` on the listener, set by the launchd plist only | unset |

`make deploy` passes `SIZER_OFFLINE` through to the service when it is set in the environment.

## Files

| Path | Content |
| --- | --- |
| `~/Library/Application Support/sizer/a/sizer`, `…/b/sizer` | The binary of each instance |
| `~/Library/LaunchAgents/fr.sizer.app.a.plist`, `….b.plist` | The launchd agents |
| `~/Library/Logs/sizer/` | The logs of the instances |

Nothing else is written: the sizer is a calculator. No scenario is saved, no request is stored.

## Zero-downtime handover

Two launchd agents, `fr.sizer.app.a` and `fr.sizer.app.b`, share the port; only one is in service
at a time. `sizer deploy` installs the new binary in the free instance and starts it on the same
port (`SO_REUSEPORT`, enabled by `SIZER_SHARED_PORTS=1` in the plist). Once `/health` answers from
the new instance (its `slot`, under another PID than the old one's), the old one receives `SIGTERM`,
stops accepting connections, finishes the requests in flight (20 seconds at most) and exits without
being restarted. If the new instance does not answer within 30 seconds, it is removed and the old
one stays in service.

## What the server exposes

- `GET /` is the interface; `GET /static/…` its assets.
- `GET /health` reports `{"status":"ok","pid":…,"version":…,"slot":…}`.
- `GET /api/defaults`, `POST /api/plan` and `POST /api/refresh` are the API the interface uses; see
  [The API](api.md).

The server answers requests for the loopback names (`localhost`, `127.0.0.1`, `::1`) and for the
host of `SIZER_ADDR` only, so that a page on another domain whose DNS record points at
127.0.0.1 cannot reach the API. The API accepts JSON only.
