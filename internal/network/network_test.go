package network

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/Hytm/aerospike-sizer/internal/sizing"
)

// 1 000 writes/s and 2 000 reads/s of 1 000-byte records keep the arithmetic readable.
func workload(rf int) sizing.Workload {
	return sizing.Workload{ObjectSize: 1000, Objects: 1e6, ReadsPerSec: 2000, WritesPerSec: 1000, RF: rf, Engine: sizing.Device}
}

func settings(edit func(*Settings)) Settings {
	s := DefaultSettings()
	edit(&s)
	return s.Normalize()
}

func near(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9*math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
}

// estimate is the traffic of records stored plain, whole on every hop.
func estimate(s Settings, w sizing.Workload) Traffic { return Estimate(s, w, 1) }

func TestCrossAZTraffic(t *testing.T) {
	cases := []struct {
		name        string
		rf          int
		edit        func(*Settings)
		write, read float64
	}{
		{"single AZ", 2, func(s *Settings) { s.AZs = 1 }, 0, 0},
		// Hash placement: the master hop and each replica cross with probability 2/3.
		{"no rack-awareness", 2, func(s *Settings) { s.RackAware = false }, 1e6 * (2.0/3 + 2.0/3), 2e6 * 2.0 / 3},
		// RF2 over 3 racks: Active Rack does not engage (3 AZs > RF2), Local read hits 2/3 of the time.
		{"rack-aware RF2 3 AZ", 2, func(*Settings) {}, 1e6 * (2.0/3 + 1), 2e6 * (1 - 2.0/3)},
		// Clients in one AZ without Active Rack: the master is still hash-placed.
		{"rack-aware, single clients", 2, func(s *Settings) { s.ClientPlacement = Single }, 1e6 * (2.0/3 + 1), 2e6 * (1 - 2.0/3)},
		// RF3 over 2 racks: one replica crosses, the extra copy lands on a random node, in the other AZ half the time.
		{"rack-aware RF3 2 AZ", 3, func(s *Settings) { s.AZs = 2 }, 1e6 * (0.5 + 1 + 0.5), 0},
		{"rack-aware RF4 2 AZ", 4, func(s *Settings) { s.AZs = 2 }, 1e6 * (0.5 + 1 + 2*0.5), 0},
		{"active rack co-located", 3, func(s *Settings) { s.ActiveRack = true; s.ClientPlacement = Single }, 1e6 * 2, 2e6 * 0.03},
		{"active rack, distributed clients", 3, func(s *Settings) { s.ActiveRack = true; s.LocalRead = false }, 1e6 * (2.0/3 + 2), 2e6 * 2.0 / 3},
	}
	for _, c := range cases {
		tr := estimate(settings(c.edit), workload(c.rf))
		if !near(tr.BytesPerSec["write"], c.write) || !near(tr.BytesPerSec["read"], c.read) {
			t.Errorf("%s: write %v read %v, want %v %v", c.name, tr.BytesPerSec["write"], tr.BytesPerSec["read"], c.write, c.read)
		}
		if tr.Clusters != 1 || tr.Note == "" {
			t.Errorf("%s: clusters %d, note %q", c.name, tr.Clusters, tr.Note)
		}
	}
	if tr := estimate(settings(func(s *Settings) { s.AZs = 2 }), workload(4)); !strings.Contains(tr.Note, "Copies beyond one per rack (2) go to random nodes, in another AZ 50% of the time") {
		t.Errorf("note = %q", tr.Note)
	}
}

// A replica write carries the record as stored: compressed at rest, in that form, which
// replica-write compression (Aerospike 8.2) leaves as it is; stored plain, compressed on the wire
// when that compression is on. The client→master hop and the reads carry the record whole, and
// the XDR volume follows its own compression.
func TestReplicaWritesCarryTheRecordAsStoredOrWireCompressed(t *testing.T) {
	wire := func(gain float64) func(*Settings) {
		return func(s *Settings) { s.ReplicationCompression = true; s.ReplicationCompressionGain = gain }
	}
	cases := []struct {
		name   string
		rf     int
		edit   func(*Settings)
		stored float64
		write  float64
		note   string
	}{
		// Rack-aware RF2 over 3 AZs: the master hop crosses 2/3 of the time, whole; the replica to the other rack is compressed.
		{"wire 40%", 2, wire(0.4), 1, 1e6 * (2.0/3 + 0.6), "saves 40% of the bytes of each replica write; the client→master hop is not compressed"},
		{"no rack-awareness, wire 40%", 2, func(s *Settings) { s.RackAware = false; wire(0.4)(s) }, 1, 1e6 * (2.0/3 + 2.0/3*0.6), "saves 40%"},
		// RF4 over 2 AZs: one replica crosses, two extra copies cross half the time, all compressed.
		{"RF4 2 AZ, wire 50%", 4, func(s *Settings) { s.AZs = 2; wire(0.5)(s) }, 1, 1e6 * (0.5 + (1+2*0.5)*0.5), "saves 50%"},
		{"stored at 50%", 2, func(*Settings) {}, 0.5, 1e6 * (2.0/3 + 0.5), "carries the record as stored, 50% of its size: compressed at rest, it crosses the fabric in that form."},
		{"stored at 50%, wire 40% left as it is", 2, wire(0.4), 0.5, 1e6 * (2.0/3 + 0.5), "which replica-write compression leaves as it is"},
		{"stored at 50% without rack-awareness", 2, func(s *Settings) { s.RackAware = false }, 0.5, 1e6 * (2.0/3 + 2.0/3*0.5), "as stored, 50%"},
		{"RF1: no replica write", 1, wire(0.4), 0.5, 1e6 * 2.0 / 3, ""},
	}
	for _, c := range cases {
		tr := Estimate(settings(c.edit), workload(c.rf), c.stored)
		if !near(tr.BytesPerSec["write"], c.write) {
			t.Errorf("%s: write %v, want %v", c.name, tr.BytesPerSec["write"], c.write)
		}
		if c.note == "" && strings.Contains(tr.Note, "replica write carries") || c.note == "" && strings.Contains(tr.Note, "Replica-write compression") || !strings.Contains(tr.Note, c.note) {
			t.Errorf("%s: note = %q, want %q", c.name, tr.Note, c.note)
		}
	}
	// Reads are not compressed: Local read leaves 1/3 of them crossing, whatever the record's form.
	if tr := Estimate(settings(wire(0.5)), workload(2), 0.5); !near(tr.BytesPerSec["read"], 2e6*(1-2.0/3)) {
		t.Errorf("read = %v", tr.BytesPerSec["read"])
	}
	// A stored share out of range is taken at its bound: no negative traffic, no inflated one.
	if tr := Estimate(settings(func(*Settings) {}), workload(2), -1); tr.BytesPerSec["write"] != 1e6*2.0/3 {
		t.Errorf("stored share below 0: write = %v", tr.BytesPerSec["write"])
	}
	if tr := Estimate(settings(func(*Settings) {}), workload(2), 3); !near(tr.BytesPerSec["write"], 1e6*(2.0/3+1)) {
		t.Errorf("stored share above 1: write = %v", tr.BytesPerSec["write"])
	}
	// XDR ships the records with its own compression, whatever their stored form.
	tr := Estimate(settings(func(s *Settings) { s.Mode = MultiRegion; s.Regions = 3; wire(0.4)(s) }), workload(2), 0.5)
	if !near(tr.BytesPerSec["xdr"], 1e6*2*0.5) || strings.Contains(tr.Note, "replica write") {
		t.Errorf("xdr: %v, %q", tr.BytesPerSec, tr.Note)
	}
}

func TestActiveRackNeedsAFullCopyPerRack(t *testing.T) {
	tr := estimate(settings(func(s *Settings) { s.ActiveRack = true; s.ClientPlacement = Single }), workload(2))
	if len(tr.Warnings) != 1 || !strings.Contains(tr.Warnings[0], "computed without it") {
		t.Errorf("warnings = %q", tr.Warnings)
	}
	// Not engaged: the client→master hop still crosses AZs.
	if want := 1e6 * (2.0/3 + 1); !near(tr.BytesPerSec["write"], want) {
		t.Errorf("write = %v, want %v", tr.BytesPerSec["write"], want)
	}
}

func TestWarnings(t *testing.T) {
	cases := []struct {
		name string
		rf   int
		edit func(*Settings)
		want []string
	}{
		{"single AZ", 2, func(s *Settings) { s.AZs = 1 }, []string{"Single-AZ topology"}},
		{"no rack-awareness", 2, func(s *Settings) { s.RackAware = false }, []string{"every copy of about one record in 3 in the same AZ"}},
		{"no rack-awareness RF3", 3, func(s *Settings) { s.RackAware = false }, []string{"one record in 9"}},
		{"no rack-awareness RF1", 1, func(s *Settings) { s.RackAware = false }, nil},
		{"RF3 over 2 racks", 3, func(s *Settings) { s.AZs = 2 }, []string{"RF3 over 2 AZs: an AZ holds two copies"}},
		{"RF3 over 2 racks with Active Rack", 3, func(s *Settings) { s.AZs = 2; s.ActiveRack = true }, []string{"RF3 over 2 AZs"}},
		{"RF3 over 2 AZs without racks", 3, func(s *Settings) { s.AZs = 2; s.RackAware = false }, []string{"one record in 4", "RF3 over 2 AZs"}},
		{"default", 2, func(*Settings) {}, nil},
	}
	for _, c := range cases {
		got := estimate(settings(c.edit), workload(c.rf)).Warnings
		if len(got) != len(c.want) {
			t.Errorf("%s: warnings = %q, want %d", c.name, got, len(c.want))
			continue
		}
		for i, w := range c.want {
			if !strings.Contains(got[i], w) {
				t.Errorf("%s: warning %d = %q, want %q", c.name, i, got[i], w)
			}
		}
	}
}

func TestMonthlyCost(t *testing.T) {
	tr := estimate(settings(func(s *Settings) { s.AZs = 2; s.LocalRead = false; s.ActiveRack = false }), workload(2))
	// write: 1e6 × (0.5 + 1), read: 2e6 × 0.5 → 2.5 MB/s over 730 h.
	gb := 2.5e6 * 730 * 3600 / 1e9
	if !near(tr.MonthlyGB, gb) || !near(tr.Costs["aws"], gb*0.02) || !near(tr.Costs["gcp"], gb*0.01) || tr.Costs["azure"] != 0 {
		t.Errorf("monthly %v GB, costs %v", tr.MonthlyGB, tr.Costs)
	}
}

func TestXDR(t *testing.T) {
	tr := estimate(settings(func(s *Settings) { s.Mode = MultiRegion; s.Regions = 3 }), workload(2))
	if !near(tr.BytesPerSec["xdr"], 1e6*2*0.5) || tr.Clusters != 3 || len(tr.Warnings) != 0 {
		t.Errorf("mesh: %v, clusters %d, warnings %q", tr.BytesPerSec, tr.Clusters, tr.Warnings)
	}
	// Inter-region traffic is priced with the region rates.
	if gb := 1e6 * 730 * 3600 / 1e9; !near(tr.Costs["gcp"], gb*0.02) || !near(tr.Costs["azure"], gb*0.02) {
		t.Errorf("costs = %v", tr.Costs)
	}
	// The hub ships every write to each spoke: as many bytes as the mesh.
	tr = estimate(settings(func(s *Settings) { s.Mode = MultiRegion; s.Regions = 3; s.XDRTopology = Hub; s.XDRCompression = false }), workload(2))
	if !near(tr.BytesPerSec["xdr"], 2e6) || !strings.Contains(tr.Note, "hub and spoke") {
		t.Errorf("hub: %v, %q", tr.BytesPerSec, tr.Note)
	}
	tr = estimate(settings(func(s *Settings) { s.Mode = MultiRegion; s.Regions = 2; s.XDRTopology = Hub }), workload(2))
	if !near(tr.BytesPerSec["xdr"], 1e6*0.5) || !strings.Contains(tr.Note, "each sized for the reads/s and writes/s entered") {
		t.Errorf("hub with compression: %v, %q", tr.BytesPerSec, tr.Note)
	}
}

func TestNormalizeDropsWhatPrerequisitesRuleOut(t *testing.T) {
	s := settings(func(s *Settings) {
		s.AZs = 1
		s.Rates = map[string]float64{"aws": -1, "bogus": 3}
		s.RegionRates = map[string]float64{"gcp": 0.05}
	})
	if s.RackAware || s.ActiveRack || s.LocalRead {
		t.Errorf("single AZ keeps rack options: %+v", s)
	}
	if s.Rates["aws"] != 0 || s.Rates["gcp"] != 0.01 || s.Rates["azure"] != 0 || len(s.Rates) != 3 {
		t.Errorf("rates = %v", s.Rates)
	}
	if s.RegionRates["gcp"] != 0.05 || s.RegionRates["aws"] != 0.02 || len(s.RegionRates) != 3 {
		t.Errorf("region rates = %v", s.RegionRates)
	}
	if s := settings(func(s *Settings) { s.AZs = 40; s.Regions = 1 }); s.AZs != MaxAZs || s.Regions != 2 {
		t.Errorf("clamped up: %+v", s)
	}
	if s := settings(func(s *Settings) { s.AZs = 0; s.Regions = 9 }); s.AZs != 1 || s.RackAware || s.Regions != MaxRegions {
		t.Errorf("clamped down: %+v", s)
	}
	if l := settings(func(*Settings) {}).Layout(2); l.Racks != 3 || l.AZs != 3 {
		t.Errorf("layout = %+v", l)
	}
	if l := settings(func(s *Settings) { s.Mode = MultiRegion }).Layout(2); l.Racks != 1 || l.AZs != 1 {
		t.Errorf("XDR layout = %+v", l)
	}
}

// The numbers moved into their bounds are told, rates by provider in their order; a mode, a
// placement or an option the settings rule out is not.
func TestBoundedTellsEveryClamp(t *testing.T) {
	s := DefaultSettings()
	s.Mode, s.ClientPlacement, s.AZs, s.ResidualRead = "bogus", "bogus", 20, 2
	s.CompressionGain, s.ReplicationCompressionGain = 0.95, -0.1
	s.Rates = map[string]float64{"gcp": -2, "aws": -1, "bogus": -3}
	s.RegionRates = map[string]float64{"azure": 0.05}
	_, clamps := s.Bounded()
	want := []sizing.Clamp{
		{Field: "network.azs", Given: 20, Used: MaxAZs}, {Field: "network.residual_read", Given: 2, Used: 1},
		{Field: "network.compression_gain", Given: 0.95, Used: MaxCompressionGain}, {Field: "network.replication_compression_gain", Given: -0.1, Used: 0},
		{Field: "network.rates.aws", Given: -1, Used: 0}, {Field: "network.rates.gcp", Given: -2, Used: 0},
	}
	if !slices.Equal(clamps, want) {
		t.Errorf("clamps = %+v", clamps)
	}
	if _, clamps := DefaultSettings().Bounded(); len(clamps) != 0 {
		t.Errorf("default settings clamps = %+v", clamps)
	}
	// Replica-write compression is opt-in, like Aerospike's; on, it saves half by default.
	if d := DefaultSettings(); d.ReplicationCompression || d.ReplicationCompressionGain != 0.5 || !d.XDRCompression || d.CompressionGain != 0.5 {
		t.Errorf("default compressions: %+v", d)
	}
}
