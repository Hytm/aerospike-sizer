// Package network estimates the replication traffic that crosses billing boundaries: between the
// availability zones of one region, or between regions through XDR.
package network

import (
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hytm/aerospike-sizer/internal/catalog"
	"github.com/Hytm/aerospike-sizer/internal/sizing"
)

// Mode is the deployment the traffic is estimated for.
type Mode string

// Modes.
const (
	MultiAZ     Mode = "az"     // one region, nodes spread over availability zones
	MultiRegion Mode = "region" // one cluster per region, linked by XDR
)

// Client placements.
const (
	Distributed = "distributed" // clients in every AZ
	Single      = "single"      // clients in one AZ
)

// XDR topologies.
const (
	Mesh = "mesh" // active-active: every region ships its writes to every other region
	Hub  = "hub"  // hub and spoke: the hub ships every write to each spoke
)

// Settings describe the deployment and the rates of the moved traffic.
type Settings struct {
	Mode            Mode    `json:"mode"`
	AZs             int     `json:"azs"`
	RackAware       bool    `json:"rack_aware"`  // one rack ID per AZ
	ActiveRack      bool    `json:"active_rack"` // EE 7.2+: every master on one rack
	LocalRead       bool    `json:"local_read"`  // clients prefer the replica of their own rack
	ClientPlacement string  `json:"client_placement"`
	ResidualRead    float64 `json:"residual_read"` // share of reads still crossing AZs next to the active rack
	Regions         int     `json:"regions"`
	XDRTopology     string  `json:"xdr_topology"`
	XDRCompression  bool    `json:"xdr_compression"`
	CompressionGain float64 `json:"compression_gain"` // share of the XDR volume compression saves
	// ReplicationCompression is Aerospike 8.2's replication-compression-mode (zstd or delta-zstd):
	// the replica writes between nodes are compressed on the fabric, and so those that cross AZs;
	// ReplicationCompressionGain is the share of their bytes it saves (T28). A record compressed
	// at rest crosses the fabric as stored, which it leaves as it is.
	ReplicationCompression     bool    `json:"replication_compression"`
	ReplicationCompressionGain float64 `json:"replication_compression_gain"`
	// Rates are the $ per GB moved between the AZs of a region, per provider (both directions
	// when both are billed); RegionRates the $ per GB shipped between regions by XDR (egress).
	Rates       map[string]float64 `json:"rates"`
	RegionRates map[string]float64 `json:"region_rates"`
}

// RatesAsOf is the date the default rates were read on the providers' pricing pages.
const RatesAsOf = "2026-11-11"

// DefaultRates are the list prices of traffic between the availability zones of a region: AWS
// bills $0.01 per GB in each direction, Google Cloud $0.01 per GiB on egress only (entered per
// GB), Azure nothing since May 2024.
func DefaultRates() map[string]float64 {
	return map[string]float64{"aws": 0.02, "gcp": 0.01, "azure": 0}
}

// DefaultRegionRates are the list prices of traffic between two regions of the same continent,
// billed on egress by every provider: $0.02 per GB (AWS, Azure) or per GiB (Google Cloud); other
// region pairs cost more.
func DefaultRegionRates() map[string]float64 {
	return map[string]float64{"aws": 0.02, "gcp": 0.02, "azure": 0.02}
}

// DefaultSettings are three rack-aware AZs with Local read. Active Rack is off: it needs RF ≥ AZs.
// XDR compression is on, as every XDR link should be; replica-write compression is off, like its
// Aerospike default (8.2, opt-in), each saving half of the bytes when on.
func DefaultSettings() Settings {
	return Settings{
		Mode: MultiAZ, AZs: 3, RackAware: true, LocalRead: true, ClientPlacement: Distributed,
		ResidualRead: 0.03, Regions: 2, XDRTopology: Mesh, XDRCompression: true, CompressionGain: 0.5,
		ReplicationCompression: false, ReplicationCompressionGain: 0.5,
		Rates: DefaultRates(), RegionRates: DefaultRegionRates(),
	}
}

// Bounds of the topology, and of what a compression may save: a tenth of the bytes always crosses.
const (
	MaxAZs             = 12
	MaxRegions         = 8
	MaxCompressionGain = 0.9
)

// Normalize clamps the settings and drops the options their prerequisites rule out.
func (s Settings) Normalize() Settings {
	n, _ := s.Bounded()
	return n
}

// Bounded is Normalize, with the numbers it moved into their bounds (sizing.Clamp); options their
// prerequisites rule out, and modes it does not know, are no clamp.
func (s Settings) Bounded() (Settings, []sizing.Clamp) {
	var b sizing.Bounds
	if s.Mode != MultiRegion {
		s.Mode = MultiAZ
	}
	b.Int("network.azs", &s.AZs, 1, MaxAZs)
	b.Int("network.regions", &s.Regions, 2, MaxRegions)
	if s.ClientPlacement != Single {
		s.ClientPlacement = Distributed
	}
	if s.XDRTopology != Hub {
		s.XDRTopology = Mesh
	}
	b.Float("network.residual_read", &s.ResidualRead, 0, 1)
	b.Float("network.compression_gain", &s.CompressionGain, 0, MaxCompressionGain)
	b.Float("network.replication_compression_gain", &s.ReplicationCompressionGain, 0, MaxCompressionGain)
	if s.AZs == 1 {
		s.RackAware = false
	}
	if !s.RackAware {
		s.ActiveRack, s.LocalRead = false, false
	}
	s.Rates = normalizeRates(&b, "network.rates", s.Rates, DefaultRates())
	s.RegionRates = normalizeRates(&b, "network.region_rates", s.RegionRates, DefaultRegionRates())
	return s, b.Clamps
}

// normalizeRates keeps the given rates of the known providers, never negative, and the defaults
// for the others; field.<provider> names a rate it bounds. The providers go in their order, so that
// the clamps do too.
func normalizeRates(b *sizing.Bounds, field string, given, defaults map[string]float64) map[string]float64 {
	for _, k := range slices.Sorted(maps.Keys(given)) {
		if _, ok := defaults[k]; ok {
			v := given[k]
			b.Float(field+"."+k, &v, 0, math.MaxFloat64)
			defaults[k] = v
		}
	}
	return defaults
}

// Layout returns how the nodes of one cluster spread over racks.
func (s Settings) Layout(rf int) sizing.Layout {
	if s.Mode == MultiRegion {
		return sizing.Layout{RF: rf, AZs: 1, Racks: 1}
	}
	racks := 1
	if s.RackAware {
		racks = s.AZs
	}
	return sizing.Layout{RF: rf, AZs: s.AZs, Racks: racks}
}

// Traffic is the estimated billed traffic and its monthly cost.
type Traffic struct {
	BytesPerSec map[string]float64 `json:"bytes_per_sec"` // "write" and "read", or "xdr"
	MonthlyGB   float64            `json:"monthly_gb"`
	Costs       map[string]float64 `json:"costs"`    // $ per month, per provider
	Clusters    int                `json:"clusters"` // clusters to pay for: one per region with XDR
	// Note says what the estimate counts, Warnings point at topologies that lose data on an outage
	// and options that do not engage; NoteMessages and WarningMessages are the same sentences as
	// codes and values (T32), the note being its messages joined with a space.
	Note            string           `json:"note"`
	Warnings        []string         `json:"warnings"`
	NoteMessages    []sizing.Message `json:"note_messages"`
	WarningMessages []sizing.Message `json:"warning_messages"`
}

// say appends a sentence to the note.
func (t *Traffic) say(code string, args sizing.Args) {
	t.NoteMessages = append(t.NoteMessages, sizing.Note(code, args))
	t.Note = strings.Join(sizing.Texts(t.NoteMessages), " ")
}

// secondsPerMonth matches the hours a month compute is priced over.
const secondsPerMonth = catalog.HoursPerMonth * 3600

// Estimate computes the traffic of a workload over normalized settings. The workload is taken as
// given: the plan passes it grown to the planning horizon (sizing.Workload.Grown), so the traffic
// follows the growth hypothesis like the CPU and the IOPS do. stored is the share of its bytes a
// record keeps as stored (the compression hypothesis, 1 without storage compression): a replica
// write carries the record in that form (T28).
func Estimate(s Settings, w sizing.Workload, stored float64) Traffic {
	var t Traffic
	rates := s.Rates
	if s.Mode == MultiRegion {
		t = xdr(s, w)
		rates = s.RegionRates
	} else {
		t = crossAZ(s, w, min(max(stored, 0), 1))
	}
	total := 0.0
	for _, v := range t.BytesPerSec {
		total += v
	}
	t.MonthlyGB = total * secondsPerMonth / 1e9
	t.Costs = map[string]float64{}
	for _, p := range catalog.Providers {
		t.Costs[p.Key] = t.MonthlyGB * rates[p.Key]
	}
	return t
}

// replicaShare returns the share of its bytes a record keeps on the fabric in a replica write. A
// record compressed at rest crosses in its stored form, which replication compression leaves as
// it is; a record stored plain is compressed on the wire when replication compression is on
// (Aerospike 8.2, replication-compression-mode zstd or delta-zstd). The client→master hop of a
// write and the reads carry the record whole.
func (s Settings) replicaShare(stored float64) float64 {
	if stored < 1 {
		return stored
	}
	if s.ReplicationCompression {
		return 1 - s.ReplicationCompressionGain
	}
	return 1
}

// replicaNote says what a replica write carries when it is not the whole record.
func (s Settings) replicaNote(t *Traffic, stored float64, rf int) {
	switch {
	case rf < 2:
	case stored < 1 && s.ReplicationCompression:
		t.say("net.replica_stored_kept", sizing.Args{"stored": stored})
	case stored < 1:
		t.say("net.replica_stored", sizing.Args{"stored": stored})
	case s.ReplicationCompression:
		t.say("net.replica_compression", sizing.Args{"gain": s.ReplicationCompressionGain})
	}
}

func crossAZ(s Settings, w sizing.Workload, stored float64) Traffic {
	t := Traffic{Clusters: 1, WarningMessages: warnings(s, w.RF)}
	t.Warnings = sizing.Texts(t.WarningMessages)
	if len(t.Warnings) == 0 {
		t.Warnings = nil
	}
	if s.AZs == 1 {
		t.BytesPerSec = map[string]float64{"write": 0, "read": 0}
		t.say("net.single_az", nil)
		return t
	}
	writes, reads := w.WritesPerSec*w.ObjectSize, w.ReadsPerSec*w.ObjectSize
	replica := writes * s.replicaShare(stored)  // the bytes of the replica writes: the records as stored, or wire-compressed
	remote := float64(s.AZs-1) / float64(s.AZs) // chance that a hash-placed node sits in another AZ
	var write, read float64
	if !s.RackAware {
		write = writes*remote + replica*float64(w.RF-1)*remote
		read = reads * remote
		t.say("net.no_rack", sizing.Args{"share": remote})
		t.BytesPerSec = map[string]float64{"write": write, "read": read}
		s.replicaNote(&t, stored, w.RF)
		return t
	}

	crossReplicas := min(w.RF, s.AZs) - 1 // rack-aware: one copy per rack
	extra := max(w.RF-s.AZs, 0)           // copies beyond one per rack: placed on random nodes
	activeRack := s.ActiveRack && s.AZs <= w.RF
	coLocated := activeRack && s.ClientPlacement == Single // the clients' AZ is the active rack
	toMaster := remote
	if coLocated {
		toMaster = 0
	}
	write = writes*toMaster + replica*(float64(crossReplicas)+float64(extra)*remote)
	t.say("net.rack_aware", sizing.Args{"cross_racks": crossReplicas})
	if extra > 0 {
		t.say("net.extra_copies", sizing.Args{"extra": extra, "share": remote})
	}
	switch {
	case coLocated:
		t.say("net.master_local", nil)
	case activeRack:
		t.say("net.master_active_rack", sizing.Args{"share": remote})
	default:
		t.say("net.master_hashed", sizing.Args{"share": remote})
	}
	switch {
	case coLocated:
		read = reads * s.ResidualRead
		t.say("net.reads_residual", sizing.Args{"share": s.ResidualRead})
	case s.LocalRead:
		hit := min(1, float64(w.RF)/float64(s.AZs))
		read = reads * (1 - hit)
		t.say("net.reads_local", sizing.Args{"hit": hit, "share": 1 - hit})
	default:
		read = reads * remote
		t.say("net.reads_master", sizing.Args{"share": remote})
	}
	t.BytesPerSec = map[string]float64{"write": write, "read": read}
	s.replicaNote(&t, stored, w.RF)
	return t
}

func warnings(s Settings, rf int) []sizing.Message {
	var out []sizing.Message
	switch {
	case s.AZs == 1:
		out = append(out, sizing.Note("warn.single_az", nil))
	case !s.RackAware && rf > 1:
		// Hash placement puts every copy of a record in the master's AZ with probability (1/AZs)^(RF−1).
		out = append(out, sizing.Note("warn.no_rack", sizing.Args{"azs": s.AZs, "one_in": math.Pow(float64(s.AZs), float64(rf-1))}))
	case s.ActiveRack && s.AZs > rf:
		out = append(out, sizing.Note("warn.active_rack_off", sizing.Args{"azs": s.AZs, "rf": rf}))
	}
	if s.AZs > 1 && rf > s.AZs {
		out = append(out, sizing.Note("warn.rf_over_azs", sizing.Args{"rf": rf, "azs": s.AZs}))
	}
	return out
}

func xdr(s Settings, w sizing.Workload) Traffic {
	t := Traffic{Clusters: s.Regions}
	if s.XDRTopology == Hub {
		t.say("net.xdr_hub", nil)
	} else {
		t.say("net.xdr_mesh", nil)
	}
	bytes := w.WritesPerSec * w.ObjectSize * float64(s.Regions-1)
	if s.XDRCompression {
		bytes *= 1 - s.CompressionGain
		t.say("net.xdr_compression", sizing.Args{"gain": s.CompressionGain})
	}
	t.say("net.xdr_clusters", sizing.Args{"regions": s.Regions})
	t.BytesPerSec = map[string]float64{"xdr": bytes}
	return t
}
