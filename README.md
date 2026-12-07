# Aerospike Sizer

*English · [Version française](README.fr.md)*

Aerospike Sizer is a local tool that sizes an Aerospike cluster from a workload profile. From the
records, the throughput and the topology you describe, it gives:

- **the number of nodes** a generic node shape needs, with the resource that drives it (storage,
  memory, CPU or device IOPS) and the assumptions it rests on, all of them shown and editable;
- **the replication traffic** that crosses billing boundaries, between the availability zones of one
  region or between regions through XDR, and what it costs per provider;
- **a cost comparison** across AWS, Google Cloud and Microsoft Azure: the instance type and node count
  recommended for each provider, the configurations you add, their fit, their usage and their
  monthly cost, with live or reference prices.

It is a single Go binary with an embedded web interface, in English with a switch to French and an in-tool help. On
macOS it runs in the background as a launchd service and listens on <http://127.0.0.1:7310>. It
stores nothing: every figure is computed from the form, on every change.

Aerospike Sizer shares its sizing conventions and its instance catalog with
[Aerospike Wellness](https://github.com/Hytm/aerospike-wellness), which analyses a running cluster
and links here with the parameters of the cluster it analysed.

## Quick start

Requires Go 1.27.

```bash
make run       # foreground server on http://127.0.0.1:7311
```

```bash
make deploy    # install or upgrade the launchd service on http://127.0.0.1:7310, without downtime
```

```bash
make ci        # local checks: gofmt, vet, staticcheck, tests, build
```

`SIZER_OFFLINE=1` keeps the server from looking prices up: reference prices only.

## Documentation

The documentation lives in [`docs/en`](docs/en/README.md) (English) and [`docs/fr`](docs/fr/README.md)
(French).

| Page | What it covers |
| --- | --- |
| [Getting started](docs/en/getting-started.md) | Build, run, install the service, commands, environment, files |
| [The interface](docs/en/interface.md) | Every panel of the screen, field by field, and what the results show |
| [The sizing model](docs/en/sizing-model.md) | How the node count is computed: demand, ceilings, loss, topology, rounding |
| [Network and replication](docs/en/network.md) | Cross-AZ and XDR traffic, options, rates and warnings |
| [Cost comparison](docs/en/cost-comparison.md) | The recommendation rule, prices and their sources, shadow drives, nodes per rack |
| [The API](docs/en/api.md) | Endpoints, request and response, message codes, bounds, URL prefill |
| [Development](docs/en/development.md) | Code layout, checks, tests, conventions, how to change the model or the catalog |

The design decisions are logged, in French, in [`docs/decisions.md`](docs/decisions.md).

## A word of caution

Every figure is an estimate resting on the hypotheses shown in the interface. Verify prices and
network rates against your provider's official calculator before any budget decision.
