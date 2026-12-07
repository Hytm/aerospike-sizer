# Aerospike Sizer documentation

*English · [Français](../fr/README.md)*

Aerospike Sizer sizes an Aerospike cluster from a workload profile: the node count, the replication
traffic and a cost comparison across AWS, Google Cloud and Microsoft Azure. These pages describe how
to run it, what the screen shows, how the figures are computed and how to work on the code.

| Page | What it covers |
| --- | --- |
| [Getting started](getting-started.md) | Build, run, install the service, commands, environment, files |
| [The interface](interface.md) | Every panel of the screen, field by field, and what the results show |
| [The sizing model](sizing-model.md) | How the node count is computed: demand, ceilings, loss, topology, rounding |
| [Network and replication](network.md) | Cross-AZ and XDR traffic, options, rates and warnings |
| [Cost comparison](cost-comparison.md) | The recommendation rule, prices and their sources, shadow drives, nodes per rack |
| [The API](api.md) | Endpoints, request and response, message codes, bounds, URL prefill |
| [Development](development.md) | Code layout, checks, tests, conventions, how to change the model or the catalog |

The design decisions are logged, in French, in [`decisions.md`](../decisions.md): read it before
changing the model, the catalog or the API.
