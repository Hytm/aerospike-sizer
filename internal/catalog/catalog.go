// Package catalog holds the cloud providers, regions and NVMe instance types the sizer compares.
package catalog

import (
	_ "embed"
	"encoding/json"
	"math"
	"slices"
)

// GiB is a gibibyte: memory is counted in binary units, as providers publish it.
const GiB = 1 << 30

// HoursPerMonth turns hourly prices into monthly ones, as the providers' calculators do; the
// network traffic is counted over the same month.
const HoursPerMonth = 730

// Instance is a machine type with local NVMe suitable for Aerospike.
type Instance struct {
	Name    string  `json:"name"`
	Family  string  `json:"family"` // i4i, i8g, c4a, z3, Lsv3… as aerospike-wellness names them
	Arch    string  `json:"arch"`   // x86_64 or arm64
	VCPU    int     `json:"vcpu"`
	RAMGiB  float64 `json:"ram_gib"`
	Drives  int     `json:"drives"`
	DriveGB float64 `json:"drive_gb"` // decimal GB (a drive published in GiB is converted)
	// IOPS is the planning figure per node, in 4 KiB blocks: half the 100 % random-write IOPS the
	// provider publishes for the local drives of every AWS and Google type (decision T13, extended
	// to AWS by T16), 60,000 per disk for Azure, which publishes no write figure (T16).
	IOPS      float64 `json:"iops"`
	PriceHour float64 `json:"price_hour"` // reference on-demand Linux price in PricesRegion
	// Reserved1YHour is the reference effective hourly rate with a one-year commitment in
	// PricesRegion (PricesTerms), aerospike-wellness's figure; ReservedVia is "savings-plan" when
	// AWS sells no reserved instance for the type (decision T21).
	Reserved1YHour float64  `json:"reserved_1y_hour"`
	ReservedVia    string   `json:"reserved_via,omitempty"`
	Regions        []string `json:"regions"` // the provider's regions that offer the type (T19)
}

// Basis is what a configuration is priced and recommended on (decision T21).
type Basis string

// Pricing bases.
const (
	OnDemand     Basis = "on_demand"     // on-demand Linux price: live in the region where looked up, else the reference
	Commitment1Y Basis = "commitment_1y" // one-year commitment (PricesTerms): the reference in PricesRegion only
)

// Rate returns the reference hourly price of the type on a pricing basis: the one-year commitment
// rate, or the on-demand one (also when the type has no commitment rate).
func (i Instance) Rate(b Basis) float64 {
	if b == Commitment1Y && i.Reserved1YHour > 0 {
		return i.Reserved1YHour
	}
	return i.PriceHour
}

// OfferedIn tells whether the type is offered in a region of its provider.
func (i Instance) OfferedIn(region string) bool { return slices.Contains(i.Regions, region) }

// RAMBytes returns the memory in bytes.
func (i Instance) RAMBytes() float64 { return i.RAMGiB * GiB }

// StorageBytes returns the raw local NVMe capacity in bytes.
func (i Instance) StorageBytes() float64 { return float64(i.Drives) * i.DriveGB * 1e9 }

// driveGiBTolerance is the share of a GiB a drive may fall short of a whole number of GiB and
// still be read as that number: a drive published in GiB and stored in decimal GB to the hundredth
// (3,000 GiB are 3,221.23 GB, which read back 3,000.0005 GiB) takes a shadow volume of its
// published size, not one GiB more.
const driveGiBTolerance = 0.01

// ShadowGiB returns the GiB of the shadow volumes of a node (decision T23): one volume per local
// drive, provisioned in whole GiB, at least as large as the drive, as Aerospike requires of a
// shadow device. aerospike-wellness counts the same (its Instance.ShadowGiB).
func (i Instance) ShadowGiB() float64 {
	return float64(i.Drives) * math.Ceil(i.DriveGB*1e9/GiB-driveGiBTolerance)
}

// Region is a provider region.
type Region struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// ShadowVolume is the persistent network volume a provider offers as the shadow device of a local
// drive (decision T23): a balanced SSD volume with a baseline performance included in its capacity
// price, enough for the writes a drive of the catalog mirrors to it.
type ShadowVolume struct {
	Type  string `json:"type"`  // gp3, hyperdisk-balanced, premium-ssd-v2
	Label string `json:"label"` // as the provider names it
	// GiBMonth is the reference price of one GiB for a month in PricesRegion (ShadowPricesAsOf),
	// the only charge counted: the baseline IOPS and MBps (per volume) come with it, and the
	// performance one may provision beyond them is not priced.
	GiBMonth float64 `json:"gib_month"`
	IOPS     float64 `json:"iops"`
	MBps     float64 `json:"mbps"` // MB/s (MiB/s for Google)
}

// Hourly returns the price of a volume of gib for an hour: the monthly price over the hours of
// a month, computed in this order in aerospike-wellness too, so that both tools meet the same
// ties.
func (v ShadowVolume) Hourly(gib float64) float64 { return gib * v.GiBMonth / HoursPerMonth }

// Provider is a cloud provider with its regions and instance types (cheapest first).
type Provider struct {
	Key           string       `json:"key"`
	Label         string       `json:"label"`
	Color         string       `json:"color"`
	DefaultRegion string       `json:"default_region"`
	Shadow        ShadowVolume `json:"shadow"` // the shadow device volume of its drives (T23)
	Regions       []Region     `json:"regions"`
	Instances     []Instance   `json:"instances"`
}

// Region returns a region of the provider.
func (p *Provider) Region(id string) (Region, bool) {
	for _, r := range p.Regions {
		if r.ID == id {
			return r, true
		}
	}
	return Region{}, false
}

// Offered returns the provider's instance types offered in a region, cheapest first.
func (p *Provider) Offered(region string) []Instance {
	var out []Instance
	for _, i := range p.Instances {
		if i.OfferedIn(region) {
			out = append(out, i)
		}
	}
	return out
}

// Instance returns an instance type of the provider.
func (p *Provider) Instance(name string) (Instance, bool) {
	for _, i := range p.Instances {
		if i.Name == name {
			return i, true
		}
	}
	return Instance{}, false
}

//go:embed catalog.json
var catalogJSON []byte

// Providers is the embedded catalog, in display order.
var Providers = mustProviders()

// PricesAsOf is the date the reference prices were read, on demand and with a one-year commitment:
// every one of them was checked against the providers' published prices then (decisions T6, T13,
// T19 and T21).
const PricesAsOf = "2026-11-19"

// ShadowPricesAsOf is the date the reference prices of the shadow volumes were read, in
// PricesRegion: AWS EBS pricing page (gp3), Google Cloud disk pricing page (Hyperdisk Balanced,
// South Carolina), Azure Retail Prices API (Premium SSD v2, provisioned capacity) (decision T23).
const ShadowPricesAsOf = "2026-11-24"

// PricesRegion is the region whose public prices the reference holds, per provider (US East).
var PricesRegion = map[string]string{"aws": "us-east-1", "azure": "eastus", "gcp": "us-east1"}

// PricesTerms describes the one-year commitment priced, per provider: aerospike-wellness's terms (its
// T23). AWS: Standard Reserved Instance without upfront, else (i7ie, i8g) EC2 Instance Savings Plan
// without upfront (ReservedVia).
var PricesTerms = map[string]string{
	"aws":   "Standard Reserved Instance, 1 year, No Upfront",
	"azure": "Reserved VM Instance, 1 year",
	"gcp":   "Resource-based committed use discount, 1 year",
}

// Get returns a provider by key.
func Get(key string) (*Provider, bool) {
	for i := range Providers {
		if Providers[i].Key == key {
			return &Providers[i], true
		}
	}
	return nil, false
}

func mustProviders() []Provider {
	var out []Provider
	if err := json.Unmarshal(catalogJSON, &out); err != nil {
		panic(err)
	}
	return out
}
