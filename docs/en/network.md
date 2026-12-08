# Network and replication

*English · [Français](../fr/network.md)* · [Documentation index](README.md)

The network panel estimates the traffic that replication sends across billing boundaries, on the
reads and writes at the planning horizon (growth included), and what it costs per provider every
month. The model lives in `internal/network`.

Two deployments are modelled: one region whose nodes spread over availability zones, or one cluster
per region linked by XDR.

## Single region, multiple availability zones

Each write is one hop from the client to the master and RF − 1 replica writes from the master to
the replicas; each read is one hop from the client to a node. A hop that lands in another
availability zone is billed.

Without rack-awareness, placement ignores the zones: every hop lands in another zone with
probability `(AZs − 1) ÷ AZs`, whatever the client placement.

With **rack-awareness** (one rack ID per zone), each write ships one replica to
`min(RF, AZs) − 1` other racks, one per rack; the copies beyond one per rack go to random nodes, in another zone
`(AZs − 1) ÷ AZs` of the time. The master is hash-placed, so the client-to-master hop crosses zones
for `(AZs − 1) ÷ AZs` of the writes, unless Active Rack pins it.

- **Active Rack** (Enterprise 7.2+) pins every master on one rack. It engages only when every rack
  holds a full copy (AZs ≤ RF); otherwise the traffic is computed without it, with a warning. With
  the clients in the active rack's zone (**client placement**: the active rack's AZ), the
  client-to-master hop stays local and, of the reads, only the **residual cross-AZ reads** (fallback
  and rebalancing, 3 % by default) are billed; the replica writes to the other racks still cross
  zones. With clients in every zone, they reach the master across
  zones `(AZs − 1) ÷ AZs` of the time.
- **Local read**: a client reads the replica of its own rack when one exists, `min(1, RF ÷ AZs)` of
  the time; the other reads cross zones. Off, reads go to the master, `(AZs − 1) ÷ AZs` of them in
  another zone.

A single zone bills nothing: replicas protect against a node failure, not against a zone outage,
which a warning says.

### What a replica write carries

A replica write carries the record as stored. A record compressed at rest (storage compression)
crosses the fabric in that form, which replica-write compression leaves as it is. A record stored
plain is compressed on the wire when **replica-write compression** (Aerospike 8.2,
`replication-compression-mode` zstd or delta-zstd) is on, by the share its slider saves. The
client-to-master hop and the reads carry the record whole.

### Warnings

- No rack-awareness over several zones: hash placement puts every copy of about one record in
  `AZs^(RF−1)` in the same zone, which a zone outage loses. Set one rack ID per zone.
- Active Rack with more zones than copies: it does not engage.
- RF above the zone count: a zone holds two copies of some records, so an outage loses more than
  one copy.

## Multiple regions, XDR

One cluster per region; every region receives every write.

```
XDR volume = writes/s × record size × (regions − 1)
```

- **Active-active mesh**: every region ships its writes to every other region.
- **Hub and spoke**: the hub ships every write to each spoke and forwards a spoke's writes to the
  other spokes; the volume is the same.
- **XDR compression** (zstd) saves the share its slider sets (50 % by default).

Compute is counted for one cluster in each region, each sized for the reads/s and writes/s entered
(enter the reads one region serves if they differ). The cross-AZ replication inside each region is
not included.

## Rates and cost

```
GB/month = bytes/s × 730 × 3600 ÷ 10⁹
cost     = GB/month × rate
```

The rates are editable per provider; their defaults are the list prices read on 2026-11-11:

| Provider | Cross-AZ ($/GB) | Cross-region ($/GB) |
| --- | --- | --- |
| AWS | 0.02 (0.01 each way, both billed) | 0.02 |
| Google Cloud | 0.01 (egress only; billed $0.01 per GiB, entered here per GB) | 0.02 (per GiB) |
| Microsoft Azure | 0 (free since May 2024) | 0.02 |

Cross-region rates are those of two regions of the same continent; other pairs cost more. Check the
current billing of your provider.

## What the estimate leaves out

Migrations, SMD sync and rebalancing traffic (transient), the intra-zone traffic, and the cross-AZ
traffic inside each region of an XDR deployment.
