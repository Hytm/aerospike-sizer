# Aerospike Cluster Sizer

Local tool to size an Aerospike cluster from a workload profile: node count, replication network
traffic (multi-AZ or cross-region XDR) and a cost comparison across AWS, Google Cloud and Azure.

A single Go binary serves the web interface; on macOS it runs in the background as a launchd service
on <http://127.0.0.1:7310>.

## Usage

```bash
make run       # foreground server on http://127.0.0.1:7311
make deploy    # install or upgrade the launchd service, without downtime
make status    # state of the service
```

Requires Go 1.27. `make ci` runs the local checks (gofmt, vet, staticcheck, tests, build).

What it computes:

- **Nodes** from the workload (record size and count, reads and writes, RF, storage engine with or
  without persistence, primary index in RAM or on flash (an index on pmem is planned in RAM, since no
  catalog instance has pmem; the bytes per record copy may be an effective figure under 64 B, as
  Aerospike Wellness sends it), secondary and set indexes) on a generic node, with a planning growth
  (30 % by default) applied to the records and to the throughput alike (CPU, device IOPS, replication
  traffic), and the ceilings of the Aerospike capacity planning guide: device usage 50 %, RAM 70 % after
  10 % for the OS (5 GiB at least), CPU 60 %, headroom for the loss of a node or a rack, at least RF+1
  nodes (RF from 1 to 8 copies, 0 read as 1), the same number in every rack; a node shape that needs
  more than 10,000 nodes for one resource is unfit. A demand that is an exact multiple of a node takes
  exactly that many nodes: ratios are rounded up past floating-point error only (1e-12 relative).
  Aerospike Wellness sizes with the same conventions. Device IO is counted in 4 KiB blocks,
  the unit of the instances' sustained IOPS: a read that finds its record fetches the blocks the record
  spans (no cache serves reads unless a measured cache_read_pct says so), one that finds nothing stops
  at the primary index and reads no record block, as does every read with no record or records of no
  bytes, though with the index on flash every read, found or not, still reads its index entry (the share
  of reads that find a record is a workload input, 100 % by default; every read still costs CPU and
  network), a write the bytes of every copy (records fill 8 MiB write blocks). Records kept in memory
  (7.0+ write blocks) are planned at the device fill, the indexes at the RAM fill. All-flash sizing
  follows the guide's sprig rules (partition-tree-sprigs, 4 KiB blocks, 10 B of RAM per sprig), as
  Aerospike Wellness does; secondary indexes count 14 B per entry at 1.5 sparseness.
- **Replication traffic** across AZs (rack-awareness, Active Rack, Local read, client placement) or
  across regions with XDR, and its monthly cost per provider: cross-AZ rates (AWS both directions,
  Google Cloud egress only, Azure free since 2024) or inter-region rates, editable.
- **Cost comparison**: each provider's recommended configuration, plus the ones you add. The
  recommendation is the instance type its region offers with the lowest reference price on the chosen
  basis (on demand, or a 1-year commitment) plus 2 % per node, at the node count that keeps every load
  under 85 %; ties go to fewer nodes, then to the name. It is the rule Aerospike Wellness applies too,
  and Wellness asks for the 1-year commitment in US East. On demand, AWS (AWS price list) and Azure
  (Retail Prices API) prices are read live in the chosen region, reference prices otherwise; 1-year
  commitment prices are the US East reference. The catalog holds the same instance types and figures
  as Aerospike Wellness's: AWS i4i, i7ie, i8g, i3en, r6id and im4gn; Google Cloud C4A, C3 and Z3; Azure
  Lsv3 and Lasv3. The Arm types (i8g, im4gn, C4A) are marked arm64. With **shadow drives** (a workload
  option), each NVMe drive is mirrored to a persistent network volume at least as large (EBS gp3,
  Hyperdisk Balanced, Premium SSD v2), priced on its capacity at the US East reference rate and added to
  the node's price in the recommendation, so that a type with more NVMe than the workload needs loses
  to a leaner one; node counts never change. **Nodes per rack**: Aerospike recommends at least 2 nodes
  in every rack, ideally 3; a configuration that holds fewer is remarked on, and a recommendation that
  holds fewer gets a second option sized by the same rule with at least 3 per rack (more, smaller
  nodes), the recommendation itself staying the best score.

The form can be prefilled from the URL, one parameter per field named as in the API
(`/?workload.objects=4e9&workload.index_on=flash&hypotheses.growth=0.2`, or
`pricing.basis=commitment_1y` and `pricing.regions.<provider>=<region>` for the comparison); Aerospike
Wellness links here that way with the parameters of an analysed cluster.

Every text of an answer (explanation, fit checks, notes) also comes as a message with a stable code
and its values (`explain_messages`, `check_messages`, `fit.messages`, `note_messages`), so that a
caller can word it in its own language; Aerospike Wellness does so in French and English.

The API serves the loopback names and the configured listen address only. Every result is an estimate:
the assumptions behind it are shown and editable in the interface. An input outside its bounds is sized
at the nearest bound, with a note that says so (`clamps` in the API).
Verify prices and network rates against your provider's official calculator before any budget decision.
