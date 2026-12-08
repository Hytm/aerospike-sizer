# The sizing model

*English · [Français](../fr/sizing-model.md)* · [Documentation index](README.md)

The sizer follows the Aerospike capacity planning guide and shares its conventions with Aerospike
Wellness: for the same node shape and the same hypotheses, both tools give the same node count. The
model lives in `internal/sizing`; its decisions are logged in [`decisions.md`](../decisions.md).

## Demand at the horizon

The growth hypothesis (30 % by default) applies to the records and to the throughput alike: records,
reads/s and writes/s are multiplied by 1 + growth before anything is sized. The replication traffic
follows the same growth.

A record weighs `size + record overhead` bytes; stored, it weighs that × compression (1 without
storage compression). RF copies are stored (1 to 8; 0 is read as 1, more than 8 is sized as 8).

## Storage

```
records on device = stored size × records × RF × (1 + growth) × (1 + write-block overhead)
```

plus, with the primary index on flash, the index blocks (see below) and, with the secondary indexes
on flash, their bytes. Storage is counted in decimal units (TB), as drives are sold.

With the memory engine, the records fill pre-allocated write blocks in memory (7.0+), planned at the
storage fill like a device; nothing is on device unless the namespace is persisted.

A mixed cluster (namespaces in memory and on drives) places the record bytes by shares that
Aerospike Wellness sends: a share in memory, a share on device, a record possibly in both. Without
them, the engine decides.

## Memory

Memory is counted in binary units (GiB), as providers publish it.

- Primary index in RAM: `index bytes per copy (64 B) × records × RF`.
- Primary index on flash: 10 B of RAM per sprig (see all-flash below).
- Secondary indexes: `entries per record × records × 14 B × sparseness × RF`.
- Set indexes: 16 B per record copy.
- Records in memory (memory engine, or the memory share of a mixed cluster), at the storage fill.

The usable RAM of a node is the RAM left after the OS reserve, `max(5 GiB, 10 % of RAM)`, at the
RAM fill (70 %). When records are kept in memory, the ceiling of the memory demand is the weighted
harmonic mean of the RAM fill (for the indexes) and the storage fill (for the records).

## All-flash primary index

With the primary index on flash, the index is made of sprigs: 4 KiB blocks holding up to 64 entries,
filled to the sprig fill (50 %). The sprigs per partition (`partition-tree-sprigs`) are the power of
two, between 256 and 2²⁸, that holds the master records at the horizon at that fill; above 2¹⁵ the
configuration reference asks Enterprise licensees to consult Aerospike Support, which the
explanation says.

- On device: `sprigs per partition × 4096 partitions × RF × 4 KiB`, plus 5 B of roots per sprig.
- In RAM: 10 B per sprig.
- IO: one index block read per read, and one block read and one written for each copy a write
  stores (RF per write).

The memory engine keeps its primary index in memory: an index asked on flash is planned in RAM, with
a note. An index on pmem is planned in RAM too, since no catalog instance has pmem.

## CPU

```
vCPU = (reads/s + writes/s) × (1 + growth) ÷ transactions per vCPU (15,000)
```

at the CPU ceiling (60 %). Every read counts, found or not.

## Device IOPS

Device IO is counted in 4 KiB blocks, the unit of the planning IOPS of the generic node and of the
catalog;
counted in blocks, it bounds the device bandwidth too.

- Reads: `reads/s × reads that find a record × (1 − cache hit) × ⌈stored size ÷ 4 KiB⌉`, with the
  device engine and records of some bytes. A read that finds nothing stops at the primary index. A
  read served by a cache or by memory reads no block.
- Writes: `writes/s × RF × stored size ÷ 4 KiB × defrag (1.3)` whenever records reach a device
  (they fill 8 MiB write blocks: the device writes their bytes).
- Flash index: one block read per read, a read and a write for each copy written (RF per write).

All × (1 + growth), at the IO ceiling (100 % of the sustained IOPS). The sustained IOPS of a node
are its planning IOPS, in 4 KiB blocks, which reads and writes share: for a catalog instance, half
of its published random write IOPS (60,000 per drive for the Azure Lsv3 and Lasv3); for the generic
node, the figure entered.

A mixed cluster counts reads and writes where each namespace serves them: no block read for a
namespace served from memory, no block written for a namespace in memory only.

## Nodes

For each resource:

```
nodes = ⌈demand ÷ (what a node offers at its ceiling)⌉ on the nodes left after the planned loss,
        plus the lost nodes
```

- **Loss**: none, one node (default: N+1) or one rack (`nodes − ⌈nodes ÷ racks⌉` serve; never fewer
  nodes than the loss of one node needs; without racks, the loss of a node).
- **Topology floor**: at least RF + 1 nodes.
- **Racks**: with rack-aware availability zones, the count is rounded up to a multiple of the rack
  count (12 at most), so that every rack holds the same number.
- **Unfit**: a node shape that needs more than 10,000 nodes in service for one resource (before the
  lost nodes are added) does not fit.

The resource that needs the most nodes drives the sizing: the **binding** resource of the result,
named on the badge and detailed in the explanation. A demand that is an exact multiple of a node
takes exactly that many nodes: ratios are rounded up past floating-point error only (10⁻¹²
relative).

## Usage and fit

- **Usage at peak** is the demand over the capacity of every node in service (RAM after the OS
  reserve), as a share of the raw capacity; the gauge marks the ceiling.
- **Load** is the demand over the usable capacity (at the ceilings) of the nodes left after the
  planned loss. Above 100 % a configuration is **insufficient**; above 85 % it is **tight**; at
  85 % or less on every resource it is **comfortable** (OK).
- Remarks say which resource is short or tight, a count under RF + 1, fewer nodes than availability
  zones, a count that does not split evenly over the racks, and fewer than 2 nodes per rack.

## Bounds

Every input has bounds: ceilings from 5 to 100 %, cache at most 100 %, growth from 0 to +10,000 %,
write overhead from 0 to 10, defrag from 1 to 100, 100 to 10,000,000 transactions per vCPU, an OS
reserve of at most 1,000,000 GiB and 90 % of the RAM, a record of at most 8 MiB, the largest
Aerospike stores, at most 8 copies. The other bounds only keep every figure finite: 10¹⁵ records,
10⁹ reads and 10⁹ writes per second, 10⁹ secondary index entries per record, 1 MiB for the index
bytes per copy, the RAM per sprig and a secondary index entry, a sparseness from 1 to 100, a stored
share from 5 to 100 % and compression gains of at most 90 %, 1 to 12 zones, 2 to 8 regions, and a
generic node of at most 100,000 vCPU, 1,000,000 GiB, 100,000 TB and 10⁹ IOPS. A value outside its
bounds is sized at the nearest bound and the answer says so: the bounds are never silent.
