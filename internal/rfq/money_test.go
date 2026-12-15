package rfq

import (
	"encoding/json"
	"math/big"
	"testing"
)

func TestParseMinor(t *testing.T) {
	cases := []struct {
		raw  string
		want Minor
		bad  bool
	}{
		{raw: "372", want: 37200},
		{raw: "372.5", want: 37250},
		{raw: "372.50", want: 37250},
		{raw: "0.01", want: 1},
		{raw: ".5", want: 50},
		{raw: "1,24,500.00", want: 12450000},
		{raw: "1,245.75", want: 124575},
		{raw: " ₹ 380 ", want: 38000},
		{raw: "Rs.380", want: 38000},
		{raw: "₱ 1250.25", want: 125025},
		{raw: "-50.25", want: -5025},
		{raw: "372.505", bad: true},
		{raw: "", bad: true},
		{raw: "three hundred", bad: true},
		{raw: "38o", bad: true},
	}
	for _, c := range cases {
		got, err := ParseMinor(c.raw)
		if c.bad {
			if err == nil {
				t.Errorf("ParseMinor(%q) = %d, wanted an error", c.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseMinor(%q): %v", c.raw, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseMinor(%q) = %d, want %d", c.raw, got, c.want)
		}
	}
}

func TestMinorDecimalRoundTrip(t *testing.T) {
	for _, want := range []Minor{0, 1, 99, 100, 37250, -5025, 12450000} {
		text := want.Decimal()
		got, err := ParseMinor(text)
		if err != nil {
			t.Fatalf("ParseMinor(%q): %v", text, err)
		}
		if got != want {
			t.Errorf("%d -> %q -> %d", want, text, got)
		}
	}
	if got := Minor(5).Decimal(); got != "0.05" {
		t.Errorf("5 paise printed as %q", got)
	}
	if got := Minor(-5).Decimal(); got != "-0.05" {
		t.Errorf("-5 paise printed as %q", got)
	}
}

func TestMinorJSONIsAString(t *testing.T) {
	// Money must not cross into the browser as a JSON number, because the
	// browser would parse it into the float this type exists to avoid.
	raw, err := json.Marshal(Minor(37250))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `"372.50"` {
		t.Fatalf("Minor marshalled as %s", raw)
	}
	var back Minor
	if err := json.Unmarshal([]byte(`"372.50"`), &back); err != nil || back != 37250 {
		t.Fatalf("round trip gave %d, %v", back, err)
	}
	if err := json.Unmarshal([]byte(`372.50`), &back); err != nil || back != 37250 {
		t.Fatalf("a bare number gave %d, %v", back, err)
	}
	if err := json.Unmarshal([]byte(`"372.505"`), &back); err == nil {
		t.Fatal("three decimal places should be refused")
	}
}

func TestRoundMinorIsHalfAwayFromZero(t *testing.T) {
	cases := []struct {
		num, den int64
		want     Minor
	}{
		{num: 1, den: 2, want: 1},     // 0.5 -> 1
		{num: 3, den: 2, want: 2},     // 1.5 -> 2
		{num: 5, den: 2, want: 3},     // 2.5 -> 3, not 2: this is not bankers' rounding
		{num: 49, den: 100, want: 0},  // 0.49 -> 0
		{num: 149, den: 100, want: 1}, // 1.49 -> 1
		{num: 151, den: 100, want: 2},
		{num: -1, den: 2, want: -1}, // -0.5 -> -1, away from zero
		{num: -149, den: 100, want: -1},
		{num: -151, den: 100, want: -2},
		{num: 400, den: 1, want: 400},
		{num: 0, den: 1, want: 0},
	}
	for _, c := range cases {
		if got := roundMinor(big.NewRat(c.num, c.den)); got != c.want {
			t.Errorf("roundMinor(%d/%d) = %d, want %d", c.num, c.den, got, c.want)
		}
	}
}

func TestParseQty(t *testing.T) {
	cases := []struct {
		raw  string
		want Qty
		bad  bool
	}{
		{raw: "250", want: 250000},
		{raw: "12.5", want: 12500},
		{raw: "0.125", want: 125},
		{raw: "1,000", want: 1000000},
		{raw: "0.1", want: 100},
		{raw: "0.1234", bad: true},
		{raw: "", bad: true},
		{raw: "many", bad: true},
	}
	for _, c := range cases {
		got, err := ParseQty(c.raw)
		if c.bad {
			if err == nil {
				t.Errorf("ParseQty(%q) = %d, wanted an error", c.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseQty(%q): %v", c.raw, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseQty(%q) = %d, want %d", c.raw, got, c.want)
		}
	}
}

func TestQtyDecimalTrimsZeros(t *testing.T) {
	cases := map[Qty]string{250000: "250", 12500: "12.5", 125: "0.125", 100: "0.1", 0: "0", -12500: "-12.5"}
	for q, want := range cases {
		if got := q.Decimal(); got != want {
			t.Errorf("Qty(%d).Decimal() = %q, want %q", q, got, want)
		}
	}
}

func TestQtyArithmeticIsExact(t *testing.T) {
	// The reason the type exists: a tenth plus two tenths is three tenths.
	a, _ := ParseQty("0.1")
	b, _ := ParseQty("0.2")
	if got := (a + b).Decimal(); got != "0.3" {
		t.Fatalf("0.1 + 0.2 = %q", got)
	}
}

func TestParseCurrency(t *testing.T) {
	if got, err := ParseCurrency("inr", ""); err != nil || got != INR {
		t.Errorf("inr -> %q, %v", got, err)
	}
	if got, err := ParseCurrency("Peso", ""); err != nil || got != PHP {
		t.Errorf("Peso -> %q, %v", got, err)
	}
	if got, err := ParseCurrency("", PHP); err != nil || got != PHP {
		t.Errorf("empty with a fallback -> %q, %v", got, err)
	}
	if _, err := ParseCurrency("", ""); err == nil {
		t.Error("empty with no fallback should be an error")
	}
	if _, err := ParseCurrency("USD", INR); err == nil {
		t.Error("a currency the tool cannot handle must be refused, not defaulted")
	}
}
