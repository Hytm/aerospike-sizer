// Package plan answers the interface: from one request holding the whole form, the generic sizing,
// the network traffic and the configurations compared with their fit and cost.
package plan

import (
	"slices"
	"strings"

	"github.com/Hytm/aerospike-sizer/internal/catalog"
	"github.com/Hytm/aerospike-sizer/internal/network"
	"github.com/Hytm/aerospike-sizer/internal/pricing"
	"github.com/Hytm/aerospike-sizer/internal/sizing"
)

// Node is the generic node profile of the first estimate, independent of any provider.
type Node struct {
	VCPU      float64 `json:"vcpu"`
	RAMGiB    float64 `json:"ram_gib"`
	StorageTB float64 `json:"storage_tb"` // raw NVMe, decimal TB
	IOPS      float64 `json:"iops"`       // sustained planning IOPS: 4 KiB blocks read and written per second (catalog.Instance.IOPS)
}

// Bounds of the generic node: the largest values an estimate accepts, so that every figure stays
// finite whatever the request says.
const (
	MaxNodeVCPU      = 1e5
	MaxNodeRAMGiB    = 1e6
	MaxNodeStorageTB = 1e5
	MaxNodeIOPS      = 1e9
)

// Amounts returns the raw resources of the node, within its bounds.
func (n Node) Amounts() sizing.Amounts {
	n, _ = n.Bounded()
	return sizing.Amounts{Storage: n.StorageTB * 1e12, RAM: n.RAMGiB * catalog.GiB, CPU: n.VCPU, IOPS: n.IOPS}
}

// Bounded returns the node within its bounds, with the values it moved (sizing.Clamp).
func (n Node) Bounded() (Node, []sizing.Clamp) {
	var b sizing.Bounds
	b.Float("node.vcpu", &n.VCPU, 0, MaxNodeVCPU)
	b.Float("node.ram_gib", &n.RAMGiB, 0, MaxNodeRAMGiB)
	b.Float("node.storage_tb", &n.StorageTB, 0, MaxNodeStorageTB)
	b.Float("node.iops", &n.IOPS, 0, MaxNodeIOPS)
	return n, b.Clamps
}

// RowRequest is a configuration the user added to the comparison.
type RowRequest struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Region   string `json:"region"`
	Instance string `json:"instance"`
	Nodes    int    `json:"nodes"`
}

// DraftRequest is the configuration the add row of the comparison composes: a type to size before
// it is added (T30).
type DraftRequest struct {
	Provider string `json:"provider"`
	Region   string `json:"region"`
	Instance string `json:"instance"`
}

// Request is the whole form.
type Request struct {
	Workload   sizing.Workload   `json:"workload"`
	Node       Node              `json:"node"`
	Hypotheses sizing.Hypotheses `json:"hypotheses"`
	Network    network.Settings  `json:"network"`
	Rows       []RowRequest      `json:"rows"`
	Auto       []string          `json:"auto"` // providers whose recommended configuration is listed
	Pricing    Pricing           `json:"pricing"`
	Draft      *DraftRequest     `json:"draft,omitempty"` // the configuration the add row composes, to size
}

// Pricing is what the configurations are priced and recommended on (decision T21): a basis, and per
// provider the region of its recommended configuration.
type Pricing struct {
	Basis   catalog.Basis     `json:"basis"`
	Regions map[string]string `json:"regions"` // provider key → region id
}

// DefaultPricing prices on demand, each provider's recommendation in its default region. The map is
// new on every call: a request decodes into it, and must not leak into the next one.
func DefaultPricing() Pricing {
	regions := make(map[string]string, len(catalog.Providers))
	for _, p := range catalog.Providers {
		regions[p.Key] = p.DefaultRegion
	}
	return Pricing{Basis: catalog.OnDemand, Regions: regions}
}

// normalize keeps a known basis, else prices on demand, and per provider a region of the provider
// for its recommendation, else its default region; a value given but unknown gets a note. These are
// fallbacks of enumerations, not bounds: they are notes, not clamps (T18).
func (pr Pricing) normalize() (Pricing, []sizing.Message) {
	out := Pricing{Basis: pr.Basis, Regions: make(map[string]string, len(catalog.Providers))}
	var notes []sizing.Message
	if out.Basis != catalog.OnDemand && out.Basis != catalog.Commitment1Y {
		if out.Basis != "" {
			notes = append(notes, sizing.Note("note.unknown_pricing_basis", sizing.Args{"basis": string(out.Basis)}))
		}
		out.Basis = catalog.OnDemand
	}
	for _, p := range catalog.Providers {
		id := pr.Regions[p.Key]
		if _, ok := p.Region(id); ok {
			out.Regions[p.Key] = id
			continue
		}
		out.Regions[p.Key] = p.DefaultRegion
		if id != "" {
			def, _ := p.Region(p.DefaultRegion)
			notes = append(notes, sizing.Note("note.unknown_pricing_region", sizing.Args{"provider": p.Label, "region": id, "default_region": def.ID, "default_region_label": def.Label}))
		}
	}
	return out, notes
}

// DefaultRequest is the form as the interface opens. Every read finds its record: the share is a
// number rather than absent so that the form shows it and the URL can prefill it; a request that
// leaves it out keeps it.
func DefaultRequest() Request {
	auto := make([]string, 0, len(catalog.Providers))
	for _, p := range catalog.Providers {
		auto = append(auto, p.Key)
	}
	found := 1.0
	return Request{
		Workload:   sizing.Workload{ObjectSize: 1024, Objects: 500e6, ReadsPerSec: 200000, ReadsFound: &found, WritesPerSec: 40000, RF: 2, Engine: sizing.Device, IndexOn: sizing.InRAM, SindexOn: sizing.InRAM},
		Node:       Node{VCPU: 16, RAMGiB: 128, StorageTB: 3.75, IOPS: 200000},
		Hypotheses: sizing.DefaultHypotheses(),
		Network:    network.DefaultSettings(),
		Auto:       auto,
		Pricing:    DefaultPricing(),
	}
}

// Generic is the estimate on the generic node.
type Generic struct {
	Demand sizing.Detail  `json:"demand"` // whole cluster, with its parts
	Node   sizing.Amounts `json:"node"`   // raw, per node
	Usable sizing.Amounts `json:"usable"` // per node, at the ceilings
	sizing.Sizing
	// Load is the demand over the usable capacity of the nodes left after the planned loss.
	Load map[sizing.Constraint]float64 `json:"load"`
	// Checks are the fit's remarks on the node count when it is not comfortable: a topology rule
	// the count misses, a tight resource. Explain tells what drives the sizing. CheckMessages and
	// ExplainMessages are the same texts as codes and values (T22): one for one with Checks, and
	// the sentences of Explain, which joins them with a space.
	Checks          []string         `json:"checks"`
	CheckMessages   []sizing.Message `json:"check_messages"`
	Explain         string           `json:"explain"`
	ExplainMessages []sizing.Message `json:"explain_messages"`
}

// Cost is the monthly cost of a configuration, list prices.
type Cost struct {
	Compute  float64 `json:"compute"` // every cluster
	Shadow   float64 `json:"shadow"`  // the shadow volumes of every node, every cluster; 0 without shadow drives (T23)
	Network  float64 `json:"network"`
	Total    float64 `json:"total"`
	Clusters int     `json:"clusters"` // one per region with XDR
}

// Shadow is what a node's shadow drives cost (decision T23): one persistent network volume per
// local drive, in whole GiB, at least as large as the drive, at the provider's reference price per
// GiB-month in US East (catalog.ShadowPricesAsOf), the only charge counted.
type Shadow struct {
	catalog.ShadowVolume
	Volumes int     `json:"volumes"` // per node: the drives
	GiB     float64 `json:"gib"`     // per node, every volume
	Hourly  float64 `json:"hourly"`  // per node, in the recommendation score
	AsOf    string  `json:"as_of"`   // date the price was read
}

// Row is a configuration of the comparison.
type Row struct {
	ID       string           `json:"id"`
	Auto     bool             `json:"auto"` // the provider's recommended configuration
	Provider string           `json:"provider"`
	Region   catalog.Region   `json:"region"`
	Instance catalog.Instance `json:"instance"`
	Nodes    int              `json:"nodes"`
	Fit      sizing.Fit       `json:"fit"`
	Price    pricing.Quote    `json:"price"`
	Cost     Cost             `json:"cost"`
	Shadow   *Shadow          `json:"shadow,omitempty"` // the shadow volumes of a node, with shadow drives (T23)
	// Alternative is the cheapest instance type that fits comfortably with as many nodes, offered
	// when this configuration is tight or insufficient and another shape solves it.
	Alternative *Row `json:"alternative,omitempty"`
	// Dense is the configuration the same rule gives with sizing.BestNodesPerRack nodes in every
	// rack at least, more and smaller nodes, offered under a recommendation that holds fewer than
	// sizing.MinNodesPerRack per rack (T24); it has an alternative of its own when it is not
	// comfortable.
	Dense *Row `json:"dense,omitempty"`
}

// each calls fn on the row and on those that complete it: its alternative, its dense option and
// that option's alternative.
func (r *Row) each(fn func(*Row)) {
	fn(r)
	if r.Alternative != nil {
		fn(r.Alternative)
	}
	if r.Dense != nil {
		r.Dense.each(fn)
	}
}

// Draft is the configuration the add row composes, sized (T30): the fewest nodes of its type that
// fit comfortably, as the recommendation counts them, else the fewest that hold the ceilings, with
// the fit at that count; no count at all (0, insufficient) when the type does not suit the workload.
type Draft struct {
	Provider string        `json:"provider"`
	Region   string        `json:"region"`
	Instance string        `json:"instance"`
	Nodes    int           `json:"nodes"`
	Status   sizing.Status `json:"status"`
}

// Response is what the interface shows.
type Response struct {
	Generic    Generic           `json:"generic"`
	Layout     sizing.Layout     `json:"layout"`
	Workload   sizing.Workload   `json:"workload"`   // as normalized
	Hypotheses sizing.Hypotheses `json:"hypotheses"` // as normalized; ram_fill is the ceiling the demand calls for (Hypotheses.ForDemand)
	Settings   network.Settings  `json:"settings"`   // as normalized: options their prerequisites rule out are off
	Pricing    Pricing           `json:"pricing"`    // as normalized: a known basis, a known region per provider
	Network    network.Traffic   `json:"network"`
	Rows       []Row             `json:"rows"`
	Draft      *Draft            `json:"draft,omitempty"` // the add row's type sized; nil when unknown or not offered
	Pending    bool              `json:"pending"`         // live prices are being looked up: ask again shortly
	// Notes are in English; NoteMessages are the same notes as codes and values, one for one (T22).
	Notes        []string         `json:"notes"`
	NoteMessages []sizing.Message `json:"note_messages"`
	// Clamps are the inputs moved into their bounds, each with a note that says what was used and,
	// for the bounds of the model, what that changes: the workload, the generic node, the
	// hypotheses and the network settings, in that order; empty when nothing was bounded.
	Clamps []ClampNote `json:"clamps"`
}

// note adds a note, in English and as a message.
func (r *Response) note(m sizing.Message) {
	r.Notes = append(r.Notes, m.Text)
	r.NoteMessages = append(r.NoteMessages, m)
}

// ClampNote is an input the estimate moved into its bounds, with what the interface says of it.
type ClampNote struct {
	sizing.Clamp
	Note string `json:"note"`
}

// Quoter prices one node; *pricing.Book implements it.
type Quoter interface {
	Quote(provider, region string, inst catalog.Instance) pricing.Quote
}

// computation carries what every row is evaluated against.
type computation struct {
	demand  sizing.Amounts
	hyp     sizing.Hypotheses
	layout  sizing.Layout
	traffic network.Traffic
	quoter  Quoter
	basis   catalog.Basis
	shadow  bool // the drives are mirrored to shadow volumes, priced with the nodes (T23)
}

// rates returns what a node of the provider is priced on for the recommendation and the
// alternative: the basis, and the provider's shadow volume with shadow drives.
func (c computation) rates(p *catalog.Provider) sizing.Rates {
	r := sizing.Rates{Basis: c.basis}
	if c.shadow {
		r.Shadow = &p.Shadow
	}
	return r
}

// Compute answers a request.
func Compute(req Request, q Quoter) Response {
	w, wc := req.Workload.Bounded()
	n, nc := req.Node.Bounded()
	h, hc := req.Hypotheses.Bounded()
	s, sc := req.Network.Bounded()
	node := n.Amounts()
	clamps := clampNotes(slices.Concat(wc, nc, hc, sc), h)
	detail := sizing.Detailed(w, h)
	h = h.ForDemand(detail) // the RAM ceiling of a memory namespace follows its records
	pr, prNotes := req.Pricing.normalize()
	c := computation{demand: detail.Amounts, hyp: h, layout: s.Layout(w.RF), traffic: network.Estimate(s, w.Grown(h), h.Compression), quoter: q, basis: pr.Basis, shadow: w.Shadow}

	g := sizing.Size(c.demand, node, h, c.layout)
	explained := g.Explained(w, detail, node, h, c.layout)
	generic := Generic{Demand: detail, Node: node, Usable: h.Usable(node), Sizing: g, Load: map[sizing.Constraint]float64{},
		Checks: []string{}, CheckMessages: []sizing.Message{}, Explain: strings.Join(sizing.Texts(explained), " "), ExplainMessages: explained}
	if g.Nodes > 0 {
		fit := sizing.Evaluate(c.demand, node, g.Nodes, h, c.layout)
		generic.Load = fit.Load
		generic.CheckMessages = fit.Remarks()
		generic.Checks = sizing.Texts(generic.CheckMessages)
	}
	resp := Response{
		Generic:      generic,
		Layout:       c.layout,
		Workload:     w,
		Hypotheses:   h,
		Settings:     s,
		Pricing:      pr,
		Network:      c.traffic,
		Rows:         []Row{},
		Notes:        []string{},
		NoteMessages: []sizing.Message{},
		Clamps:       clamps,
	}
	for _, m := range slices.Concat(prNotes, indexNotes(req.Workload, w), shadowNotes(req.Workload, w)) {
		resp.note(m)
	}
	if h.Loss == sizing.RackLoss && c.layout.Racks == 1 {
		resp.note(sizing.Note("note.rack_loss_as_node", nil))
	}
	for i := range catalog.Providers {
		p := &catalog.Providers[i]
		if !slices.Contains(req.Auto, p.Key) {
			continue
		}
		region, _ := p.Region(pr.Regions[p.Key])
		o, ok := sizing.Recommend(p.Offered(region.ID), c.demand, h, c.layout, c.rates(p))
		if !ok {
			resp.note(sizing.Note("note.no_instance", sizing.Args{"provider": p.Label, "region": region.ID, "region_label": region.Label}))
			continue
		}
		row := c.row("auto-"+p.Key, true, p, region, o.Instance, o.Nodes)
		row.Dense = c.dense(row, p, region)
		resp.Rows = append(resp.Rows, row)
	}
	for _, r := range req.Rows {
		p, ok := catalog.Get(r.Provider)
		if !ok {
			resp.note(sizing.Note("note.unknown_provider", sizing.Args{"provider": r.Provider}))
			continue
		}
		region, okRegion := p.Region(r.Region)
		inst, okInst := p.Instance(r.Instance)
		if !okRegion || !okInst {
			resp.note(sizing.Note("note.unknown_row", sizing.Args{"provider": p.Label, "region": r.Region, "instance": r.Instance}))
			continue
		}
		if !inst.OfferedIn(region.ID) {
			resp.note(sizing.Note("note.not_offered", sizing.Args{"provider": p.Label, "instance": r.Instance, "region": region.ID, "region_label": region.Label}))
			continue
		}
		resp.Rows = append(resp.Rows, c.row(r.ID, false, p, region, inst, min(max(r.Nodes, 1), sizing.MaxNodes)))
	}
	for i := range resp.Rows {
		resp.Rows[i].each(func(r *Row) { resp.Pending = resp.Pending || r.Price.Source == pricing.Pending })
	}
	if req.Draft != nil {
		resp.Draft = c.draft(*req.Draft)
	}
	return resp
}

// draft sizes the configuration the add row composes (T30): the fewest nodes of its type that fit
// comfortably, as Recommend counts every type, else the fewest that hold the ceilings; nil when the
// type is unknown or not offered in the region, which is no matter for a note: the row is not added.
func (c computation) draft(d DraftRequest) *Draft {
	p, ok := catalog.Get(d.Provider)
	if !ok {
		return nil
	}
	region, okRegion := p.Region(d.Region)
	inst, okInst := p.Instance(d.Instance)
	if !okRegion || !okInst || !inst.OfferedIn(region.ID) {
		return nil
	}
	node := sizing.OfInstance(inst)
	out := &Draft{Provider: p.Key, Region: region.ID, Instance: inst.Name, Status: sizing.Short}
	n, ok := sizing.ComfortableNodes(c.demand, node, c.hyp, c.layout)
	if !ok {
		n = sizing.Size(c.demand, node, c.hyp, c.layout).Nodes
	}
	if n > 0 {
		out.Nodes = n
		out.Status = sizing.Evaluate(c.demand, node, n, c.hyp, c.layout).Status
	}
	return out
}

// dense returns the dense option of a recommendation that holds fewer than MinNodesPerRack nodes
// in some rack (T24): the configuration the same rule gives with BestNodesPerRack in every rack at
// least, evaluated on the layout of the cluster like any row; nil when the recommendation holds
// enough, or when no type suits the demand with that floor.
func (c computation) dense(r Row, p *catalog.Provider, region catalog.Region) *Row {
	if !c.layout.Sparse(r.Nodes) {
		return nil
	}
	o, ok := sizing.Recommend(p.Offered(region.ID), c.demand, c.hyp, c.layout.Dense(sizing.BestNodesPerRack), c.rates(p))
	if !ok {
		return nil
	}
	d := c.row(r.ID+"/dense", false, p, region, o.Instance, o.Nodes)
	return &d
}

// indexNotes say how the primary index of a request is planned when it cannot be planned where it
// was asked: on flash with the memory engine, which index-type flash does not work with, Bounded
// plans it in RAM. That is a rewrite of a placement, not a bound on a number: it is a note, not a
// clamp (T18).
func indexNotes(asked, w sizing.Workload) []sizing.Message {
	if asked.IndexOn == sizing.OnFlash && w.IndexOn == sizing.InRAM {
		return []sizing.Message{sizing.Note("note.flash_index_in_ram", nil)}
	}
	return nil
}

// shadowNotes say that shadow drives asked without a device to mirror are left out: the memory
// engine without persistence writes to no drive, so Bounded turns them off. A rewrite of an
// option, not a bound on a number: a note, not a clamp (T18).
func shadowNotes(asked, w sizing.Workload) []sizing.Message {
	if asked.Shadow && !w.Shadow {
		return []sizing.Message{sizing.Note("note.no_shadow_without_device", nil)}
	}
	return nil
}

// row evaluates a configuration, with a comfortable alternative among the types its region offers
// when it does not fit well. A topology issue (too few nodes, uneven racks) is the node count's: no
// other shape solves it.
func (c computation) row(id string, auto bool, p *catalog.Provider, region catalog.Region, inst catalog.Instance, nodes int) Row {
	r := c.evaluate(id, auto, p, region, inst, nodes)
	if r.Fit.Status == sizing.OK {
		return r
	}
	if alt, ok := sizing.Comfortable(p.Offered(region.ID), c.demand, c.hyp, c.layout, nodes, c.rates(p)); ok && alt.Name != inst.Name {
		a := c.evaluate(id+"/alt", false, p, region, alt, nodes)
		r.Alternative = &a
	}
	return r
}

func (c computation) evaluate(id string, auto bool, p *catalog.Provider, region catalog.Region, inst catalog.Instance, nodes int) Row {
	price := c.quote(p.Key, region.ID, inst)
	cost := Cost{Compute: price.Hourly * float64(nodes) * catalog.HoursPerMonth * float64(c.traffic.Clusters), Network: c.traffic.Costs[p.Key], Clusters: c.traffic.Clusters}
	r := Row{
		ID: id, Auto: auto, Provider: p.Key, Region: region, Instance: inst, Nodes: nodes,
		Fit:   sizing.Evaluate(c.demand, sizing.OfInstance(inst), nodes, c.hyp, c.layout),
		Price: price,
	}
	if c.shadow {
		// The volumes are priced at the reference, whatever the region, like a commitment: no live
		// source is read for them.
		gib := inst.ShadowGiB()
		r.Shadow = &Shadow{ShadowVolume: p.Shadow, Volumes: inst.Drives, GiB: gib, Hourly: p.Shadow.Hourly(gib), AsOf: catalog.ShadowPricesAsOf}
		cost.Shadow = gib * p.Shadow.GiBMonth * float64(nodes) * float64(c.traffic.Clusters)
	}
	cost.Total = cost.Compute + cost.Shadow + cost.Network
	r.Cost = cost
	return r
}

// quote prices one node on the basis: on demand, live where the quoter looks it up; with a one-year
// commitment, the reference in PricesRegion, which no live source gives (T21).
func (c computation) quote(provider, region string, inst catalog.Instance) pricing.Quote {
	if c.basis == catalog.Commitment1Y {
		return pricing.Quote{Hourly: inst.Rate(catalog.Commitment1Y), Source: pricing.Reference, Basis: catalog.Commitment1Y}
	}
	q := c.quoter.Quote(provider, region, inst)
	q.Basis = catalog.OnDemand
	return q
}
