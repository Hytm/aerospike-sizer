package plan

import (
	"bufio"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/Hytm/aerospike-sizer/internal/catalog"
	"github.com/Hytm/aerospike-sizer/internal/network"
	"github.com/Hytm/aerospike-sizer/internal/pricing"
	"github.com/Hytm/aerospike-sizer/internal/sizing"
)

type pick struct {
	instance string
	nodes    int
}

// The form opens on demand in each provider's default region, with the picks of decision T19; on
// the one-year commitment basis in US East, as aerospike-wellness asks, every row is priced at the
// reference one-year rate, never pending (T21).
func TestPricingChoosesTheRegionAndTheBasis(t *testing.T) {
	want := map[string]pick{"aws": {"i8g.xlarge", 12}, "gcp": {"c3-standard-22-lssd", 3}, "azure": {"L8as_v3", 9}}
	def := Compute(DefaultRequest(), referenceQuoter{})
	if def.Pricing.Basis != catalog.OnDemand || len(def.Rows) != 3 {
		t.Fatalf("default: pricing %+v, %d rows", def.Pricing, len(def.Rows))
	}
	for _, r := range def.Rows {
		p, _ := catalog.Get(r.Provider)
		if r.Region.ID != p.DefaultRegion || def.Pricing.Regions[r.Provider] != p.DefaultRegion || r.Price.Basis != catalog.OnDemand ||
			want[r.Provider] != (pick{r.Instance.Name, r.Nodes}) {
			t.Errorf("default %s: %s %s × %d (%s)", r.Provider, r.Region.ID, r.Instance.Name, r.Nodes, r.Price.Basis)
		}
	}

	req := DefaultRequest()
	req.Pricing = Pricing{Basis: catalog.Commitment1Y, Regions: catalog.PricesRegion}
	resp := Compute(req, referenceQuoter{pending: true})
	if resp.Pending || resp.Pricing.Basis != catalog.Commitment1Y || len(resp.Notes) != 0 || len(resp.Rows) != 3 {
		t.Fatalf("commitment: pending %v, pricing %+v, notes %q, %d rows", resp.Pending, resp.Pricing, resp.Notes, len(resp.Rows))
	}
	// The same types: $1,949, $1,757 and $2,623 of compute a month.
	compute := map[string]float64{"aws": 1949, "gcp": 1757, "azure": 2623}
	for _, r := range resp.Rows {
		q := r.Price
		if r.Region.ID != catalog.PricesRegion[r.Provider] || want[r.Provider] != (pick{r.Instance.Name, r.Nodes}) ||
			q != (pricing.Quote{Hourly: r.Instance.Reserved1YHour, Source: pricing.Reference, Basis: catalog.Commitment1Y}) ||
			!near(r.Cost.Compute, q.Hourly*float64(r.Nodes)*catalog.HoursPerMonth, 1e-6) || !near(r.Cost.Compute, compute[r.Provider], 0.5) {
			t.Errorf("commitment %s: %s %s × %d, %+v, compute %v", r.Provider, r.Region.ID, r.Instance.Name, r.Nodes, q, r.Cost.Compute)
		}
	}
}

// A configuration the user added keeps its own region, and the basis prices it and its alternative.
func TestPricingBasisPricesAddedRowsInTheirRegion(t *testing.T) {
	req := DefaultRequest()
	req.Auto = nil
	req.Pricing.Basis = catalog.Commitment1Y
	req.Rows = []RowRequest{{ID: "tight", Provider: "aws", Region: "eu-west-3", Instance: "i4i.2xlarge", Nodes: 3}}
	resp := Compute(req, referenceQuoter{})
	if len(resp.Rows) != 1 {
		t.Fatalf("rows %+v", resp.Rows)
	}
	r := resp.Rows[0]
	if r.Region.ID != "eu-west-3" || r.Price.Basis != catalog.Commitment1Y || r.Price.Hourly != r.Instance.Reserved1YHour || r.Alternative == nil ||
		r.Alternative.Price.Basis != catalog.Commitment1Y || r.Alternative.Price.Hourly != r.Alternative.Instance.Reserved1YHour {
		t.Errorf("row %+v, alternative %+v", r, r.Alternative)
	}
}

func TestUnknownPricingFallsBackWithANote(t *testing.T) {
	req := DefaultRequest()
	req.Pricing = Pricing{Basis: "reserved", Regions: map[string]string{"aws": "mars-1", "gcp": "us-east1"}}
	resp := Compute(req, referenceQuoter{})
	wantNotes := []string{`Unknown pricing basis "reserved": on-demand prices used.`, `AWS: unknown region "mars-1" for the recommendation, eu-west-3 · Paris used instead.`}
	if !slices.Equal(resp.Notes, wantNotes) || resp.Pricing.Basis != catalog.OnDemand ||
		resp.Pricing.Regions["aws"] != "eu-west-3" || resp.Pricing.Regions["gcp"] != "us-east1" || resp.Pricing.Regions["azure"] != "francecentral" {
		t.Errorf("notes %q, pricing %+v", resp.Notes, resp.Pricing)
	}
	for _, r := range resp.Rows {
		if r.Region.ID != resp.Pricing.Regions[r.Provider] || r.Price.Basis != catalog.OnDemand {
			t.Errorf("%s: region %s, basis %s", r.Provider, r.Region.ID, r.Price.Basis)
		}
	}
}

// A request decodes into DefaultRequest's map of regions: each call gives a new one, so that the
// regions of a request never reach the next.
func TestDefaultPricingIsNewOnEveryCall(t *testing.T) {
	req := DefaultRequest()
	if err := json.Unmarshal([]byte(`{"pricing":{"regions":{"aws":"us-east-1"}}}`), &req); err != nil {
		t.Fatal(err)
	}
	if req.Pricing.Regions["aws"] != "us-east-1" || req.Pricing.Regions["gcp"] != "europe-west1" {
		t.Errorf("decoded regions %v: a region left out keeps its default", req.Pricing.Regions)
	}
	if got := DefaultRequest().Pricing.Regions["aws"]; got != "eu-west-3" {
		t.Errorf("the next default request recommends AWS in %s", got)
	}
}

// The requests aerospike-wellness sends for six synthetic clusters get the configurations its
// machine comparison recommends: its tests hold the same table (decision T21, its T49), and both
// change together.
func TestWellnessRequestsGetWellnessPicks(t *testing.T) {
	want := map[string]map[string]pick{
		"device-storage": {"aws": {"i4i.2xlarge", 9}, "gcp": {"c3-standard-8-lssd", 18}, "azure": {"L8as_v3", 9}},
		"memory-ram":     {"aws": {"r6id.4xlarge", 14}, "gcp": {"c4a-highmem-32-lssd", 8}, "azure": {"L16as_v3", 14}},
		"cpu-3-racks":    {"aws": {"i8g.16xlarge", 6}, "gcp": {"c3-standard-22-lssd", 15}, "azure": {"L32as_v3", 12}},
		"rf3-rack-loss":  {"aws": {"i8g.2xlarge", 15}, "gcp": {"z3-highmem-16-highlssd", 6}, "azure": {"L16as_v3", 9}},
		"floor":          {"aws": {"r6id.large", 3}, "gcp": {"c3-standard-4-lssd", 3}, "azure": {"L8as_v3", 3}},
		"huge":           {"aws": {"i7ie.48xlarge", 52}, "gcp": {"z3-highmem-88-highlssd", 160}, "azure": {"L80as_v3", 320}},
	}
	f, err := os.Open("testdata/wellness-requests.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	in := bufio.NewScanner(f)
	seen := map[string]bool{}
	for in.Scan() {
		var v struct {
			Key     string          `json:"key"`
			Request json.RawMessage `json:"request"`
		}
		req := DefaultRequest()
		if err := json.Unmarshal(in.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(v.Request, &req); err != nil {
			t.Fatalf("%s: %v", v.Key, err)
		}
		seen[v.Key] = true
		resp := Compute(req, referenceQuoter{})
		if len(resp.Rows) != 3 || len(resp.Notes) != 0 || resp.Pricing.Basis != catalog.Commitment1Y {
			t.Errorf("%s: %d rows, notes %q, pricing %+v", v.Key, len(resp.Rows), resp.Notes, resp.Pricing)
		}
		for _, r := range resp.Rows {
			if got := (pick{r.Instance.Name, r.Nodes}); got != want[v.Key][r.Provider] || r.Fit.Status != sizing.OK {
				t.Errorf("%s %s: %v (%s), want %v", v.Key, r.Provider, got, r.Fit.Status, want[v.Key][r.Provider])
			}
		}
	}
	if err := in.Err(); err != nil {
		t.Fatal(err)
	}
	if len(seen) != len(want) {
		t.Errorf("%d vectors, want %d", len(seen), len(want))
	}
}

// With shadow drives (T23), every row prices the shadow volumes of its nodes, one per drive in
// whole GiB at the provider's reference rate, in its cost and in the recommendation: AWS turns to a
// leaner type than the i8g.xlarge it recommends without them, and the alternative of a tight row
// is the cheapest comfortable type volumes included.
func TestShadowDrivesArePricedAndRecommendedOn(t *testing.T) {
	req := DefaultRequest()
	req.Workload.Shadow = true
	resp := Compute(req, referenceQuoter{})
	if !resp.Workload.Shadow || len(resp.Notes) != 0 || len(resp.Rows) != 3 {
		t.Fatalf("shadow %v, notes %q, %d rows", resp.Workload.Shadow, resp.Notes, len(resp.Rows))
	}
	plain := Compute(DefaultRequest(), referenceQuoter{})
	for i, r := range resp.Rows {
		p, _ := catalog.Get(r.Provider)
		gib := r.Instance.ShadowGiB()
		if r.Shadow == nil || r.Shadow.Volumes != r.Instance.Drives || r.Shadow.GiB != gib || r.Shadow.GiBMonth != p.Shadow.GiBMonth ||
			r.Shadow.Hourly != p.Shadow.Hourly(gib) || r.Shadow.AsOf != catalog.ShadowPricesAsOf || r.Shadow.Label != p.Shadow.Label {
			t.Errorf("%s: shadow %+v", r.Provider, r.Shadow)
		}
		want := gib * p.Shadow.GiBMonth * float64(r.Nodes)
		if !near(r.Cost.Shadow, want, 1e-6) || !near(r.Cost.Total, r.Cost.Compute+r.Cost.Shadow+r.Cost.Network, 1e-6) || r.Cost.Shadow <= 0 {
			t.Errorf("%s: cost %+v, want %v of shadow volumes", r.Provider, r.Cost, want)
		}
		// The instance price itself does not change: the volumes are a cost of their own.
		if r.Price != plain.Rows[i].Price {
			t.Errorf("%s: price %+v, without shadow drives %+v", r.Provider, r.Price, plain.Rows[i].Price)
		}
	}
	if plain.Rows[0].Shadow != nil || plain.Rows[0].Cost.Shadow != 0 {
		t.Errorf("without shadow drives: %+v, cost %+v", plain.Rows[0].Shadow, plain.Rows[0].Cost)
	}
	// The default example is bound by its device IOPS, which the lean r6id lack: the types stay.
	// With 90 % of the reads served by a cache, in US East, AWS recommends i4i.xlarge (937 GB) × 12
	// without shadow drives and r6id.xlarge (237 GB) × 15 with them: a little more compute, far
	// less of volumes, $13,237 a month against $13,472 for the i4i with theirs.
	cached := DefaultRequest()
	cached.Hypotheses.CacheHit = 0.9
	cached.Pricing.Regions = catalog.PricesRegion
	was := Compute(cached, referenceQuoter{}).Rows[0]
	cached.Workload.Shadow = true
	aws := Compute(cached, referenceQuoter{}).Rows[0]
	if was.Instance.Name != "i4i.xlarge" || was.Nodes != 12 || aws.Instance.Name != "r6id.xlarge" || aws.Nodes != 15 || aws.Fit.Status != sizing.OK {
		t.Errorf("AWS cached: %s × %d (%s), was %s × %d", aws.Instance.Name, aws.Nodes, aws.Fit.Status, was.Instance.Name, was.Nodes)
	}
	if lean, fat := aws.Cost.Total, was.Cost.Total+was.Instance.ShadowGiB()*0.08*float64(was.Nodes); !near(lean, 13237, 1) || !near(fat, 13472, 1) || lean >= fat {
		t.Errorf("AWS cached: $%.0f with r6id.xlarge, $%.0f with i4i.xlarge and its volumes", lean, fat)
	}

	// A tight row's alternative is the cheapest comfortable type, volumes included, and every
	// cluster of an XDR deployment carries its volumes.
	req.Auto = nil
	req.Workload.ReadsPerSec = 50000
	req.Network.Mode, req.Network.Regions = network.MultiRegion, 2
	req.Rows = []RowRequest{{ID: "r1", Provider: "aws", Region: "eu-west-3", Instance: "i4i.2xlarge", Nodes: 3}}
	resp = Compute(req, referenceQuoter{})
	r := resp.Rows[0]
	if r.Fit.Status != sizing.Tight || r.Alternative == nil || r.Alternative.Shadow == nil || r.Alternative.Cost.Shadow <= 0 {
		t.Fatalf("row %+v, alternative %+v", r, r.Alternative)
	}
	if want := r.Instance.ShadowGiB() * 0.08 * 3 * 2; !near(r.Cost.Shadow, want, 1e-6) || r.Cost.Clusters != 2 {
		t.Errorf("cost %+v, want %v of shadow volumes over 2 clusters", r.Cost, want)
	}
	p, _ := catalog.Get("aws")
	rates := sizing.Rates{Basis: catalog.OnDemand, Shadow: &p.Shadow}
	for _, inst := range p.Offered("eu-west-3") {
		if sizing.Evaluate(resp.Generic.Demand.Amounts, sizing.OfInstance(inst), 3, resp.Hypotheses, resp.Layout).Status == sizing.OK && rates.Hourly(inst) < rates.Hourly(r.Alternative.Instance) {
			t.Errorf("alternative %s: %s is comfortable and cheaper with its volumes", r.Alternative.Instance.Name, inst.Name)
		}
	}
}

// Shadow drives without a device to mirror are left out with a note: the memory engine without
// persistence; persisted, the memory engine keeps them.
func TestShadowDrivesNeedADeviceInThePlan(t *testing.T) {
	req := DefaultRequest()
	req.Auto = []string{"aws"}
	req.Workload.Engine, req.Workload.Shadow = sizing.Memory, true
	resp := Compute(req, referenceQuoter{})
	want := "Shadow drives are left out: an in-memory namespace that is not persisted writes to no device."
	if resp.Workload.Shadow || len(resp.Notes) != 1 || resp.Notes[0] != want || len(resp.Clamps) != 0 || resp.Rows[0].Shadow != nil || resp.Rows[0].Cost.Shadow != 0 {
		t.Errorf("shadow %v, notes %q, clamps %+v, row shadow %+v", resp.Workload.Shadow, resp.Notes, resp.Clamps, resp.Rows[0].Shadow)
	}
	req.Workload.Persist = true
	resp = Compute(req, referenceQuoter{})
	if !resp.Workload.Shadow || len(resp.Notes) != 0 || resp.Rows[0].Shadow == nil || resp.Rows[0].Cost.Shadow <= 0 {
		t.Errorf("persisted: shadow %v, notes %q, row shadow %+v", resp.Workload.Shadow, resp.Notes, resp.Rows[0].Shadow)
	}
	// The generic node count never follows the shadow drives.
	req.Workload.Engine, req.Workload.Persist = sizing.Device, false
	with := Compute(req, referenceQuoter{})
	req.Workload.Shadow = false
	if without := Compute(req, referenceQuoter{}); with.Generic.Nodes != without.Generic.Nodes || with.Generic.Demand != without.Generic.Demand {
		t.Errorf("generic %d nodes with shadow drives, %d without", with.Generic.Nodes, without.Generic.Nodes)
	}
}
