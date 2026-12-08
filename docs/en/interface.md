# The interface

*English · [Français](../fr/interface.md)* · [Documentation index](README.md)

The page is one screen: the form on the left, the results on the right. Every change to the form
asks the server for a new plan; nothing is saved. **Reset** (top right) puts the form, the
hypotheses and the comparison back to their defaults.

The interface is in English. **EN | FR** in the header switches it to French, figures, units and the
server's explanations included; the choice is kept by the browser, and `?lang=fr` in a link opens
the page in French.

**Help** in the header opens a panel on the right that describes the screen and each of its panels,
in the language of the page; the **?** beside a panel's title opens it at that panel's section. The
help panel stays open from one visit to the next until closed (its × or Escape) and leads to this
page.

Under the title, a notice reminds you that every figure is an estimate and says which prices apply.
It is followed, when they apply, by:

- a notice that the form was **prefilled from a link** (Aerospike Wellness links here with the
  parameters of a cluster it analyzed), with a link back when that page is local;
- one notice per input the server **moved into its bounds**, saying what the estimate used instead.

## Workload

What the cluster must hold and serve.

| Field | Meaning |
| --- | --- |
| Average record size | Bytes of one record as stored. If the figure is the payload only, add the record overhead in the hypotheses. |
| Records | Master records (one copy each); the replicas follow from the replication factor. |
| Reads/s, Writes/s | Transactions per second at today's load; the growth hypothesis is applied on top. A batch sub-transaction counts as one transaction. |
| Reads that find a record | Share of the reads that hit an existing record. Only these read record blocks on the device; a miss stops at the primary index. Every read costs CPU and network. |
| Replication factor | Copies stored, RF1 to RF3 on the buttons, 1 to 8 through a link; 0 is read as 1, more than 8 is sized as 8. |
| Storage engine | **Device (NVMe)**: records on drives, the primary index in RAM or on flash. **Memory**: records in memory, in pre-allocated write blocks (7.0+), the primary index in memory. |
| Persisted on a device | Memory engine: records are also written to NVMe. |
| Records in memory / on device, Reads from device, Writes to device | A mixed cluster (namespaces in memory and on drives), as Aerospike Wellness sends it: the share of the record bytes placed in memory and on a device, and the share of the reads and writes each side serves. Hidden until a link gives them; **Place by the engine** removes them. |
| Shadow drives | Each NVMe drive mirrored to a persistent network volume of at least its size, priced with the node in the cost comparison. Shown when records reach a drive. |
| Primary index | Device engine: **In RAM** (64 B per record copy) or **On flash** (all-flash: 4 KiB sprigs on the device, 10 B of RAM per sprig). |
| Secondary index entries | Entries one record contributes to all secondary indexes: one per scalar bin indexed, one per distinct element of a list or map bin. |
| Secondary indexes | In RAM or on flash, when there are entries. |
| Set indexes | 16 B per record copy. |

## Compression

The panel is marked **Enterprise**: every compression is a feature of the Enterprise Edition. Each
compression saves a share of the bytes it applies to, 30 to 60 % on comparable data (lz4
saves the least, zstd the most); the slider sets the share.

- **Storage compression** (lz4, snappy, zstd; on device and in memory with 7.0+): records weigh
  less on storage, in memory, on the device IO and on the replica writes between nodes, which carry
  them as stored.
- **Replica-write compression** (8.2+, zstd or delta-zstd on the fabric): the replica writes that
  cross availability zones. A record compressed at rest crosses as stored. Multi-AZ only.
- **XDR compression** (zstd on the records shipped between regions). Multi-region only.

Migration and SMD sync compression only move transient traffic, which the estimate does not
include.

## Hypotheses

The assumptions of the estimate, all editable. The **what-if** badge shows while they differ from
the defaults; **Default hypotheses** restores them (the storage compression, edited in the
Compression panel, is left alone).

| Field | Default | Meaning |
| --- | --- | --- |
| Storage fill | 50 % | Highest device usage per node (the default defrag-lwm-pct). |
| RAM fill | 70 % | Highest share of the RAM left after the OS reserve. |
| CPU ceiling | 60 % | Highest CPU usage at peak. |
| IO ceiling | 100 % | Highest share of the sustained IOPS used at peak. |
| OS reserve | 5 GiB and 10 % of RAM | Memory kept for the OS and the process: the larger of the two. |
| Transactions per vCPU | 15,000/s | What one vCPU sustains at 100 %. |
| Keep the ceilings after the loss of | One node | Nothing, one node (N+1) or one rack (needs rack-aware availability zones in a single region). |
| Growth | 30 % | Applied to the records and to the throughput alike, replication traffic included. |
| Primary index | 64 B per record copy | May be an effective figure under 64 B when a link sends one. |
| Write-block overhead | 0 % | Device space on top of the records. |
| Defrag | 1.3 × | Amplification of the device writes by defragmentation. |
| Reads served by a cache | 0 % | The cache_read_pct of a live cluster; Aerospike has no read cache by default. |
| Record overhead | 0 B | Added to the record size when it is the payload only. |
| Sprig fill, RAM per sprig | 50 %, 10 B | All-flash primary index. |
| Secondary index entry, sparseness | 14 B, 1.5 × | Bytes per entry and B-tree sparseness (1.5 on average, 2 at worst). |

The fields from Growth down sit under **Growth, index, overheads, cache**, folded until opened. The
ceilings range from 5 to 100 %. See [The sizing model](sizing-model.md) for how they are used.

## Results: nodes

The large figure is the node count on the **generic node** whose four fields sit just below (vCPU,
RAM, raw NVMe, sustained IOPS). The sustained IOPS are the 4 KiB blocks a node reads and writes each
second at most: for the shape of an instance type, enter half its published random-write IOPS, as
the catalog does. The badge names what drives it: storage, RAM,
CPU, IOPS, the topology floor (RF+1) or the rack balance. The explanation details the demand, what a
node offers at its ceiling and the loss planned for; remarks follow when the count is tight or
insufficient.

**Recommended per provider** repeats, beside the count, the configuration the cost comparison
recommends for each provider: nodes × instance type, vCPU, GiB and monthly cost, with its fit badge
when it is not comfortable and **lowest cost** on the cheapest. An instance type larger than the
generic node needs fewer nodes, a smaller one more.

Four cards follow, one per resource: the demand and its parts, the nodes needed, what a node offers
at its ceiling, and a gauge of the usage at peak with every node up, the ceiling marked on it.

**Placement** draws the nodes over the racks (one rack per availability zone when rack-aware), or
over the regions with XDR, where every region holds a full copy. The paragraph under it is the
formula of the estimate.

## Network & replication

The deployment the traffic is estimated for, and its cost per provider. See
[Network and replication](network.md).

- **Single region · multi-AZ**: 1 to 3 availability zones (more through a link, 12 at most),
  rack-aware (one rack ID per AZ), Active Rack (EE 7.2+), Local read, client placement and the
  residual cross-AZ reads when the clients sit in the active rack's zone.
- **Multi-region · XDR**: 2 to 4 regions (8 at most) in an active-active mesh or hub and spoke.

The table gives the monthly traffic, the editable rate per GB of each provider and the monthly
cost. Warnings point at topologies that lose data on an outage or options that do not engage.

## Cost comparison

The recommended configuration of each provider, the configurations you add, their fit, their usage
at peak, their price per node and hour and their monthly cost. See
[Cost comparison](cost-comparison.md) for the rule and the prices.

- **Prices**: on demand (AWS and Azure read live in the chosen region, reference otherwise) or a
  1-year commitment (reference list prices in US East). One region per provider for its
  recommendation.
- Each row: the instance type, its shape, its region, its **Nodes** (editable: an edited
  recommendation becomes a configuration of its own), its fit badge and remarks, its usage gauges,
  its price with its source (**live**, **reference**, or a spinner while it is looked up; ↻ looks a
  live price up again), its cost (compute, shadow volumes, network, per year) and ✕ to remove it.
- Badges: **recommended**, **comfortable alternative** (the cheapest type that fits comfortably
  with as many nodes, under a tight or insufficient row), **N per rack** (a denser option with at least
  3 nodes per rack, under a recommendation that holds fewer than 2) and **lowest cost**.
- The **add row** composes a configuration: provider, region, instance type and a node count that
  the sizer proposes for the chosen type (the fewest nodes that fit comfortably, else that hold the
  ceilings); the line under it says whether the proposed count fits comfortably or only holds the
  ceilings.
- Notes follow the table: an unknown region or type, a type not offered in a region, no type that
  suits the workload, the index placement corrected, the loss of a rack planned as a node.

## Prefilling from a link

Every field can be set from the URL, one parameter per field named as in the API:
`/?workload.objects=4e9&workload.index_on=flash&hypotheses.growth=0.2`. `source` names where the
values come from and `back` (a local URL) links back to it. See [The API](api.md#prefilling-the-form-from-the-url).

## Header

The header links to Aerospike Wellness (<http://127.0.0.1:7300>, which answers when Wellness runs on
this machine), opens the help, switches the language (**EN | FR**) and shows the version of the server.
