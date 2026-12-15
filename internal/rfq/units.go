package rfq

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// Dim is the physical dimension a unit measures. Two quantities can only be
// reconciled with each other inside one dimension: kilogrammes against tonnes,
// yes; kilogrammes against running metres, never.
type Dim string

const (
	DimMass   Dim = "mass"
	DimVolume Dim = "volume"
	DimLength Dim = "length"
	DimArea   Dim = "area"
	DimCount  Dim = "count"
)

// BaseUnit is the unit every quantity in a dimension is reduced to before two
// of them are compared.
func (d Dim) BaseUnit() string {
	switch d {
	case DimMass:
		return "kg"
	case DimVolume:
		return "m3"
	case DimLength:
		return "m"
	case DimArea:
		return "m2"
	case DimCount:
		return "nos"
	}
	return string(d)
}

// Unit is one way a building material is sold.
//
// Num and Den give the conversion exactly, as whole numbers: one of this unit
// is Num/Den of the dimension's base unit. A foot is 3048/10000 of a metre, not
// 0.3048 of one, because the second of those is a binary float and this tool
// does not use binary floats for anything a supplier will invoice.
//
// A Pack unit — a bag, a box, a bundle, a trip — is not a measurement. It is a
// container, and its size is whatever the dealer filled it to. Pack units carry
// no conversion at all; they are bridged to a measured dimension only by a pack
// size somebody stated, and where nobody stated one the tool says so.
type Unit struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Dim   Dim    `json:"dim"`
	Num   int64  `json:"-"`
	Den   int64  `json:"-"`
	Pack  bool   `json:"pack"`
	Note  string `json:"note,omitempty"`
}

// Factor is one of this unit expressed in the dimension's base unit.
func (u Unit) Factor() *big.Rat { return big.NewRat(u.Num, u.Den) }

// unitTable is this tool's own list of selling units for building materials in
// India and the Philippines. It is a list of units, not a list of prices or
// standards: every conversion in it is an exact arithmetic identity (a tonne is
// a thousand kilogrammes; a brass is a hundred cubic feet) and none of it is a
// rate, a grade or a specification taken from anywhere.
var unitTable = []Unit{
	{Code: "kg", Label: "kilogramme (kg)", Dim: DimMass, Num: 1, Den: 1},
	{Code: "g", Label: "gramme (g)", Dim: DimMass, Num: 1, Den: 1000},
	{Code: "t", Label: "metric tonne (t)", Dim: DimMass, Num: 1000, Den: 1},
	{Code: "quintal", Label: "quintal (100 kg)", Dim: DimMass, Num: 100, Den: 1},
	{Code: "m3", Label: "cubic metre (cu m)", Dim: DimVolume, Num: 1, Den: 1},
	{Code: "cft", Label: "cubic foot (cft)", Dim: DimVolume, Num: 28316846592, Den: 1000000000000},
	{Code: "brass", Label: "brass (100 cft)", Dim: DimVolume, Num: 2831684659200, Den: 1000000000000,
		Note: "a brass is 100 cubic feet; sand and aggregate are sold this way in much of India"},
	{Code: "l", Label: "litre (l)", Dim: DimVolume, Num: 1, Den: 1000},
	{Code: "ml", Label: "millilitre (ml)", Dim: DimVolume, Num: 1, Den: 1000000},
	{Code: "m", Label: "metre (m, running metre)", Dim: DimLength, Num: 1, Den: 1},
	{Code: "cm", Label: "centimetre (cm)", Dim: DimLength, Num: 1, Den: 100},
	{Code: "mm", Label: "millimetre (mm)", Dim: DimLength, Num: 1, Den: 1000},
	{Code: "km", Label: "kilometre (km)", Dim: DimLength, Num: 1000, Den: 1},
	{Code: "ft", Label: "foot (ft, running foot)", Dim: DimLength, Num: 3048, Den: 10000},
	{Code: "in", Label: "inch (in)", Dim: DimLength, Num: 254, Den: 10000},
	{Code: "m2", Label: "square metre (sq m)", Dim: DimArea, Num: 1, Den: 1},
	{Code: "sqft", Label: "square foot (sq ft)", Dim: DimArea, Num: 9290304, Den: 100000000},
	{Code: "nos", Label: "number (nos, pieces)", Dim: DimCount, Num: 1, Den: 1},
	{Code: "knos", Label: "per 1,000 nos", Dim: DimCount, Num: 1000, Den: 1,
		Note: "bricks and blocks are often quoted per thousand"},
	{Code: "bag", Label: "bag", Dim: DimCount, Num: 1, Den: 1, Pack: true},
	{Code: "box", Label: "box / carton", Dim: DimCount, Num: 1, Den: 1, Pack: true},
	{Code: "bundle", Label: "bundle", Dim: DimCount, Num: 1, Den: 1, Pack: true},
	{Code: "coil", Label: "coil", Dim: DimCount, Num: 1, Den: 1, Pack: true},
	{Code: "roll", Label: "roll", Dim: DimCount, Num: 1, Den: 1, Pack: true},
	{Code: "sheet", Label: "sheet", Dim: DimCount, Num: 1, Den: 1, Pack: true},
	{Code: "set", Label: "set", Dim: DimCount, Num: 1, Den: 1, Pack: true},
	{Code: "drum", Label: "drum", Dim: DimCount, Num: 1, Den: 1, Pack: true},
	{Code: "tin", Label: "tin", Dim: DimCount, Num: 1, Den: 1, Pack: true},
	{Code: "bucket", Label: "bucket / pail", Dim: DimCount, Num: 1, Den: 1, Pack: true},
	{Code: "trip", Label: "trip / tipper load", Dim: DimCount, Num: 1, Den: 1, Pack: true,
		Note: "a trip is whatever the lorry holds; state the load in tonnes or cubic metres or it cannot be compared"},
	{Code: "load", Label: "truck load", Dim: DimCount, Num: 1, Den: 1, Pack: true},
}

// unitAliases maps the spellings a dealer actually writes onto the table's own
// codes. A reply that says "per MT" or "per cum" is read, not refused.
var unitAliases = map[string]string{
	"kgs": "kg", "kilo": "kg", "kilos": "kg", "kilogram": "kg", "kilogramme": "kg", "kgs.": "kg",
	"gram": "g", "grams": "g", "gm": "g", "gms": "g",
	"ton": "t", "tons": "t", "tonne": "t", "tonnes": "t", "mt": "t", "tn": "t",
	"qtl": "quintal", "quintals": "quintal", "q": "quintal",
	"cum": "m3", "cu.m": "m3", "cu m": "m3", "cubicmetre": "m3", "cbm": "m3", "m^3": "m3", "cumec": "m3",
	"cuft": "cft", "cu.ft": "cft", "cu ft": "cft", "cubicfeet": "cft", "cfts": "cft",
	"brasses": "brass",
	"ltr":     "l", "ltrs": "l", "litre": "l", "litres": "l", "liter": "l", "liters": "l", "lt": "l",
	"rmt": "m", "rm": "m", "mtr": "m", "mtrs": "m", "metre": "m", "metres": "m", "meter": "m", "meters": "m", "run m": "m",
	"rft": "ft", "feet": "ft", "foot": "ft", "fts": "ft",
	"inch": "in", "inches": "in", "\"": "in",
	"sqm": "m2", "sq.m": "m2", "sq m": "m2", "sqmt": "m2", "m^2": "m2", "squaremetre": "m2",
	"sft": "sqft", "sq.ft": "sqft", "sq ft": "sqft", "sqfts": "sqft", "sqfeet": "sqft",
	"no": "nos", "no.": "nos", "nos.": "nos", "number": "nos", "numbers": "nos", "pc": "nos", "pcs": "nos",
	"piece": "nos", "pieces": "nos", "each": "nos", "ea": "nos", "unit": "nos", "units": "nos", "qty": "nos",
	"1000nos": "knos", "1000 nos": "knos", "per1000": "knos", "thousand": "knos", "k": "knos", "mille": "knos",
	"bags": "bag", "boxes": "box", "carton": "box", "cartons": "box", "ctn": "box",
	"bundles": "bundle", "bdl": "bundle", "coils": "coil", "rolls": "roll", "sheets": "sheet",
	"sets": "set", "drums": "drum", "tins": "tin", "buckets": "bucket", "pail": "bucket", "pails": "bucket",
	"trips": "trip", "tipper": "trip", "loads": "load", "truck": "load", "truckload": "load", "lorry": "load",
}

var unitsByCode = func() map[string]Unit {
	out := make(map[string]Unit, len(unitTable))
	for _, u := range unitTable {
		out[u.Code] = u
	}
	return out
}()

// AllUnits is the table, for the interface to offer.
func AllUnits() []Unit {
	out := append([]Unit(nil), unitTable...)
	return out
}

// UnitCodes is every code the table holds, sorted, for validating a selection
// that arrived from a form rather than trusting what the form sent.
func UnitCodes() []string {
	out := make([]string, 0, len(unitTable))
	for _, u := range unitTable {
		out = append(out, u.Code)
	}
	sort.Strings(out)
	return out
}

// ParseUnit reads a unit code or one of the spellings dealers use. An unknown
// unit is an error that names it — never a silent fallback to pieces, which
// would price a tonne as though it were one item.
func ParseUnit(raw string) (Unit, error) {
	key := strings.ToLower(strings.TrimSpace(raw))
	key = strings.TrimSuffix(key, ".")
	if key == "" {
		return Unit{}, fmt.Errorf("no unit given")
	}
	if u, ok := unitsByCode[key]; ok {
		return u, nil
	}
	if code, ok := unitAliases[key]; ok {
		return unitsByCode[code], nil
	}
	// a trailing full stop is common ("per MT.") and was trimmed above; try the
	// alias table once more without internal spaces, for "cu m" typed "cu  m"
	compact := strings.Join(strings.Fields(key), " ")
	if code, ok := unitAliases[compact]; ok {
		return unitsByCode[code], nil
	}
	return Unit{}, fmt.Errorf("%q is not a unit this tool knows; the units it knows are %s",
		raw, strings.Join(UnitCodes(), ", "))
}

// Pack is the size of one container: 50 kg in a bag, 1.44 sq m in a box of
// tiles, 2 t on a trip. It is what turns a count of containers into something
// that can be compared with a quantity someone else quoted by weight.
type Pack struct {
	Qty  Qty    `json:"qty"`
	Unit string `json:"unit"`
}

// Describe renders the pack for the screen: "50 kg".
func (p *Pack) Describe() string {
	if p == nil || p.Qty == 0 {
		return ""
	}
	unit, err := ParseUnit(p.Unit)
	if err != nil {
		return p.Qty.Decimal() + " " + p.Unit
	}
	return p.Qty.Decimal() + " " + unit.Code
}

// Measure is a quantity in a unit, with the size of one pack where the unit is
// a pack. "250 bags of 50 kg". "12.5 t". "40 boxes" with no size stated.
type Measure struct {
	Qty  Qty    `json:"qty"`
	Unit string `json:"unit"`
	Pack *Pack  `json:"pack,omitempty"`
}

// Resolved is a Measure reduced to something comparable.
//
// Dim and Base are the quantity in the dimension's base unit. PackCode is set
// instead when the measure is a bare count of containers that nothing bridges
// to a measured dimension — forty boxes, with nobody having said what is in a
// box. A bare count is only ever comparable with a bare count of the same
// container.
type Resolved struct {
	Dim      Dim
	PackCode string
	Base     *big.Rat // the whole quantity, in Dim's base unit
	PerUnit  *big.Rat // one of Measure.Unit, in Dim's base unit
	Bridged  bool     // a pack size was used to get here
}

// Resolve reduces the measure, or explains why it cannot be reduced.
func (m Measure) Resolve() (Resolved, error) {
	unit, err := ParseUnit(m.Unit)
	if err != nil {
		return Resolved{}, err
	}
	if !unit.Pack || m.Pack == nil || m.Pack.Qty == 0 {
		if unit.Pack {
			// A bare count of containers. Comparable only with the same container.
			return Resolved{
				Dim:      DimCount,
				PackCode: unit.Code,
				Base:     m.Qty.Rat(),
				PerUnit:  big.NewRat(1, 1),
			}, nil
		}
		return Resolved{
			Dim:     unit.Dim,
			Base:    new(big.Rat).Mul(m.Qty.Rat(), unit.Factor()),
			PerUnit: unit.Factor(),
		}, nil
	}

	packUnit, err := ParseUnit(m.Pack.Unit)
	if err != nil {
		return Resolved{}, fmt.Errorf("the pack size is in %w", err)
	}
	if packUnit.Pack {
		return Resolved{}, fmt.Errorf("a pack size cannot itself be a %s: say how many kilogrammes, litres, metres or pieces are in one %s",
			packUnit.Code, unit.Code)
	}
	if m.Pack.Qty < 0 {
		return Resolved{}, fmt.Errorf("a pack cannot hold a negative quantity")
	}
	// one container = pack qty, in the pack unit's dimension
	perUnit := new(big.Rat).Mul(m.Pack.Qty.Rat(), packUnit.Factor())
	return Resolved{
		Dim:     packUnit.Dim,
		Base:    new(big.Rat).Mul(m.Qty.Rat(), perUnit),
		PerUnit: perUnit,
		Bridged: true,
	}, nil
}

// Conversion is the answer to the only question the comparison engine asks of
// the units: how many of the dealer's quoted unit make up the quantity on this
// RFQ line?
type Conversion struct {
	// Quantity in the dealer's quoted unit, exactly.
	Qty *big.Rat
	// Assumption, if the tool had to take something as read to get here. It is
	// shown on the comparison beside the figure, never swallowed.
	Assumption string
	// Basis is a plain sentence naming what was converted into what.
	Basis string
}

// ConvertQty works out how many of quotedUnit (with the dealer's own pack size,
// where they gave one) make up the RFQ line's quantity.
//
// It refuses rather than guesses. Two units in different dimensions, two
// different containers, a container whose size nobody stated on either side of
// a measured line — each of those comes back as an error naming what is missing,
// because a comparison built on a guessed conversion recommends the wrong
// dealer, and that is worse than no comparison at all.
func ConvertQty(line Measure, quotedUnit string, quotedPack *Pack) (Conversion, error) {
	lineUnit, err := ParseUnit(line.Unit)
	if err != nil {
		return Conversion{}, fmt.Errorf("the RFQ line's unit: %w", err)
	}
	dealerUnit, err := ParseUnit(quotedUnit)
	if err != nil {
		return Conversion{}, fmt.Errorf("the quoted unit: %w", err)
	}

	lineSide, err := line.Resolve()
	if err != nil {
		return Conversion{}, err
	}
	dealerSide, err := Measure{Qty: 1000, Unit: dealerUnit.Code, Pack: quotedPack}.Resolve()
	if err != nil {
		return Conversion{}, err
	}

	switch {
	// Both sides are bare containers.
	case lineSide.PackCode != "" && dealerSide.PackCode != "":
		if lineSide.PackCode != dealerSide.PackCode {
			return Conversion{}, fmt.Errorf("the RFQ asks per %s and the quote is per %s, and neither says what is in one: ask the dealer for the %s size in kg, litres, metres or pieces",
				lineSide.PackCode, dealerSide.PackCode, dealerSide.PackCode)
		}
		return Conversion{
			Qty:   new(big.Rat).Set(lineSide.Base),
			Basis: fmt.Sprintf("per %s, as asked — neither side stated what one %s holds", lineUnit.Code, lineUnit.Code),
		}, nil

	// The dealer quoted per container without saying its size, against a line
	// measured by weight, volume, length, area or piece.
	case dealerSide.PackCode != "":
		if lineUnit.Pack && lineUnit.Code == dealerSide.PackCode {
			return Conversion{
				Qty: new(big.Rat).Set(line.Qty.Rat()),
				Assumption: fmt.Sprintf("the dealer did not state their %s size, so it is taken to be the %s in your RFQ",
					dealerUnit.Code, line.Pack.Describe()),
				Basis: fmt.Sprintf("per %s of %s", dealerUnit.Code, line.Pack.Describe()),
			}, nil
		}
		return Conversion{}, fmt.Errorf("the quote is per %s and did not say what one %s holds, so it cannot be set against a line in %s: ask the dealer for the %s size",
			dealerUnit.Code, dealerUnit.Code, lineUnit.Code, dealerUnit.Code)

	// The RFQ line is a bare container count and the dealer quoted a measure.
	case lineSide.PackCode != "":
		if dealerUnit.Pack && dealerUnit.Code == lineSide.PackCode {
			return Conversion{
				Qty: new(big.Rat).Set(line.Qty.Rat()),
				Assumption: fmt.Sprintf("your RFQ did not state a %s size, so the dealer's %s is taken as the %s you asked for",
					lineUnit.Code, quotedPack.Describe(), lineUnit.Code),
				Basis: fmt.Sprintf("per %s of %s, the dealer's own size", dealerUnit.Code, quotedPack.Describe()),
			}, nil
		}
		return Conversion{}, fmt.Errorf("your RFQ line is %s %s with no size stated, and the quote is per %s: state what one %s holds on the RFQ line so the two can be set against each other",
			line.Qty.Decimal(), lineUnit.Code, dealerUnit.Code, lineUnit.Code)
	}

	if lineSide.Dim != dealerSide.Dim {
		return Conversion{}, fmt.Errorf("the RFQ line is in %s (%s) and the quote is per %s (%s): these measure different things and this tool will not convert between them",
			lineUnit.Code, lineSide.Dim, dealerUnit.Code, dealerSide.Dim)
	}
	if dealerSide.PerUnit.Sign() == 0 {
		return Conversion{}, fmt.Errorf("one %s works out to nothing, so the quantity cannot be worked out", dealerUnit.Code)
	}

	qty := new(big.Rat).Quo(lineSide.Base, dealerSide.PerUnit)
	basis := fmt.Sprintf("%s %s", line.Qty.Decimal(), lineUnit.Code)
	if lineSide.Bridged {
		basis += fmt.Sprintf(" of %s", line.Pack.Describe())
	}
	basis += fmt.Sprintf(" = %s %s", ratDecimal(lineSide.Base, 3), lineSide.Dim.BaseUnit())
	if dealerUnit.Pack && quotedPack != nil {
		basis += fmt.Sprintf(", priced per %s of %s", dealerUnit.Code, quotedPack.Describe())
	} else {
		basis += fmt.Sprintf(", priced per %s", dealerUnit.Code)
	}
	assumption := ""
	if dealerUnit.Pack && quotedPack != nil && lineSide.Bridged && line.Pack != nil &&
		(quotedPack.Qty != line.Pack.Qty || !sameUnit(quotedPack.Unit, line.Pack.Unit)) {
		assumption = fmt.Sprintf("the dealer's %s holds %s, not the %s in your RFQ, so the quantity was converted through %s",
			dealerUnit.Code, quotedPack.Describe(), line.Pack.Describe(), lineSide.Dim.BaseUnit())
	}
	return Conversion{Qty: qty, Assumption: assumption, Basis: basis}, nil
}

func sameUnit(a, b string) bool {
	ua, errA := ParseUnit(a)
	ub, errB := ParseUnit(b)
	if errA != nil || errB != nil {
		return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	return ua.Code == ub.Code
}

// ratDecimal renders an exact rational with at most places decimals, trimming
// trailing zeros, for a sentence on the screen. It is never used for money.
func ratDecimal(r *big.Rat, places int) string {
	text := r.FloatString(places)
	if strings.Contains(text, ".") {
		text = strings.TrimRight(text, "0")
		text = strings.TrimSuffix(text, ".")
	}
	return text
}
