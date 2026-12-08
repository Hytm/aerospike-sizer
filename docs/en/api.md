# The API

*English · [Français](../fr/api.md)* · [Documentation index](README.md)

The interface is a client of a JSON API that any local program can use. The server answers the
loopback names and the host of `SIZER_ADDR` only, and `POST` requests must carry
`Content-Type: application/json` (a request body is 1 MiB at most). A request for another host is
answered 421, a `POST` without that content type 415, a body that is not valid JSON 400. Every text
of an answer also comes as a message with a stable code and its values, so that a caller can word it
in its own language.

## Endpoints

| Endpoint | What it does |
| --- | --- |
| `GET /api/defaults` | The form as the interface opens (`request`), the catalog (`providers`), which providers this server prices live (`live_prices`), the dates of the reference prices and rates (`prices_as_of`, `shadow_as_of`, `rates_as_of`), the region and terms of the reference prices (`prices_region`, `prices_terms`), the thresholds of the model (`thresholds`: `tight` 0.85, `tolerance` 1e-12, `min_per_rack` 2, `best_per_rack` 3) and the server `version`. |
| `POST /api/plan` | Sizes the whole form in one request and answers with the plan. |
| `POST /api/refresh` | `{"provider","region","instance"}`: forgets a cached live price so that the next plan looks it up again. Answers 204. |
| `GET /health` | `{"status":"ok","pid":…,"version":…,"slot":…}`. |

## The request

A field left out keeps the value of the default form (`GET /api/defaults`). Shares are given as
numbers from 0 to 1 (0.3 = 30 %).

```json
{
  "workload": {
    "object_size": 1024, "objects": 500000000, "reads_per_sec": 200000, "writes_per_sec": 40000,
    "reads_found": 1, "rf": 2, "engine": "device", "persist": false, "shadow": false,
    "index_on": "ram", "sindex_entries": 0, "sindex_on": "ram", "set_index": false,
    "memory_share": null, "device_share": null, "reads_from_device": null, "writes_to_device": null
  },
  "node": { "vcpu": 16, "ram_gib": 128, "storage_tb": 3.75, "iops": 200000 },
  "hypotheses": {
    "growth": 0.3, "index_bytes": 64, "record_overhead": 0, "write_overhead": 0, "compression": 1,
    "defrag_mult": 1.3, "cache_hit": 0, "storage_fill": 0.5, "ram_fill": 0.7,
    "os_reserve_gib": 5, "os_reserve_pct": 0.1, "io_target": 1, "ops_per_vcpu": 15000,
    "cpu_target": 0.6, "loss": "node", "sprig_fill": 0.5, "sprig_ram_bytes": 10,
    "sindex_entry_bytes": 14, "sindex_sparseness": 1.5
  },
  "network": {
    "mode": "az", "azs": 3, "rack_aware": true, "active_rack": false, "local_read": true,
    "client_placement": "distributed", "residual_read": 0.03,
    "regions": 2, "xdr_topology": "mesh", "xdr_compression": true, "compression_gain": 0.5,
    "replication_compression": false, "replication_compression_gain": 0.5,
    "rates": { "aws": 0.02, "gcp": 0.01, "azure": 0 },
    "region_rates": { "aws": 0.02, "gcp": 0.02, "azure": 0.02 }
  },
  "pricing": { "basis": "on_demand", "regions": { "aws": "eu-west-3", "gcp": "europe-west1", "azure": "francecentral" } },
  "auto": ["aws", "gcp", "azure"],
  "rows": [ { "id": "r1", "provider": "aws", "region": "eu-west-3", "instance": "i4i.2xlarge", "nodes": 6 } ],
  "draft": { "provider": "aws", "region": "eu-west-3", "instance": "i8g.4xlarge" }
}
```

- `workload.engine`: `device` or `memory`; `index_on`, `sindex_on`: `ram` or `flash`.
- `workload.reads_found`: absent (`null`), every read finds its record.
- `workload.memory_share`, `device_share`, `reads_from_device`, `writes_to_device`: absent (`null`),
  they follow the engine; see [The sizing model](sizing-model.md).
- `hypotheses.compression`: the share of the records' bytes that is stored after compression
  (1: no compression; 0.6: 40 % saved).
- `hypotheses.loss`: `none`, `node` or `rack`.
- `network.mode`: `az` or `region`; `client_placement`: `distributed` or `single`; `xdr_topology`:
  `mesh` or `hub`.
- Any other value of these choices is read, without a note, as `device`, `ram`, `node`, `az`,
  `distributed` and `mesh`.
- `pricing.basis`: `on_demand` or `commitment_1y`; `pricing.regions`: the region of each provider's
  recommendation. An unknown basis or region is replaced by the default, with a note.
- `auto`: the providers whose recommended configuration is listed.
- `rows`: the configurations to size, with the `id` the caller gives them.
- `draft`: a configuration to size before it is added (the add row of the interface); optional.

## The response

The answer to the request above, on a server that uses the reference prices (`SIZER_OFFLINE=1`),
shortened where `…` shows:

```json
{
  "generic": {
    "nodes": 6, "binding": "cpu", "rounded": true,
    "demand": { "storage": 1331200000000, "ram": 83200000000, "cpu": 20.8, "iops": 293800, "tps": 312000, "data": 1331200000000, "index": 83200000000, "read_iops": 260000, "write_iops": 33800, "blocks_per_read": 1, … },
    "node": { "storage": 3750000000000, "ram": 137438953472, "cpu": 16, "iops": 200000 },
    "usable": { "storage": 1875000000000, "ram": 86586540687.36, "cpu": 9.6, "iops": 200000 },
    "need": { "storage": 2, "ram": 2, "cpu": 4, "iops": 3, "topology": 3 },
    "load": { "storage": …, "ram": …, "cpu": …, "iops": … }, "utilization": { … },
    "explain": "CPU drives the sizing: 312,000 transactions/s at the horizon (30% growth) need 20.8 vCPU at 15,000 per vCPU, 9.6 vCPU usable per node (60% CPU). …",
    "explain_messages": [ { "code": "explain.cpu", "text": "…", "args": { "resource": "cpu", "tps": 312000, "growth": 0.3, "demand": 20.8, "ops_per_vcpu": 15000, "usable": 9.6, "fill": 0.6 } }, … ],
    "checks": [], "check_messages": []
  },
  "layout": { "rf": 2, "azs": 3, "racks": 3, "per_rack": 0 },
  "workload": { … }, "hypotheses": { … }, "settings": { … }, "pricing": { … },
  "network": {
    "bytes_per_sec": { "write": …, "read": … }, "monthly_gb": 466452.48,
    "costs": { "aws": 9329.0496, "gcp": 4664.5248, "azure": 0 }, "clusters": 1,
    "note": "Rack-aware: each write ships one replica to 1 other rack(s), one per rack. …",
    "note_messages": [ { "code": "net.rack_aware", "text": "…", "args": { "cross_racks": 1 } }, … ],
    "warnings": null, "warning_messages": null
  },
  "rows": [
    {
      "id": "auto-aws", "auto": true, "provider": "aws", "region": { "id": "eu-west-3", "label": "eu-west-3 · Paris" },
      "instance": { "name": "i8g.xlarge", "family": "i8g", "arch": "arm64", "vcpu": 4, "ram_gib": 32, "drives": 1, "drive_gb": 937, "iops": 41250, "price_hour": 0.3432, "reserved_1y_hour": 0.2225, "reserved_via": "savings-plan", "regions": [ … ] },
      "nodes": 12,
      "fit": { "status": "ok", "checks": [ "Comfortable margin on storage, RAM, CPU and IOPS." ], "messages": [ { "code": "check.comfortable", "text": "…" } ], "load": { … }, "utilization": { … } },
      "price": { "hourly": 0.3432, "source": "reference", "basis": "on_demand" },
      "cost": { "compute": 3006.432, "shadow": 0, "network": 9329.0496, "total": 12335.4816, "clusters": 1 }
    },
    { "id": "auto-gcp", …, "dense": { "id": "auto-gcp/dense", … } },
    { "id": "auto-azure", … },
    { "id": "r1", "auto": false, …, "nodes": 6, "fit": { "status": "insufficient", … }, "alternative": { "id": "r1/alt", … } }
  ],
  "draft": { "provider": "aws", "region": "eu-west-3", "instance": "i8g.4xlarge", "nodes": 6, "status": "ok" },
  "pending": false,
  "notes": [], "note_messages": [],
  "clamps": []
}
```

- `generic`: the estimate on the generic node. `binding` is `storage`, `ram`, `cpu`, `iops`,
  `topology` or `racks`; `nodes` is 0 when no count works. `need` gives the nodes each resource asks
  for and `topology` the floor of the layout; `rounded` says that the count was rounded up to a
  multiple of the racks. `load` is the demand over what the nodes left after the planned loss offer
  at their ceilings (1: at the ceiling); `utilization` is the share of the raw capacity used with
  every node in service.
- `workload`, `hypotheses`, `settings` and `pricing` come back as normalized. `settings` is the
  `network` of the request, the options their prerequisites rule out turned off; `network` is the
  traffic estimated. `hypotheses.ram_fill` comes back as the ceiling the demand calls for, lower
  than the one given when records are kept in memory.
- `network.warnings` and `network.warning_messages` are `null` when there is no warning.
- `rows`: the recommendations listed (`auto`, ids `auto-<provider>`) come first, in the order of the
  providers, then the configurations sent, in the order sent. The `nodes` of a configuration sent
  are kept between 1 and 10,000, without an entry in `clamps`.
- `rows[].shadow`, `alternative` and `dense` are present only when they apply. `shadow` describes
  the shadow volumes of a node: `type`, `label`, `gib_month`, `iops`, `mbps`, `volumes`, `gib`,
  `hourly` and `as_of`. `alternative` and `dense` are rows too, with ids `<id>/alt` and
  `<id>/dense`.
- `price.source`: `live`, `reference` or `pending` (a live price is being looked up: `pending` at the
  top says to ask again shortly).
- `draft`: the add row's type sized, at the fewest nodes that fit comfortably or, failing that,
  that hold; `nodes` is 0 and `status` `insufficient` when no count holds. Absent when the type is
  unknown or not offered in the region.
- `clamps`: every input moved into its bounds, `{"field","given","used","note"}`.

## Messages and codes

`generic.explain_messages`, `generic.check_messages`, `rows[].fit.messages`, `note_messages`,
`network.note_messages` (the sentences of the network note, which `note` joins with spaces) and
`network.warning_messages` carry the same texts as `explain`, `checks`, `notes`, `note` and
`warnings`, as `{code, text, args, parts}`: `code` is stable, `text` is the English, `args` the
values quoted (numbers and strings) and `parts` the items the sentence lists. A code never changes
meaning; a new text gets a new code. The closed list of the codes, their arguments and their English
is recorded in decisions T22 and T32 (the network codes `net.*` and `warn.*`) of
[`decisions.md`](../decisions.md), and a test keeps it complete.
Aerospike Wellness words the T22 codes in French and in English; the interface words every code in
French from `static/i18n/fr.json`.

The kinds of the arguments: a `resource` (`storage`, `ram`, `cpu`, `iops`); an amount of that
resource (`demand`, `needed`, `usable`: bytes, vCPU or IOPS); `bytes`; counts (`count`, `tps`, `rf`,
`nodes`, `racks`, `cross_racks`, `extra`, `regions`, `one_in`, …); shares, 1 for 100 % (`growth`,
`fill`, `load`, `os_reserve_pct`, `share`, `hit`, `stored`, `gain`; `found` to the tenth);
`os_reserve_gib`; names written as is (`provider`, `region`, `region_label`, `default_region`,
`default_region_label`, `instance`, `basis`).

## Prefilling the form from the URL

`GET /?<path>=<value>…` sets any field of the form, one parameter per field named by its path in
the request: `workload.objects=4e9`, `workload.index_on=flash`, `hypotheses.growth=0.2`,
`network.azs=3`, `pricing.basis=commitment_1y`, `pricing.regions.aws=us-east-1`. Booleans take
`1`/`true`. `source` names where the values come from; `back` links back to that page when it is
an `http://` URL of a local service (any loopback address or `localhost`). A value outside the
choices of a button group gets a button of its own; a value outside its bounds is sized at the
bound, with a notice.

## Example

```bash
curl -s -H 'Content-Type: application/json' -d '{"workload":{"objects":4e9,"rf":3},"auto":["aws"]}' http://127.0.0.1:7310/api/plan
```
