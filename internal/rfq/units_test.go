package rfq

import (
	"math/big"
	"strings"
	"testing"
)

func TestParseUnitReadsWhatDealersWrite(t *testing.T) {
	cases := map[string]string{
		"kg": "kg", "KG": "kg", "Kgs": "kg", "kilos": "kg",
		"MT": "t", "tonne": "t", "Tons": "t", "t": "t",
		"cum": "m3", "CU.M": "m3", "cbm": "m3",
		"bag": "bag", "Bags": "bag",
		"sft": "sqft", "SQ.FT": "sqft",
		"rmt": "m", "rft": "ft",
		"pcs": "nos", "each": "nos", "no.": "nos",
		"1000nos": "knos", "thousand": "knos",
		"qtl": "quintal", "brass": "brass", "trip": "trip",
	}
	for raw, want := range cases {
		got, err := ParseUnit(raw)
		if err != nil {
			t.Errorf("ParseUnit(%q): %v", raw, err)
			continue
		}
		if got.Code != want {
			t.Errorf("ParseUnit(%q) = %q, want %q", raw, got.Code, want)
		}
	}
}

func TestParseUnitRefusesTheUnknown(t *testing.T) {
	// An unknown unit must never fall back to pieces: that would price a tonne
	// of steel as though it were one item.
	for _, raw := range []string{"", "furlong", "lakh", "gunta", "widget"} {
		if got, err := ParseUnit(raw); err == nil {
			t.Errorf("ParseUnit(%q) = %q, wanted an error", raw, got.Code)
		}
	}
	_, err := ParseUnit("furlong")
	if err == nil || !strings.Contains(err.Error(), "furlong") {
		t.Errorf("the error should name the unit it could not read: %v", err)
	}
}

func TestUnitFactorsAreExact(t *testing.T) {
	// Each of these is an arithmetic identity, not a figure taken from anywhere.
	cases := []struct {
		code     string
		num, den int64
	}{
		{code: "t", num: 1000, den: 1},
		{code: "quintal", num: 100, den: 1},
		{code: "g", num: 1, den: 1000},
		{code: "ft", num: 3048, den: 10000},    // a foot is 0.3048 m exactly
		{code: "sqft", num: 9290304, den: 1e8}, // 0.3048^2
		{code: "cft", num: 28316846592, den: 1e12},
		{code: "brass", num: 2831684659200, den: 1e12}, // 100 cubic feet
		{code: "knos", num: 1000, den: 1},
	}
	for _, c := range cases {
		unit, err := ParseUnit(c.code)
		if err != nil {
			t.Fatalf("%s: %v", c.code, err)
		}
		want := big.NewRat(c.num, c.den)
		if unit.Factor().Cmp(want) != 0 {
			t.Errorf("%s factor = %s, want %s", c.code, unit.Factor(), want)
		}
	}
	// a brass really is a hundred cubic feet
	cft, _ := ParseUnit("cft")
	brass, _ := ParseUnit("brass")
	hundred := new(big.Rat).Mul(cft.Factor(), big.NewRat(100, 1))
	if brass.Factor().Cmp(hundred) != 0 {
		t.Errorf("a brass is %s cu m, a hundred cubic feet is %s", brass.Factor(), hundred)
	}
}

func rat(t *testing.T, decimal string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(decimal)
	if !ok {
		t.Fatalf("%q is not a number", decimal)
	}
	return r
}

func TestConvertQty(t *testing.T) {
	cases := []struct {
		name       string
		line       Measure
		unit       string
		pack       *Pack
		wantQty    string // decimal, exact
		assumption bool
		wantErr    string // substring; empty means no error
	}{
		{
			name:    "same unit, no packs",
			line:    Measure{Qty: 12500, Unit: "t"}, // 12.5 t
			unit:    "t",
			wantQty: "12.5",
		},
		{
			name:    "tonnes against kilogrammes",
			line:    Measure{Qty: 12500, Unit: "t"},
			unit:    "kg",
			wantQty: "12500",
		},
		{
			name:    "quintals against tonnes",
			line:    Measure{Qty: 25000, Unit: "quintal"}, // 25 quintal = 2.5 t
			unit:    "t",
			wantQty: "2.5",
		},
		{
			name:    "bags of fifty against the same bags",
			line:    Measure{Qty: 250000, Unit: "bag", Pack: &Pack{Qty: 50000, Unit: "kg"}},
			unit:    "bag",
			pack:    &Pack{Qty: 50000, Unit: "kg"},
			wantQty: "250",
		},
		{
			name: "a dealer whose bag is forty-three kilogrammes, not fifty",
			// 250 bags of 50 kg = 12,500 kg; at 43 kg a bag that is 290.697... bags
			line:       Measure{Qty: 250000, Unit: "bag", Pack: &Pack{Qty: 50000, Unit: "kg"}},
			unit:       "bag",
			pack:       &Pack{Qty: 43000, Unit: "kg"},
			wantQty:    "12500/43", // 12,500 kg at 43 kg a bag
			assumption: true,
		},
		{
			name:    "bags of fifty priced by the tonne",
			line:    Measure{Qty: 250000, Unit: "bag", Pack: &Pack{Qty: 50000, Unit: "kg"}},
			unit:    "t",
			wantQty: "12.5",
		},
		{
			name:       "a dealer quoting per bag without saying the size",
			line:       Measure{Qty: 250000, Unit: "bag", Pack: &Pack{Qty: 50000, Unit: "kg"}},
			unit:       "bag",
			wantQty:    "250",
			assumption: true,
		},
		{
			name:    "bricks per thousand",
			line:    Measure{Qty: 8000000, Unit: "nos"}, // 8,000 bricks
			unit:    "knos",
			wantQty: "8",
		},
		{
			name:    "tiles by the box against square metres",
			line:    Measure{Qty: 120000, Unit: "box", Pack: &Pack{Qty: 1440, Unit: "m2"}}, // 120 boxes of 1.44 sq m
			unit:    "m2",
			wantQty: "172.8",
		},
		{
			name:    "square metres priced by the square foot",
			line:    Measure{Qty: 100000, Unit: "m2"},
			unit:    "sqft",
			wantQty: "10000000000/9290304", // 100 sq m / 0.09290304 sq m a sq ft
		},
		{
			name:    "sand by the brass priced by the cubic metre",
			line:    Measure{Qty: 2000, Unit: "brass"}, // 2 brass
			unit:    "m3",
			wantQty: "5.6633693184",
		},
		{
			name:    "both sides bare bags",
			line:    Measure{Qty: 40000, Unit: "bag"},
			unit:    "bag",
			wantQty: "40",
		},
		{
			name:    "mass against length cannot be reconciled",
			line:    Measure{Qty: 500000, Unit: "kg"},
			unit:    "m",
			wantErr: "measure different things",
		},
		{
			name:    "a bag against a box, with neither size stated",
			line:    Measure{Qty: 40000, Unit: "bag"},
			unit:    "box",
			wantErr: "ask the dealer for the box size",
		},
		{
			name:    "a dealer quoting per trip with no load stated, against tonnes",
			line:    Measure{Qty: 20000, Unit: "t"},
			unit:    "trip",
			wantErr: "did not say what one trip holds",
		},
		{
			name:    "an RFQ line of bare boxes against a measured quote",
			line:    Measure{Qty: 120000, Unit: "box"},
			unit:    "m2",
			wantErr: "state what one box holds",
		},
		{
			name:    "an unknown quoted unit",
			line:    Measure{Qty: 1000, Unit: "kg"},
			unit:    "furlong",
			wantErr: "not a unit this tool knows",
		},
		{
			name:    "a pack size that is itself a pack",
			line:    Measure{Qty: 1000, Unit: "bag", Pack: &Pack{Qty: 2000, Unit: "box"}},
			unit:    "kg",
			wantErr: "cannot itself be a box",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ConvertQty(c.line, c.unit, c.pack)
			if c.wantErr != "" {
				if err == nil {
					t.Fatalf("wanted an error containing %q, got qty %s", c.wantErr, got.Qty)
				}
				if !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("error %q does not contain %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Qty.Cmp(rat(t, c.wantQty)) != 0 {
				t.Errorf("qty = %s, want %s", got.Qty.FloatString(12), c.wantQty)
			}
			if c.assumption && got.Assumption == "" {
				t.Error("this conversion took something as read and should say so")
			}
			if !c.assumption && got.Assumption != "" {
				t.Errorf("unexpected assumption: %s", got.Assumption)
			}
			if got.Basis == "" {
				t.Error("every conversion must state its basis")
			}
		})
	}
}
