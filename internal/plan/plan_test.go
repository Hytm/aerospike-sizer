package plan

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/Hytm/aerospike-sizer/internal/catalog"
	"github.com/Hytm/aerospike-sizer/internal/network"
	"github.com/Hytm/aerospike-sizer/internal/pricing"
	"github.com/Hytm/aerospike-sizer/internal/sizing"
)

// referenceQuoter prices every node at its reference price, live for AWS (×1.1) to tell sources
// apart; pending makes every quote pending, pendingFor one instance type only.
type referenceQuoter struct {
	pending    bool
	pendingFor string
}

func (q referenceQuoter) Quote(provider, _ string, inst catalog.Instance) pricing.Quote {
	switch {
	case q.pending || inst.Name == q.pendingFor:
		return pricing.Quote{Hourly: inst.PriceHour, Source: pricing.Pending}
	case provider == "aws":
		return pricing.Quote{Hourly: inst.PriceHour * 1.1, Source: pricing.Live}
	}
	return pricing.Quote{Hourly: inst.PriceHour, Source: pricing.Reference}
}

func near(a, b, tolerance float64) bool { return math.Abs(a-b) <= tolerance }

func TestDefaultRequest(t *testing.T) {
	resp := Compute(DefaultRequest(), referenceQuoter{})
	// 240,000 tx/s grow to 312,000: 20.8 vCPU at 60 % of 16 vCPU nodes, plus a spare, over 3 racks.
	if resp.Generic.Nodes != 6 || resp.Generic.Binding != sizing.ByCPU || resp.Generic.Explain == "" || len(resp.Generic.Checks) != 0 {
		t.Errorf("generic = %+v", resp.Generic)
	}
	// The figures decisions T12 and T15 quote: 293,800 IOPS (33,800 of writes, no read cache) and 466,452 GB a month.
	d := resp.Generic.Demand
	if !near(d.IOPS, 293800, 1) || !near(d.WriteIOPS, 33800, 1) || !near(resp.Network.MonthlyGB, 466452.48, 0.01) {
		t.Errorf("IOPS %v (writes %v), %v GB/month", d.IOPS, d.WriteIOPS, resp.Network.MonthlyGB)
	}
	// Storage, RAM and IOPS fit on one node: with the spare, two.
	if resp.Generic.Need[sizing.ByStorage] != 2 || resp.Generic.Need[sizing.ByCPU] != 4 {
		t.Errorf("need = %v", resp.Generic.Need)
	}
	if len(resp.Rows) != 3 || resp.Rows[0].ID != "auto-aws" || resp.Rows[1].Provider != "gcp" || resp.Rows[2].Provider != "azure" {
		t.Fatalf("rows = %+v", resp.Rows)
	}
	for _, r := range resp.Rows {
		if !r.Auto || r.Fit.Status != sizing.OK || r.Nodes%3 != 0 || r.Alternative != nil {
			t.Errorf("%s: auto %v, %s × %d, %s", r.ID, r.Auto, r.Instance.Name, r.Nodes, r.Fit.Status)
		}
		p, _ := catalog.Get(r.Provider)
		if r.Region.ID != p.DefaultRegion {
			t.Errorf("%s: region %s", r.ID, r.Region.ID)
		}
	}
	// Azure does not bill cross-AZ traffic: its network cost is nil.
	if resp.Rows[2].Cost.Network != 0 || resp.Rows[0].Cost.Network <= 0 {
		t.Errorf("network costs: aws %v, azure %v", resp.Rows[0].Cost.Network, resp.Rows[2].Cost.Network)
	}
	if resp.Pending || len(resp.Notes) != 0 {
		t.Errorf("pending %v, notes %q", resp.Pending, resp.Notes)
	}
}

func TestRowCostUsesTheQuotedPrice(t *testing.T) {
	req := DefaultRequest()
	req.Auto = nil
	req.Rows = []RowRequest{{ID: "r1", Provider: "aws", Region: "eu-west-3", Instance: "i4i.xlarge", Nodes: 3}}
	r := Compute(req, referenceQuoter{}).Rows[0]
	if r.Price.Source != pricing.Live || !near(r.Price.Hourly, 0.343*1.1, 1e-9) || !near(r.Cost.Compute, 0.343*1.1*3*730, 1e-6) {
		t.Errorf("row = price %+v, cost %+v", r.Price, r.Cost)
	}
}

func TestRowCostCountsEveryClusterAndTheNetwork(t *testing.T) {
	req := DefaultRequest()
	req.Auto = nil
	req.Network.Mode = network.MultiRegion
	req.Network.Regions = 3
	req.Rows = []RowRequest{{ID: "r1", Provider: "gcp", Region: "europe-west1", Instance: "z3-highmem-16-highlssd", Nodes: 4}}
	resp := Compute(req, referenceQuoter{})
	if len(resp.Rows) != 1 {
		t.Fatalf("rows = %+v", resp.Rows)
	}
	r := resp.Rows[0]
	p, _ := catalog.Get("gcp")
	inst, _ := p.Instance("z3-highmem-16-highlssd")
	want := inst.PriceHour * 4 * 730 * 3
	if !near(r.Cost.Compute, want, 1e-6) || r.Cost.Clusters != 3 || r.Cost.Network != resp.Network.Costs["gcp"] || !near(r.Cost.Total, r.Cost.Compute+r.Cost.Network, 1e-6) {
		t.Errorf("cost = %+v, want compute %v", r.Cost, want)
	}
	// Inter-region traffic is priced with the region rates (0.02 for every provider by default).
	if !near(resp.Network.Costs["gcp"], resp.Network.MonthlyGB*0.02, 1e-6) || !near(resp.Network.Costs["azure"], resp.Network.MonthlyGB*0.02, 1e-6) {
		t.Errorf("network costs = %v for %v GB", resp.Network.Costs, resp.Network.MonthlyGB)
	}
}

func TestNetworkTrafficGrowsWithTheThroughput(t *testing.T) {
	req := DefaultRequest()
	req.Auto = nil
	req.Network.Mode = network.MultiRegion
	req.Network.Regions = 3
	resp := Compute(req, referenceQuoter{})
	// 40,000 writes/s × 1.3 growth × 1,024 B × (3 − 1) regions × (1 − 50 % compression).
	if want := 40000 * 1.3 * 1024 * 2 * 0.5; !near(resp.Network.BytesPerSec["xdr"], want, 1e-6) {
		t.Errorf("xdr = %v B/s, want %v", resp.Network.BytesPerSec["xdr"], want)
	}
}

// The replica writes that cross AZs carry the records as stored (the compression hypothesis), or
// wire-compressed when replica-write compression is on and they are stored plain (T28).
func TestReplicaWritesCrossAZsAsStored(t *testing.T) {
	req := DefaultRequest()
	req.Auto = nil
	req.Hypotheses.Compression = 0.5
	// 40,000 writes/s × 1.3 growth × 1,024 B: the client→master hop crosses 2/3 of the time, whole;
	// the replica to the other rack carries the record as stored, half its size.
	perWrite := 40000 * 1.3 * 1024.0
	resp := Compute(req, referenceQuoter{})
	if want := perWrite * (2.0/3 + 0.5); !near(resp.Network.BytesPerSec["write"], want, 1e-6) || !strings.Contains(resp.Network.Note, "as stored, 50% of its size") {
		t.Errorf("write = %v B/s, want %v; note %q", resp.Network.BytesPerSec["write"], want, resp.Network.Note)
	}
	// Replica-write compression leaves a record compressed at rest as it is …
	req.Network.ReplicationCompression, req.Network.ReplicationCompressionGain = true, 0.6
	resp = Compute(req, referenceQuoter{})
	if want := perWrite * (2.0/3 + 0.5); !near(resp.Network.BytesPerSec["write"], want, 1e-6) || !resp.Settings.ReplicationCompression || resp.Settings.ReplicationCompressionGain != 0.6 {
		t.Errorf("write = %v B/s, want %v; settings %+v", resp.Network.BytesPerSec["write"], want, resp.Settings)
	}
	// … and compresses one stored plain.
	req.Hypotheses.Compression = 1
	resp = Compute(req, referenceQuoter{})
	if want := perWrite * (2.0/3 + 0.4); !near(resp.Network.BytesPerSec["write"], want, 1e-6) || !strings.Contains(resp.Network.Note, "saves 60% of the bytes of each replica write") {
		t.Errorf("write = %v B/s, want %v; note %q", resp.Network.BytesPerSec["write"], want, resp.Network.Note)
	}
	// The gain is bounded like the XDR one, with a note that names it.
	req.Network.ReplicationCompressionGain = 0.95
	resp = Compute(req, referenceQuoter{})
	if len(resp.Clamps) != 1 || resp.Clamps[0].Field != "network.replication_compression_gain" || resp.Clamps[0].Used != network.MaxCompressionGain ||
		resp.Clamps[0].Note != "Replica-write compression gain 95% is above 90%, the most the sizer accepts: sized with 90%." {
		t.Errorf("clamps = %+v", resp.Clamps)
	}
	// Nothing of it touches the node count.
	if base := Compute(DefaultRequest(), referenceQuoter{}); resp.Generic.Nodes != base.Generic.Nodes || resp.Generic.Demand != base.Generic.Demand {
		t.Errorf("nodes %d vs %d", resp.Generic.Nodes, base.Generic.Nodes)
	}
}

// Reads that find no record still cost CPU and cross the network; only their device blocks go.
func TestReadsThatFindNothingKeepTheirCPUAndNetwork(t *testing.T) {
	all := Compute(DefaultRequest(), referenceQuoter{})
	if all.Workload.ReadsFound == nil || *all.Workload.ReadsFound != 1 {
		t.Fatalf("default share of reads found = %v, want 1", all.Workload.ReadsFound)
	}
	req := DefaultRequest()
	found := 0.37
	req.Workload.ReadsFound = &found
	resp := Compute(req, referenceQuoter{})
	d, base := resp.Generic.Demand, all.Generic.Demand
	// 260,000 reads/s at the horizon, 37 % of them on the device: 96,200 read IOPS next to 33,800 of writes.
	if !near(d.ReadIOPS, 96200, 1e-6) || !near(d.IOPS, 96200+33800, 1e-6) || *resp.Workload.ReadsFound != 0.37 {
		t.Errorf("read IOPS %v, IOPS %v, share echoed %v", d.ReadIOPS, d.IOPS, *resp.Workload.ReadsFound)
	}
	if d.CPU != base.CPU || d.TPS != base.TPS || resp.Network.MonthlyGB != all.Network.MonthlyGB || resp.Generic.Nodes != all.Generic.Nodes {
		t.Errorf("CPU %v (was %v), traffic %v GB/month (was %v), nodes %d (was %d)", d.CPU, base.CPU, resp.Network.MonthlyGB, all.Network.MonthlyGB, resp.Generic.Nodes, all.Generic.Nodes)
	}
}

func TestTightRowGetsAComfortableAlternative(t *testing.T) {
	req := DefaultRequest()
	req.Auto = nil
	req.Workload.ReadsPerSec = 50000 // 117,000 tx/s at the horizon: CPU at 81 % of the usable vCPUs, RAM is the matter
	// 3 × i4i.2xlarge, one down: 2 × 40.3 GiB of usable RAM (64 GiB − 6.4 GiB reserve, × 70 %) for 77.5 GiB of index (96 %): tight.
	req.Rows = []RowRequest{{ID: "r1", Provider: "aws", Region: "eu-west-3", Instance: "i4i.2xlarge", Nodes: 3}}
	resp := Compute(req, referenceQuoter{})
	r := resp.Rows[0]
	if r.Fit.Status != sizing.Tight || !near(r.Fit.Load[sizing.ByRAM], 0.961, 0.001) || r.Alternative == nil {
		t.Fatalf("row = %+v", r)
	}
	if r.Alternative.ID != "r1/alt" || r.Alternative.Instance.Name != "i3en.3xlarge" || r.Alternative.Nodes != 3 || r.Alternative.Fit.Status != sizing.OK {
		t.Errorf("alternative = %+v", r.Alternative)
	}
	// A pending price on the alternative alone keeps the answer pending.
	resp = Compute(req, referenceQuoter{pendingFor: "i3en.3xlarge"})
	if r := resp.Rows[0]; !resp.Pending || r.Price.Source != pricing.Live || r.Alternative.Price.Source != pricing.Pending {
		t.Errorf("pending %v, row price %+v, alternative price %+v", resp.Pending, r.Price, r.Alternative.Price)
	}
}

func TestAlternativesOnlyWhenAnotherShapeSolvesIt(t *testing.T) {
	req := DefaultRequest()
	req.Auto = nil
	req.Workload.ReadsPerSec = 50000
	req.Rows = []RowRequest{
		{ID: "uneven", Provider: "aws", Region: "eu-west-3", Instance: "i4i.4xlarge", Nodes: 4}, // tight: 4 nodes over 3 racks
		{ID: "short", Provider: "aws", Region: "eu-west-3", Instance: "i4i.large", Nodes: 3},    // insufficient RAM
	}
	resp := Compute(req, referenceQuoter{})
	if r := resp.Rows[0]; r.Fit.Status != sizing.Tight || r.Alternative != nil {
		t.Errorf("uneven racks: %s, alternative %+v", r.Fit.Status, r.Alternative)
	}
	if r := resp.Rows[1]; r.Fit.Status != sizing.Short || r.Alternative == nil || r.Alternative.Fit.Status != sizing.OK {
		t.Errorf("insufficient RAM: %s, alternative %+v", r.Fit.Status, r.Alternative)
	}
}

// A shape whose RAM all goes to the OS reserve is skipped: the alternative is the next one that fits.
func TestAlternativeSkipsShapesWithoutUsableRAM(t *testing.T) {
	req := DefaultRequest()
	req.Auto = nil
	req.Hypotheses.OSReserveGiB = 16
	req.Workload = sizing.Workload{ObjectSize: 1024, Objects: 125e6, ReadsPerSec: 1000, WritesPerSec: 100, RF: 2, Engine: sizing.Device}
	req.Rows = []RowRequest{{ID: "r1", Provider: "aws", Region: "eu-west-3", Instance: "i4i.xlarge", Nodes: 3}}
	r := Compute(req, referenceQuoter{}).Rows[0]
	if r.Fit.Status != sizing.Tight || r.Alternative == nil || r.Alternative.Instance.Name != "i4i.2xlarge" {
		t.Errorf("row = %s, alternative %+v", r.Fit.Status, r.Alternative)
	}
}

// The add row's draft is sized as the recommendation sizes its type (T30): the recommended type
// gets the recommended count; a type that suits the workload at no count gets none; an unknown
// type, or one the region does not offer, gets no draft and no note.
func TestDraftIsSizedLikeARecommendation(t *testing.T) {
	req := DefaultRequest()
	rec := Compute(req, referenceQuoter{}).Rows[0]
	req.Draft = &DraftRequest{Provider: rec.Provider, Region: rec.Region.ID, Instance: rec.Instance.Name}
	resp := Compute(req, referenceQuoter{})
	if d := resp.Draft; d == nil || d.Nodes != rec.Nodes || d.Status != sizing.OK || d.Instance != rec.Instance.Name || d.Region != rec.Region.ID {
		t.Errorf("draft = %+v, recommendation %d × %s", resp.Draft, rec.Nodes, rec.Instance.Name)
	}
	req.Workload.Objects = 1e14 // 16 PB of primary index
	if d := Compute(req, referenceQuoter{}).Draft; d == nil || d.Nodes != 0 || d.Status != sizing.Short {
		t.Errorf("oversized: draft = %+v", d)
	}
	req = DefaultRequest()
	for _, d := range []DraftRequest{{Provider: "aws", Region: "eu-west-3", Instance: "nope"}, {Provider: "nope", Region: "x", Instance: "y"}, {Provider: "aws", Region: "nope", Instance: rec.Instance.Name}} {
		req.Draft = &d
		if resp := Compute(req, referenceQuoter{}); resp.Draft != nil || len(resp.Notes) != 0 {
			t.Errorf("%+v: draft = %+v, notes %q", d, resp.Draft, resp.Notes)
		}
	}
	if resp := Compute(DefaultRequest(), referenceQuoter{}); resp.Draft != nil {
		t.Errorf("no draft asked: draft = %+v", resp.Draft)
	}
}

func TestOversizedWorkloadLeavesANotePerProvider(t *testing.T) {
	req := DefaultRequest()
	req.Workload.Objects = 1e14 // 16 PB of primary index
	resp := Compute(req, referenceQuoter{})
	if resp.Generic.Nodes != 0 || len(resp.Rows) != 0 || len(resp.Notes) != 3 || resp.Notes[0] != "AWS: no instance type of the catalog offered in eu-west-3 · Paris suits this workload." {
		t.Errorf("generic nodes %d, rows %d, notes %q", resp.Generic.Nodes, len(resp.Rows), resp.Notes)
	}
}

func TestGenericChecksAndNotes(t *testing.T) {
	// RF1 over three AZs without rack-awareness: two nodes meet the RF+1 floor but not the AZ spread.
	req := DefaultRequest()
	req.Auto = nil
	req.Workload = sizing.Workload{ObjectSize: 100, Objects: 1e6, ReadsPerSec: 100, WritesPerSec: 10, RF: 1, Engine: sizing.Device}
	req.Network.RackAware = false
	resp := Compute(req, referenceQuoter{})
	if resp.Generic.Nodes != 2 || len(resp.Generic.Checks) != 1 || !strings.Contains(resp.Generic.Checks[0], "Fewer nodes than configured AZs (3)") {
		t.Errorf("generic = %d nodes, checks %q", resp.Generic.Nodes, resp.Generic.Checks)
	}
	// A rack loss cannot be planned for without rack-aware AZs: the note says what is planned instead.
	req = DefaultRequest()
	req.Auto = nil
	req.Hypotheses.Loss = sizing.RackLoss
	req.Network.RackAware = false
	if resp := Compute(req, referenceQuoter{}); len(resp.Notes) != 1 || !strings.Contains(resp.Notes[0], "loss of one node") {
		t.Errorf("notes = %q", resp.Notes)
	}
	req.Network.RackAware = true
	if resp := Compute(req, referenceQuoter{}); len(resp.Notes) != 0 {
		t.Errorf("notes = %q", resp.Notes)
	}
	req.Network.Mode = network.MultiRegion
	if resp := Compute(req, referenceQuoter{}); len(resp.Notes) != 1 {
		t.Errorf("notes = %q", resp.Notes)
	}
}

// A demand that is an exact multiple of the generic node is sized at that count, and its load of
// 100 % is tight, not short (T18).
func TestGenericAtAnExactMultipleOfTheNode(t *testing.T) {
	req := DefaultRequest()
	req.Auto = nil
	req.Workload = sizing.Workload{ObjectSize: 100, Objects: 1000, ReadsPerSec: 504000, WritesPerSec: 504000, RF: 1, Engine: sizing.Memory}
	req.Node = Node{VCPU: 16, RAMGiB: 1024, StorageTB: 10, IOPS: 1e6}
	req.Hypotheses.Growth, req.Hypotheses.Loss = 0, sizing.NoLoss
	req.Network.AZs = 1
	g := Compute(req, referenceQuoter{}).Generic
	if g.Nodes != 7 || g.Binding != sizing.ByCPU || len(g.Checks) != 1 || g.Checks[0] != "CPU tight: 100% of the usable capacity." {
		t.Errorf("generic = %d nodes bound by %s, checks %q; want 7 by cpu, tight", g.Nodes, g.Binding, g.Checks)
	}
}

func TestUnknownRowsAreIgnoredWithANote(t *testing.T) {
	req := DefaultRequest()
	req.Auto = []string{"aws"}
	req.Rows = []RowRequest{
		{ID: "a", Provider: "oracle", Region: "x", Instance: "y", Nodes: 3},
		{ID: "b", Provider: "aws", Region: "mars-1", Instance: "i4i.large", Nodes: 3},
		{ID: "c", Provider: "aws", Region: "eu-west-3", Instance: "i4i.large", Nodes: -4},
	}
	resp := Compute(req, referenceQuoter{pending: true})
	if len(resp.Rows) != 2 || resp.Rows[1].ID != "c" || resp.Rows[1].Nodes != 1 || len(resp.Notes) != 2 {
		t.Errorf("rows %+v, notes %q", resp.Rows, resp.Notes)
	}
	if !resp.Pending {
		t.Error("pending prices must be reported")
	}
}

// A type the region does not offer is ignored with a note, as an unknown one is, and never offered
// as a recommendation or an alternative there.
func TestTypesNotOfferedInTheRegionAreIgnored(t *testing.T) {
	req := DefaultRequest()
	req.Auto = []string{"aws"}
	req.Rows = []RowRequest{
		{ID: "paris", Provider: "aws", Region: "eu-west-3", Instance: "r6id.xlarge", Nodes: 3},
		{ID: "ireland", Provider: "aws", Region: "eu-west-1", Instance: "r6id.xlarge", Nodes: 3},
	}
	resp := Compute(req, referenceQuoter{})
	want := `AWS: instance type "r6id.xlarge" is not offered in eu-west-3 · Paris, ignored.`
	if len(resp.Rows) != 2 || resp.Rows[1].ID != "ireland" || len(resp.Notes) != 1 || resp.Notes[0] != want {
		t.Fatalf("rows %d, notes %q", len(resp.Rows), resp.Notes)
	}
	for _, r := range resp.Rows {
		for _, c := range []*Row{&r, r.Alternative} {
			if c != nil && !c.Instance.OfferedIn(c.Region.ID) {
				t.Errorf("%s: %s is not offered in %s", c.ID, c.Instance.Name, c.Region.ID)
			}
		}
	}
}

// The recommendation is made among the types the row's region offers (T19): for a small workload
// the whole AWS catalog would give r6id.large × 3, a type Paris does not offer.
func TestRecommendationTakesOnlyTypesTheRegionOffers(t *testing.T) {
	req := DefaultRequest()
	req.Auto = []string{"aws"}
	req.Workload.Objects, req.Workload.ReadsPerSec, req.Workload.WritesPerSec = 1e6, 1000, 100
	resp := Compute(req, referenceQuoter{})
	if len(resp.Rows) != 1 || len(resp.Notes) != 0 {
		t.Fatalf("rows %+v, notes %q", resp.Rows, resp.Notes)
	}
	r := resp.Rows[0]
	if r.Region.ID != "eu-west-3" || !r.Instance.OfferedIn(r.Region.ID) || r.Instance.Name != "i8g.large" || r.Nodes != 3 {
		t.Errorf("recommendation = %s × %d in %s; want i8g.large × 3 in eu-west-3", r.Instance.Name, r.Nodes, r.Region.ID)
	}
}

func TestSettingsComeBackNormalized(t *testing.T) {
	req := DefaultRequest()
	req.Network.AZs = 1
	resp := Compute(req, referenceQuoter{})
	if resp.Settings.RackAware || resp.Layout.Racks != 1 || resp.Network.MonthlyGB != 0 {
		t.Errorf("settings %+v, layout %+v, traffic %v GB", resp.Settings, resp.Layout, resp.Network.MonthlyGB)
	}
}

func TestNodeAmountsAreBounded(t *testing.T) {
	n := Node{VCPU: -1, RAMGiB: 1e30, StorageTB: 1e30, IOPS: 1e30}
	a := n.Amounts()
	if a.CPU != 0 || a.RAM != MaxNodeRAMGiB*catalog.GiB || a.Storage != MaxNodeStorageTB*1e12 || a.IOPS != MaxNodeIOPS {
		t.Errorf("amounts = %+v", a)
	}
	want := []sizing.Clamp{
		{Field: "node.vcpu", Given: -1, Used: 0}, {Field: "node.ram_gib", Given: 1e30, Used: MaxNodeRAMGiB},
		{Field: "node.storage_tb", Given: 1e30, Used: MaxNodeStorageTB}, {Field: "node.iops", Given: 1e30, Used: MaxNodeIOPS},
	}
	if _, clamps := n.Bounded(); !slices.Equal(clamps, want) {
		t.Errorf("clamps = %+v", clamps)
	}
	if _, clamps := DefaultRequest().Node.Bounded(); len(clamps) != 0 {
		t.Errorf("default node clamps = %+v", clamps)
	}
}

// A memory namespace is sized with the RAM ceiling its records call for: between the storage fill
// (records) and the RAM fill (indexes), and the answer says so.
func TestMemoryNamespaceIsPlannedAtTheStorageFill(t *testing.T) {
	req := DefaultRequest()
	req.Auto = nil
	req.Workload.Engine = sizing.Memory
	resp := Compute(req, referenceQuoter{})
	d := resp.Generic.Demand
	share := d.DataRAM / d.RAM
	if want := 1 / ((1-share)/0.7 + share/0.5); !near(resp.Hypotheses.RAMFill, want, 1e-9) || resp.Hypotheses.RAMFill >= 0.7 || resp.Hypotheses.RAMFill <= 0.5 {
		t.Errorf("RAM fill = %v, want %v", resp.Hypotheses.RAMFill, want)
	}
	if !near(resp.Generic.Usable.RAM, resp.Hypotheses.RAMFill*(128-12.8)*catalog.GiB, 1) {
		t.Errorf("usable RAM = %v", resp.Generic.Usable.RAM)
	}
	if resp.Generic.Binding != sizing.ByRAM || !strings.Contains(resp.Generic.Explain, "51% of RAM") || !strings.Contains(resp.Generic.Explain, "50% storage fill of the records in memory") {
		t.Errorf("explanation = %q", resp.Generic.Explain)
	}
	req.Workload.Engine = sizing.Device
	if resp := Compute(req, referenceQuoter{}); resp.Hypotheses.RAMFill != 0.7 {
		t.Errorf("device engine: RAM fill = %v", resp.Hypotheses.RAMFill)
	}
}

// The primary index cannot be on flash with the memory engine (configuration reference, 7.0): the
// sizer plans it in RAM and says so in the notes, a rewrite and not a clamp. Bytes per record copy
// above their bound are a clamp, with their own wording. An index planned as asked gets neither.
func TestIndexPlannedOtherwiseThanAskedIsNoted(t *testing.T) {
	req := DefaultRequest()
	req.Auto = nil
	req.Workload.Engine, req.Workload.IndexOn = sizing.Memory, sizing.OnFlash
	resp := Compute(req, referenceQuoter{})
	if resp.Workload.IndexOn != sizing.InRAM || len(resp.Notes) != 1 || !strings.Contains(resp.Notes[0], "planned in RAM") || len(resp.Clamps) != 0 {
		t.Errorf("memory engine: index %s, notes %q, clamps %+v", resp.Workload.IndexOn, resp.Notes, resp.Clamps)
	}
	req.Workload.Engine = sizing.Device
	if resp := Compute(req, referenceQuoter{}); resp.Workload.IndexOn != sizing.OnFlash || len(resp.Notes) != 0 {
		t.Errorf("device engine: index %s, notes %q", resp.Workload.IndexOn, resp.Notes)
	}
	req.Workload.IndexOn = sizing.InRAM
	req.Hypotheses.IndexBytes = 2e6
	resp = Compute(req, referenceQuoter{})
	want := "Primary index: 2,000,000 B per record copy asked, 1,048,576 B planned, the most an estimate accepts."
	if resp.Hypotheses.IndexBytes != sizing.MaxBytesPerEntry || len(resp.Notes) != 0 || len(resp.Clamps) != 1 ||
		resp.Clamps[0].Field != "hypotheses.index_bytes" || resp.Clamps[0].Note != want {
		t.Errorf("index %v B per copy, notes %q, clamps %+v", resp.Hypotheses.IndexBytes, resp.Notes, resp.Clamps)
	}
	// An effective figure under 64 B, as wellness sends it for namespaces storing fewer copies than
	// RF, is planned as sent: 43.68 B per copy of every record grown by 30 %, RF2.
	req.Hypotheses.IndexBytes = 43.68
	resp = Compute(req, referenceQuoter{})
	if want := 43.68 * req.Workload.Objects * 1.3 * 2; !near(resp.Generic.Demand.Index, want, want*1e-9) || len(resp.Notes) != 0 || len(resp.Clamps) != 0 {
		t.Errorf("index %v B, want %v; notes %q, clamps %+v", resp.Generic.Demand.Index, want, resp.Notes, resp.Clamps)
	}
}

// A recommendation with one node per rack gets a dense option: the same rule with three nodes in
// every rack at least, evaluated like any row, under the recommendation that stays the best score
// (T24). With the form as it opens, Google's 3 × c3-standard-22-lssd get 12 × c4a-highmem-4-lssd,
// which cost less a month (the score, not the cost, penalizes nodes); AWS and Azure hold 4 and 3
// per rack.
func TestSparseRecommendationGetsADenseOption(t *testing.T) {
	resp := Compute(DefaultRequest(), referenceQuoter{})
	if len(resp.Rows) != 3 || resp.Rows[0].Dense != nil || resp.Rows[2].Dense != nil {
		t.Fatalf("rows = %+v", resp.Rows)
	}
	r := resp.Rows[1]
	sparse := "Only 1 node(s) per rack (3 over 3 racks): at least 2 per rack are recommended, ideally 3."
	if r.Instance.Name != "c3-standard-22-lssd" || r.Nodes != 3 || r.Fit.Status != sizing.OK || !slices.Contains(r.Fit.Checks, sparse) || r.Dense == nil {
		t.Fatalf("gcp = %+v", r)
	}
	d := r.Dense
	if d.ID != "auto-gcp/dense" || d.Auto || d.Instance.Name != "c4a-highmem-4-lssd" || d.Nodes != 12 || d.Fit.Status != sizing.OK ||
		slices.Contains(d.Fit.Checks, sparse) || d.Alternative != nil || d.Dense != nil || d.Region.ID != r.Region.ID || d.Cost.Total >= r.Cost.Total {
		t.Errorf("dense option = %+v", d)
	}
	// A tiny workload sits at the floor of three nodes everywhere: every provider gets its option,
	// nine of the same type; the generic sizing carries the remark.
	req := DefaultRequest()
	req.Workload.Objects, req.Workload.ReadsPerSec, req.Workload.WritesPerSec = 1e3, 10, 1
	resp = Compute(req, referenceQuoter{})
	if resp.Generic.Nodes != 3 || !slices.Equal(resp.Generic.Checks, []string{sparse}) {
		t.Errorf("generic = %d nodes, checks %q", resp.Generic.Nodes, resp.Generic.Checks)
	}
	for _, r := range resp.Rows {
		if r.Nodes != 3 || r.Dense == nil || r.Dense.Nodes != 9 || r.Dense.Instance.Name != r.Instance.Name || r.Dense.Fit.Status != sizing.OK {
			t.Errorf("%s: %s × %d, dense %+v", r.ID, r.Instance.Name, r.Nodes, r.Dense)
		}
	}
	// One rack has no such rule; a pending price on the option alone keeps the answer pending.
	req.Network.AZs = 1
	for _, r := range Compute(req, referenceQuoter{}).Rows {
		if r.Dense != nil || len(r.Fit.Checks) != 1 {
			t.Errorf("one AZ: %s has a dense option %+v, checks %q", r.ID, r.Dense, r.Fit.Checks)
		}
	}
	if resp := Compute(DefaultRequest(), referenceQuoter{pendingFor: "c4a-highmem-4-lssd"}); !resp.Pending || resp.Rows[1].Price.Source == pricing.Pending {
		t.Errorf("pending %v, row price %+v", resp.Pending, resp.Rows[1].Price)
	}
}
