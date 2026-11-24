package sizing

import (
	"testing"

	"github.com/Hytm/aerospike-sizer/internal/catalog"
)

// The basis decides the ranking: b is cheaper on demand, a with a one-year commitment (T21).
func TestRecommendRanksOnThePricingBasis(t *testing.T) {
	shape := catalog.Instance{VCPU: 16, RAMGiB: 128, Drives: 1, DriveGB: 3750, IOPS: 200000}
	a, b := shape, shape
	a.Name, a.PriceHour, a.Reserved1YHour = "a", 1.0, 0.70
	b.Name, b.PriceHour, b.Reserved1YHour = "b", 0.9, 0.75
	d, h, l := Amounts{Storage: 4e12}, DefaultHypotheses(), Layout{RF: 2, AZs: 1, Racks: 1}
	for basis, want := range map[catalog.Basis]string{catalog.OnDemand: "b", catalog.Commitment1Y: "a"} {
		if o, ok := Recommend([]catalog.Instance{a, b}, d, h, l, Rates{Basis: basis}); !ok || o.Instance.Name != want {
			t.Errorf("%s: %+v, want %s", basis, o, want)
		}
		if inst, ok := Comfortable([]catalog.Instance{a, b}, d, h, l, 6, Rates{Basis: basis}); !ok || inst.Name != want {
			t.Errorf("%s alternative: %s, want %s", basis, inst.Name, want)
		}
	}
}

// With shadow drives, the rate of a node adds its shadow volumes, so that a type with more NVMe
// than the workload needs loses to a leaner one that costs a little more by itself (T23).
func TestShadowDrivesWeighInTheRecommendation(t *testing.T) {
	lean := catalog.Instance{Name: "lean", VCPU: 16, RAMGiB: 128, Drives: 1, DriveGB: 950, IOPS: 200000, PriceHour: 1.0}
	fat := catalog.Instance{Name: "fat", VCPU: 16, RAMGiB: 128, Drives: 1, DriveGB: 3750, IOPS: 200000, PriceHour: 0.98}
	// Both types hold the demand at the floor of three nodes: the rate alone decides.
	d, h, l := Amounts{Storage: 5e11, CPU: 10}, DefaultHypotheses(), Layout{RF: 2, AZs: 1, Racks: 1}
	insts := []catalog.Instance{lean, fat}
	plain := Rates{Basis: catalog.OnDemand}
	if o, ok := Recommend(insts, d, h, l, plain); !ok || o.Instance.Name != "fat" {
		t.Errorf("without shadow drives: %+v, want fat, cheaper by itself", o)
	}
	volume := catalog.ShadowVolume{GiBMonth: 0.08}
	shadow := Rates{Basis: catalog.OnDemand, Shadow: &volume}
	// 885 GiB for the lean type, 3,493 for the fat one, at $0.08 a GiB-month over 730 hours.
	if got, want := shadow.Hourly(lean), 1.0+885*0.08/730; got != want {
		t.Errorf("lean rate with shadow drives %v, want %v", got, want)
	}
	if got, want := shadow.Hourly(fat), 0.98+3493*0.08/730; got != want {
		t.Errorf("fat rate with shadow drives %v, want %v", got, want)
	}
	if o, ok := Recommend(insts, d, h, l, shadow); !ok || o.Instance.Name != "lean" {
		t.Errorf("with shadow drives: %+v, want lean", o)
	}
	if inst, ok := Comfortable(insts, d, h, l, 6, shadow); !ok || inst.Name != "lean" {
		t.Errorf("alternative with shadow drives: %s, want lean", inst.Name)
	}
	if plain.Hourly(fat) != fat.PriceHour {
		t.Errorf("without shadow drives the rate is the instance's: %v", plain.Hourly(fat))
	}
}

// Ties go to fewer nodes, then to the name, whatever the order the types come in:
// aerospike-wellness lists its catalog in another order.
func TestRecommendBreaksTiesOnNodesThenName(t *testing.T) {
	x := catalog.Instance{Name: "x", PriceHour: 1}
	y := catalog.Instance{Name: "y", PriceHour: 0.375}
	var c candidate
	c.consider(y, 50, Rates{}) // 0.375 × 50 × 2 = 37.5
	c.consider(x, 25, Rates{}) // 1 × 25 × 1.5 = 37.5
	if c.Instance.Name != "x" || c.score != 37.5 {
		t.Errorf("tie on the score: %+v, want x with fewer nodes", c)
	}
	i8g := catalog.Instance{Name: "i8g.24xlarge", PriceHour: 8.2368}
	i4i := catalog.Instance{Name: "i4i.24xlarge", PriceHour: 8.2368}
	for _, order := range [][]catalog.Instance{{i8g, i4i}, {i4i, i8g}} {
		var d candidate
		for _, inst := range order {
			d.consider(inst, 3, Rates{})
		}
		if d.Instance.Name != "i4i.24xlarge" {
			t.Errorf("tie on the score and the nodes: %s, want the first name", d.Instance.Name)
		}
	}
	if score(1, nodePenaltyPer) != 2*nodePenaltyPer || nodePenaltyPer != 50 || TightLoad != 0.85 {
		t.Error("the score doubles at 50 nodes and comfortable means every load under 85 %, as in aerospike-wellness")
	}
}

// The alternative takes the cheapest comfortable type, on a tie the name, whatever the order.
func TestComfortableBreaksTiesOnTheName(t *testing.T) {
	shape := catalog.Instance{VCPU: 16, RAMGiB: 128, Drives: 1, DriveGB: 3750, IOPS: 200000, PriceHour: 1}
	a, b := shape, shape
	a.Name, b.Name = "a", "b"
	d, h, l := Amounts{Storage: 4e12}, DefaultHypotheses(), Layout{RF: 2, AZs: 1, Racks: 1}
	for _, insts := range [][]catalog.Instance{{a, b}, {b, a}} {
		if inst, ok := Comfortable(insts, d, h, l, 6, Rates{}); !ok || inst.Name != "a" {
			t.Errorf("%s then %s: %s, want a", insts[0].Name, insts[1].Name, inst.Name)
		}
	}
}
