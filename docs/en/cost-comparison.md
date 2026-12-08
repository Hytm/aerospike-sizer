# Cost comparison

*English · [Français](../fr/cost-comparison.md)* · [Documentation index](README.md)

The comparison lists, for each provider, the configuration the sizer recommends for the workload,
then the configurations you add. Each one is sized with the model of [The sizing model](sizing-model.md),
graded and priced. The plan lives in `internal/plan`, the prices in `internal/pricing`, the catalog
in `internal/catalog`.

## The catalog

The same instance types and figures as Aerospike Wellness's, kept equal by a parity test:

| Provider | Families | Regions |
| --- | --- | --- |
| AWS | i4i, i7ie, i8g, i3en, r6id, im4gn | us-east-1, us-west-2, eu-west-1, eu-west-3, eu-central-1, ap-southeast-1, ap-southeast-3, ap-northeast-1, sa-east-1 |
| Google Cloud | C4A, C3, Z3 | us-central1, us-east1, us-west1, europe-west1, europe-west3, asia-southeast1, asia-southeast2, asia-northeast1, southamerica-east1 |
| Microsoft Azure | Lsv3, Lasv3 | eastus, westus2, westeurope, francecentral, germanywestcentral, southeastasia, japaneast, brazilsouth |

Each type has its vCPU, RAM, drives, planning IOPS (half of the published random write IOPS; 60,000
per drive for the Azure Lsv3 and Lasv3), the regions that offer it and its reference prices. The
Arm types (i8g, im4gn, C4A) are marked arm64.

## The recommendation

For each provider, among the types offered in the region chosen under **Prices**, the recommendation
is the comfortable configuration (every load at 85 % of its ceiling or less; failing that, one that
holds)
with the lowest score:

```
score = reference price on the chosen basis × nodes × (1 + nodes ÷ 50)
```

Ties go to fewer nodes, then to the name. The 2 % per node keep dozens of small nodes from winning
over a sensible cluster. It is the rule Aerospike Wellness applies too; Wellness ranks on the 1-year
commitment in US East and passes its basis and regions to the sizer.

A recommendation follows the form. Changing its node count turns it into a configuration of its
own, kept as entered; removing it drops that provider's recommendation until **Reset**.

### Alternative and dense option

- A configuration that is **tight** or **insufficient** gets, when one exists, the cheapest
  instance type that fits comfortably with as many nodes: the **comfortable alternative**.
- Aerospike recommends at least 2 nodes in every rack, ideally 3, so that losing a node takes a
  smaller share of the cluster and rolling restarts stay light. A configuration whose least filled
  rack holds fewer than 2 is remarked on, without a change of status. A recommendation that holds
  fewer than 2 per rack gets a **dense option**: the same rule with a floor of 3 nodes per rack (more,
  smaller nodes). The recommendation itself stays the best score.

### The add row

The add row composes a configuration: provider, region, instance type and node count. The sizer
proposes the fewest nodes of the chosen type that fit comfortably, as the recommendation counts
them, else the fewest that hold the ceilings; when no count of the type suits the workload, the
generic count stands. A count you type stays until the type changes.

## Prices

The basis is chosen under **Prices**:

- **On demand**: AWS (AWS price list) and Azure (Retail Prices API) prices are read live in the
  chosen region, in the background: the first answer shows the reference price with a spinner,
  the interface asks again until the price arrives. Prices are cached 12 hours; a failed lookup is
  retried after 10 minutes; ↻ forces a lookup. Google Cloud has no free public source: the
  reference price applies. `SIZER_OFFLINE=1` turns live lookups off.
- **1-year commitment**: the reference list prices in US East, whatever the region: AWS Standard
  Reserved Instance, 1 year, No Upfront (or EC2 Instance Savings Plan where AWS sells no reserved
  instance: i7ie, i8g); Azure Reserved VM Instance, 1 year; Google Cloud resource-based committed
  use discount, 1 year. No live source publishes them.

The reference prices are US East list prices read on 2026-11-19, identical in both catalogs. The
source of every price is shown next to it: **live** or **reference**.

```
monthly cost = price per node-hour × nodes × 730 × clusters + shadow volumes + network
```

with one cluster per region under XDR. The yearly cost is 12 months.

## Shadow drives

With **Shadow drives** on in the workload, each NVMe drive of a node is mirrored to a persistent
network volume at least as large, in whole GiB (Aerospike's shadow device): EBS gp3 on AWS,
Hyperdisk Balanced on Google Cloud, Premium SSD v2 on Azure. The volume is priced on its capacity
at the provider's US East reference rate per GiB-month (0.08, 0.09 and 0.0803, read on 2026-11-24)
and added to the node's price in the recommendation score, so that a type with more NVMe than the
workload needs loses to a leaner one. The baseline performance those volumes include (3,000 IOPS
and 125 MB/s per volume; 140 MiB/s for Hyperdisk Balanced) is taken to cover the writes a drive
mirrors, and is not checked against the workload; performance provisioned beyond it is not
priced. Node counts never change. Without a device (memory engine, not persisted), the option is
off, with a note.

## Reading a row

| Column | Content |
| --- | --- |
| Configuration | Instance type, badges, vCPU · GiB · drives × GB NVMe · IOPS · arm64, region |
| Nodes | Editable node count |
| Fit | OK, Tight or Insufficient, with the remarks |
| Usage at peak | One gauge per resource, with the ceiling marked |
| Price | $ per node and hour, with its source |
| Cost | $ per month: total, compute (× clusters), shadow volumes, network, and per year |

**Lowest cost** marks the cheapest configuration among those that fit comfortably, alternatives and
dense options included.
