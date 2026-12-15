package rfq

import (
	"strings"
	"testing"
	"time"
)

func money(t *testing.T, raw string) Minor {
	t.Helper()
	m, err := ParseMinor(raw)
	if err != nil {
		t.Fatalf("ParseMinor(%q): %v", raw, err)
	}
	return m
}

func qty(t *testing.T, raw string) Qty {
	t.Helper()
	q, err := ParseQty(raw)
	if err != nil {
		t.Fatalf("ParseQty(%q): %v", raw, err)
	}
	return q
}

// testDealers are two suppliers used across the comparison tests.
func testDealers() []Dealer {
	return []Dealer{
		{ID: "D-1", Name: "Anand Building Materials", Place: "Hubballi", Phone: "+91 90000 00001"},
		{ID: "D-2", Name: "Bharath Traders", Place: "Dharwad", Phone: "+91 90000 00002"},
		{ID: "D-3", Name: "Chetan Steel & Cement", Place: "Belagavi", Phone: "+91 90000 00003"},
	}
}

// threeLineRFQ is the enquiry the award tests are built on: cement by the bag,
// steel by the tonne, tiles by the square metre.
func threeLineRFQ(t *testing.T) RFQ {
	t.Helper()
	return RFQ{
		ID: "RFQ-0001", Title: "Slab stage — Vidyanagar site", Site: "Vidyanagar", Currency: INR,
		CreatedOn: MustParseDate("2026-12-01"),
		Lines: []Line{
			{Ref: "1", Item: "OPC 53 grade cement", Spec: "any ISI-marked brand", Qty: qty(t, "250"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}},
			{Ref: "2", Item: "TMT bar Fe500D 12 mm", Qty: qty(t, "2"), Unit: "t"},
			{Ref: "3", Item: "Vitrified floor tile 600x600", Qty: qty(t, "100"), Unit: "m2"},
		},
	}
}

// liveQuote builds a quote that is live on 2026-12-10, ex-godown with a stated
// freight charge and 18 per cent tax on top.
func liveQuote(t *testing.T, id, dealer string, cement, steel, tile, freight string) Quote {
	t.Helper()
	q := Quote{
		ID: id, DealerID: dealer, Source: "pasted reply", Currency: INR,
		ReceivedOn: MustParseDate("2026-12-08"), RecordedAt: time.Now(),
		TaxBps: 1800, TaxIncluded: false,
		DeliveryStated: true, DeliveryCharge: money(t, freight),
		ValidFrom: MustParseDate("2026-12-08"), ValidUntil: MustParseDate("2026-12-18"),
		CreditDays: 0,
		Items: []QuoteItem{
			{Ref: "1", Price: money(t, cement), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}},
			{Ref: "2", Price: money(t, steel), Unit: "t"},
			{Ref: "3", Price: money(t, tile), Unit: "m2"},
		},
	}
	return q
}

func compareOn(t *testing.T, enquiry RFQ, asOf string, tweak func(*Basis)) Comparison {
	t.Helper()
	basis := DefaultBasis(INR)
	basis.AsOf = MustParseDate(asOf)
	if tweak != nil {
		tweak(&basis)
	}
	out, err := Compare(enquiry, testDealers(), basis)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	return out
}

func columnFor(t *testing.T, out Comparison, quoteID string) DealerColumn {
	t.Helper()
	for _, column := range out.Dealers {
		if column.QuoteID == quoteID {
			return column
		}
	}
	t.Fatalf("no column for quote %s", quoteID)
	return DealerColumn{}
}

func cellFor(t *testing.T, out Comparison, ref, quoteID string) Cell {
	t.Helper()
	for _, row := range out.Lines {
		if row.Ref != ref {
			continue
		}
		for _, cell := range row.Cells {
			if cell.QuoteID == quoteID {
				return cell
			}
		}
	}
	t.Fatalf("no cell for line %s of quote %s", ref, quoteID)
	return Cell{}
}

// ---------------------------------------------------------------- the basis

func TestEveryComparisonStatesItsBasis(t *testing.T) {
	enquiry := threeLineRFQ(t)
	enquiry.Quotes = []Quote{liveQuote(t, "Q-1", "D-1", "380", "62000", "450", "1500")}
	out := compareOn(t, enquiry, "2026-12-10", nil)
	if out.BasisText == "" {
		t.Fatal("a comparison with no stated basis is the defect this tool exists to avoid")
	}
	for _, want := range []string{"before tax", "delivered to site", "INR", "2026-12-10", "not priced"} {
		if !strings.Contains(out.BasisText, want) {
			t.Errorf("basis %q does not mention %q", out.BasisText, want)
		}
	}
	inclusive := compareOn(t, enquiry, "2026-12-10", func(b *Basis) { b.TaxMode = TaxInclusive })
	if !strings.Contains(inclusive.BasisText, "inclusive of tax") {
		t.Errorf("tax-inclusive basis reads %q", inclusive.BasisText)
	}
}

func TestBasisRefusesNonsense(t *testing.T) {
	bad := []Basis{
		{Currency: "USD", TaxMode: TaxExclusive},
		{Currency: INR, TaxMode: "net"},
		{Currency: INR, DeliveryMode: "airlifted"},
		{Currency: INR, FinanceBps: -1},
		{Currency: INR, FinanceBps: 99999},
	}
	for _, basis := range bad {
		b := basis
		if err := b.Validate(); err == nil {
			t.Errorf("%+v should not validate", basis)
		}
	}
}

// ------------------------------------------------- tax inclusive vs exclusive

func TestTaxInclusiveAgainstExclusive(t *testing.T) {
	// The defect this guards: 380 a bag inclusive of 28 per cent is CHEAPER
	// than 300 a bag before tax, and a comparison that sets the two figures
	// side by side without normalising recommends the wrong dealer.
	enquiry := threeLineRFQ(t)
	enquiry.Lines = enquiry.Lines[:1]
	inclusiveQuote := Quote{
		ID: "Q-INC", DealerID: "D-1", Currency: INR, Source: "phone",
		TaxBps: 2800, TaxIncluded: true,
		DeliveryIncluded: true,
		ValidUntil:       MustParseDate("2026-12-18"),
		Items:            []QuoteItem{{Ref: "1", Price: money(t, "380"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}}},
	}
	exclusiveQuote := Quote{
		ID: "Q-EX", DealerID: "D-2", Currency: INR, Source: "phone",
		TaxBps: 2800, TaxIncluded: false,
		DeliveryIncluded: true,
		ValidUntil:       MustParseDate("2026-12-18"),
		Items:            []QuoteItem{{Ref: "1", Price: money(t, "300"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}}},
	}
	enquiry.Quotes = []Quote{inclusiveQuote, exclusiveQuote}

	exTax := compareOn(t, enquiry, "2026-12-10", nil)
	// 380 x 250 = 95,000 inclusive of 28% -> 95,000 / 1.28 = 74,218.75 before tax
	if got, want := columnFor(t, exTax, "Q-INC").Total, money(t, "74218.75"); got != want {
		t.Errorf("inclusive quote on an ex-tax basis = %s, want %s", got.Decimal(), want.Decimal())
	}
	if got, want := columnFor(t, exTax, "Q-EX").Total, money(t, "75000.00"); got != want {
		t.Errorf("exclusive quote on an ex-tax basis = %s, want %s", got.Decimal(), want.Decimal())
	}
	if exTax.Single.Dealers[0] != "Anand Building Materials" {
		t.Errorf("before tax the 380 inclusive quote is the cheaper one; the award went to %v", exTax.Single.Dealers)
	}
	if !strings.Contains(cellFor(t, exTax, "1", "Q-INC").Basis, "taken out") {
		t.Errorf("the cell should say the tax was taken out: %q", cellFor(t, exTax, "1", "Q-INC").Basis)
	}

	incTax := compareOn(t, enquiry, "2026-12-10", func(b *Basis) { b.TaxMode = TaxInclusive })
	if got, want := columnFor(t, incTax, "Q-INC").Total, money(t, "95000.00"); got != want {
		t.Errorf("inclusive quote on an inclusive basis = %s, want %s", got.Decimal(), want.Decimal())
	}
	// 300 x 250 = 75,000 + 28% = 96,000
	if got, want := columnFor(t, incTax, "Q-EX").Total, money(t, "96000.00"); got != want {
		t.Errorf("exclusive quote on an inclusive basis = %s, want %s", got.Decimal(), want.Decimal())
	}
	if incTax.Single.Dealers[0] != "Anand Building Materials" {
		t.Errorf("the ranking must not change with the basis here; award went to %v", incTax.Single.Dealers)
	}
}

func TestTaxInclusiveWithNoRateIsRefusedNotGuessed(t *testing.T) {
	enquiry := threeLineRFQ(t)
	enquiry.Lines = enquiry.Lines[:1]
	enquiry.Quotes = []Quote{{
		ID: "Q-1", DealerID: "D-1", Currency: INR,
		TaxBps: TaxNotStated, TaxIncluded: true, DeliveryIncluded: true,
		ValidUntil: MustParseDate("2026-12-18"),
		Items:      []QuoteItem{{Ref: "1", Price: money(t, "380"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}}},
	}}
	out := compareOn(t, enquiry, "2026-12-10", nil)
	column := columnFor(t, out, "Q-1")
	if column.Comparable || column.HaveTotal {
		t.Fatal("a tax-inclusive quote with no rate cannot be put on an ex-tax basis")
	}
	if len(out.Excluded) != 1 || !strings.Contains(out.Excluded[0].Reasons[0], "at what rate") {
		t.Errorf("the exclusion should name the missing rate: %+v", out.Excluded)
	}
	// On a tax-inclusive basis the same quote needs no rate at all.
	inc := compareOn(t, enquiry, "2026-12-10", func(b *Basis) { b.TaxMode = TaxInclusive })
	if !columnFor(t, inc, "Q-1").Comparable {
		t.Error("an inclusive quote compares fine on an inclusive basis without a stated rate")
	}
}

func TestTaxExclusiveWithNoRateIsRefusedOnAnInclusiveBasis(t *testing.T) {
	enquiry := threeLineRFQ(t)
	enquiry.Lines = enquiry.Lines[:1]
	enquiry.Quotes = []Quote{{
		ID: "Q-1", DealerID: "D-1", Currency: INR,
		TaxBps: TaxNotStated, TaxIncluded: false, DeliveryIncluded: true,
		ValidUntil: MustParseDate("2026-12-18"),
		Items:      []QuoteItem{{Ref: "1", Price: money(t, "300"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}}},
	}}
	out := compareOn(t, enquiry, "2026-12-10", func(b *Basis) { b.TaxMode = TaxInclusive })
	if columnFor(t, out, "Q-1").Comparable {
		t.Fatal("tax cannot be added at a rate nobody stated")
	}
}

// ------------------------------------------------------------------ validity

func TestValidityBoundaryOnTheExpiryDay(t *testing.T) {
	enquiry := threeLineRFQ(t)
	enquiry.Lines = enquiry.Lines[:1]
	quote := Quote{
		ID: "Q-1", DealerID: "D-1", Currency: INR, TaxBps: 1800, DeliveryIncluded: true,
		ValidFrom: MustParseDate("2026-12-08"), ValidUntil: MustParseDate("2026-12-15"),
		Items: []QuoteItem{{Ref: "1", Price: money(t, "380"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}}},
	}
	enquiry.Quotes = []Quote{quote}

	cases := []struct {
		asOf       string
		state      string
		comparable bool
		daysLeft   int
	}{
		{asOf: "2026-12-07", state: ValidityNotYet, comparable: false},
		{asOf: "2026-12-08", state: ValidityLive, comparable: true, daysLeft: 7},
		{asOf: "2026-12-14", state: ValidityLive, comparable: true, daysLeft: 1},
		{asOf: "2026-12-15", state: ValidityLive, comparable: true, daysLeft: 0}, // the expiry day itself
		{asOf: "2026-12-16", state: ValidityExpired, comparable: false},
		{asOf: "2027-01-15", state: ValidityExpired, comparable: false},
	}
	for _, c := range cases {
		out := compareOn(t, enquiry, c.asOf, nil)
		column := columnFor(t, out, "Q-1")
		if column.Validity != c.state {
			t.Errorf("as at %s the quote reads %q, want %q", c.asOf, column.Validity, c.state)
		}
		if column.Comparable != c.comparable {
			t.Errorf("as at %s comparable = %v, want %v", c.asOf, column.Comparable, c.comparable)
		}
		if c.comparable && column.DaysLeft != c.daysLeft {
			t.Errorf("as at %s days left = %d, want %d", c.asOf, column.DaysLeft, c.daysLeft)
		}
		if !c.comparable {
			if column.HaveTotal {
				t.Errorf("as at %s an offer that is not live still carries a total", c.asOf)
			}
			if len(out.Excluded) != 1 {
				t.Errorf("as at %s the quote should be listed as excluded, with its reason", c.asOf)
			}
			if out.Single.Possible {
				t.Errorf("as at %s an expired quote won the award", c.asOf)
			}
		}
	}
}

func TestExpiredQuoteReadsAsExpiredAndIsNamed(t *testing.T) {
	enquiry := threeLineRFQ(t)
	enquiry.Lines = enquiry.Lines[:1]
	enquiry.Quotes = []Quote{{
		ID: "Q-1", DealerID: "D-1", Currency: INR, TaxBps: 1800, DeliveryIncluded: true,
		ValidUntil: MustParseDate("2026-12-05"),
		Items:      []QuoteItem{{Ref: "1", Price: money(t, "350"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}}},
	}}
	out := compareOn(t, enquiry, "2026-12-10", nil)
	column := columnFor(t, out, "Q-1")
	if !strings.Contains(column.ValidityText, "EXPIRED") || !strings.Contains(column.ValidityText, "2026-12-05") {
		t.Errorf("an expired quote must read as expired and name the day: %q", column.ValidityText)
	}
	if !strings.Contains(column.ValidityText, "5 days ago") {
		t.Errorf("it should say how long ago: %q", column.ValidityText)
	}
}

func TestNoValidityDateIsNotTreatedAsLive(t *testing.T) {
	// Silence about validity is not a promise that the offer stands.
	enquiry := threeLineRFQ(t)
	enquiry.Lines = enquiry.Lines[:1]
	enquiry.Quotes = []Quote{{
		ID: "Q-1", DealerID: "D-1", Currency: INR, TaxBps: 1800, DeliveryIncluded: true,
		Items: []QuoteItem{{Ref: "1", Price: money(t, "350"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}}},
	}}
	out := compareOn(t, enquiry, "2026-12-10", nil)
	column := columnFor(t, out, "Q-1")
	if column.Validity != ValidityNotStated || column.Comparable {
		t.Fatalf("a quote with no validity read as %q, comparable %v", column.Validity, column.Comparable)
	}
	if out.Single.Possible {
		t.Error("a quote nobody can say is live must not win an award")
	}
}

// ----------------------------------------------------- missing and odd lines

func TestAMissingLineIsNotQuotedNotNought(t *testing.T) {
	enquiry := threeLineRFQ(t)
	partial := liveQuote(t, "Q-1", "D-1", "380", "62000", "450", "1500")
	partial.Items = partial.Items[:2] // nothing said about the tiles
	full := liveQuote(t, "Q-2", "D-2", "385", "63000", "455", "1500")
	enquiry.Quotes = []Quote{partial, full}

	out := compareOn(t, enquiry, "2026-12-10", nil)
	cell := cellFor(t, out, "3", "Q-1")
	if cell.Status != CellNotQuoted {
		t.Fatalf("the unanswered line reads %q", cell.Status)
	}
	if cell.HaveAmount || cell.Amount != 0 {
		t.Fatal("an unanswered line must carry no amount at all")
	}
	if !strings.Contains(cell.Reason, "not quoted") {
		t.Errorf("the cell should say why there is no figure: %q", cell.Reason)
	}
	column := columnFor(t, out, "Q-1")
	if column.Complete {
		t.Error("a dealer who left a line out has not priced the basket")
	}
	if len(column.MissingRefs) != 1 || column.MissingRefs[0] != "3" {
		t.Errorf("the missing line should be named: %v", column.MissingRefs)
	}
	if !strings.Contains(column.TotalCaveat, "only the lines they priced") {
		t.Errorf("their total needs its caveat: %q", column.TotalCaveat)
	}
	// They cannot win the whole basket, but they can still win a line.
	if out.Single.Dealers[0] != "Bharath Traders" {
		t.Errorf("the single-dealer award went to %v", out.Single.Dealers)
	}
	if out.Split.Picks[0].DealerName != "Anand Building Materials" {
		t.Errorf("the partial quote should still win line 1: %+v", out.Split.Picks[0])
	}
}

func TestADeclinedLineIsNotTheSameAsSilence(t *testing.T) {
	enquiry := threeLineRFQ(t)
	quote := liveQuote(t, "Q-1", "D-1", "380", "62000", "450", "1500")
	quote.Items[2] = QuoteItem{Ref: "3", Declined: true, Note: "we do not stock vitrified tile"}
	enquiry.Quotes = []Quote{quote}
	out := compareOn(t, enquiry, "2026-12-10", nil)
	cell := cellFor(t, out, "3", "Q-1")
	if cell.Status != CellDeclined || cell.HaveAmount {
		t.Fatalf("a declined line reads %q with amount %v", cell.Status, cell.HaveAmount)
	}
	if columnFor(t, out, "Q-1").LinesDeclined != 1 {
		t.Error("the declined line should be counted as declined")
	}
}

func TestAnUnreconcilableUnitIsRefusedNotConverted(t *testing.T) {
	enquiry := threeLineRFQ(t)
	quote := liveQuote(t, "Q-1", "D-1", "380", "62000", "450", "1500")
	quote.Items[1] = QuoteItem{Ref: "2", Price: money(t, "95"), Unit: "m"} // steel priced per metre
	enquiry.Quotes = []Quote{quote}
	out := compareOn(t, enquiry, "2026-12-10", nil)
	cell := cellFor(t, out, "2", "Q-1")
	if cell.Status != CellUnreconcilable || cell.HaveAmount {
		t.Fatalf("a rate per metre against a line in tonnes reads %q", cell.Status)
	}
	if !strings.Contains(cell.Reason, "measure different things") {
		t.Errorf("the reason should say why: %q", cell.Reason)
	}
	if columnFor(t, out, "Q-1").Complete {
		t.Error("a quote with a line that cannot be reconciled has not priced the basket")
	}
	// The line now has nobody on it, and that must be said out loud.
	for _, row := range out.Lines {
		if row.Ref == "2" && row.HaveBest {
			t.Error("line 2 should have no comparable price")
		}
	}
	if len(out.Warnings) == 0 || !strings.Contains(strings.Join(out.Warnings, " "), "Nobody has a comparable price for line 2") {
		t.Errorf("an empty line must warn: %v", out.Warnings)
	}
}

func TestADifferentPackSizeIsConvertedThroughWeight(t *testing.T) {
	enquiry := threeLineRFQ(t)
	enquiry.Lines = enquiry.Lines[:1] // 250 bags of 50 kg = 12,500 kg
	quote := Quote{
		ID: "Q-1", DealerID: "D-1", Currency: INR, TaxBps: 1800, DeliveryIncluded: true,
		ValidUntil: MustParseDate("2026-12-18"),
		Items:      []QuoteItem{{Ref: "1", Price: money(t, "320"), Unit: "bag", Pack: &Pack{Qty: qty(t, "43"), Unit: "kg"}}},
	}
	enquiry.Quotes = []Quote{quote}
	out := compareOn(t, enquiry, "2026-12-10", nil)
	cell := cellFor(t, out, "1", "Q-1")
	// 12,500 kg / 43 kg a bag = 290.697... bags x 320.00 = 93,023.2558... -> 93,023.26
	if got, want := cell.Amount, money(t, "93023.26"); got != want {
		t.Errorf("amount = %s, want %s", got.Decimal(), want.Decimal())
	}
	if cell.Assumption == "" || !strings.Contains(cell.Assumption, "43") {
		t.Errorf("the different bag size must be stated on the cell: %q", cell.Assumption)
	}
	if !strings.Contains(cell.Basis, "12500 kg") {
		t.Errorf("the cell should show what was converted: %q", cell.Basis)
	}
}

// -------------------------------------------------------------------- awards

func TestSplitAwardCanLoseToOneDealerOnceFreightCounts(t *testing.T) {
	enquiry := threeLineRFQ(t)
	// Anand: 95,000 + 124,000 + 45,000 = 264,000 goods, 1,500 freight
	// Bharath: 92,500 + 128,000 + 47,000 = 267,500 goods, 4,500 freight
	// best per line: 92,500 + 124,000 + 45,000 = 261,500 goods, but BOTH
	// dealers deliver: 1,500 + 4,500 = 6,000 freight -> 267,500
	// Anand alone: 264,000 + 1,500 = 265,500, which is 2,000 cheaper.
	enquiry.Quotes = []Quote{
		liveQuote(t, "Q-1", "D-1", "380", "62000", "450", "1500"),
		liveQuote(t, "Q-2", "D-2", "370", "64000", "470", "4500"),
	}
	out := compareOn(t, enquiry, "2026-12-10", nil)

	if got, want := out.Split.Goods, money(t, "261500.00"); got != want {
		t.Errorf("split goods = %s, want %s", got.Decimal(), want.Decimal())
	}
	if got, want := out.Split.Delivery, money(t, "6000.00"); got != want {
		t.Errorf("split freight = %s, want %s — each dealer charges their own", got.Decimal(), want.Decimal())
	}
	if got, want := out.Split.Total, money(t, "267500.00"); got != want {
		t.Errorf("split total = %s, want %s", got.Decimal(), want.Decimal())
	}
	if !out.Split.Possible || len(out.Split.Dealers) != 2 {
		t.Errorf("the split award should be possible across both dealers: %+v", out.Split.Dealers)
	}

	if got, want := out.Single.Total, money(t, "265500.00"); got != want {
		t.Errorf("single-dealer total = %s, want %s", got.Decimal(), want.Decimal())
	}
	if out.Single.Dealers[0] != "Anand Building Materials" {
		t.Errorf("single-dealer award = %v", out.Single.Dealers)
	}
	if out.Contrast.Cheaper != ShapeSingle {
		t.Errorf("once freight is counted one dealer wins; contrast says %q", out.Contrast.Cheaper)
	}
	if got, want := out.Contrast.Difference, money(t, "2000.00"); got != want {
		t.Errorf("difference = %s, want %s", got.Decimal(), want.Decimal())
	}
	if got, want := out.Contrast.GoodsGap, money(t, "2500.00"); got != want {
		t.Errorf("goods gap = %s, want %s", got.Decimal(), want.Decimal())
	}
	if got, want := out.Contrast.FreightGap, money(t, "4500.00"); got != want {
		t.Errorf("freight gap = %s, want %s", got.Decimal(), want.Decimal())
	}
	if !strings.Contains(out.Contrast.FreightNote, "freight") {
		t.Errorf("the contrast should say where the difference comes from: %q", out.Contrast.FreightNote)
	}
	// Both shapes must carry their assumptions, not a bare verdict.
	if len(out.Split.Assumptions) == 0 || len(out.Single.Assumptions) == 0 {
		t.Error("an award with no stated assumptions is a verdict, not a comparison")
	}
	if !strings.Contains(strings.Join(out.Split.Assumptions, " "), "charges it once") {
		t.Errorf("the split award must flag the repeated freight: %v", out.Split.Assumptions)
	}
}

func TestTwoDealersTyingOnTheTotal(t *testing.T) {
	enquiry := threeLineRFQ(t)
	enquiry.Quotes = []Quote{
		liveQuote(t, "Q-1", "D-1", "380", "62000", "450", "1500"),
		liveQuote(t, "Q-2", "D-2", "380", "62000", "450", "1500"),
	}
	out := compareOn(t, enquiry, "2026-12-10", nil)
	if len(out.Single.Ties) != 1 || out.Single.Ties[0] != "Bharath Traders" {
		t.Errorf("a dead heat must name both dealers, not pick one quietly: %+v", out.Single.Ties)
	}
	if out.Single.HaveRunnerU {
		t.Error("a tie is not a runner-up")
	}
	if !strings.Contains(strings.Join(out.Single.Assumptions, " "), "dead heat") {
		t.Errorf("the tie should be spelled out: %v", out.Single.Assumptions)
	}
	for _, row := range out.Lines {
		if row.Tied != 2 {
			t.Errorf("line %s: %d dealers marked best, want 2", row.Ref, row.Tied)
		}
	}
	if len(out.Split.Ties) != 3 {
		t.Errorf("every line is a dead heat; %d were reported", len(out.Split.Ties))
	}
}

func TestExGodownWithNoFreightFigureIsRefused(t *testing.T) {
	// The defect: an ex-godown quote with no freight looks cheapest on a
	// delivered comparison precisely because the freight is missing.
	enquiry := threeLineRFQ(t)
	cheap := liveQuote(t, "Q-1", "D-1", "360", "60000", "440", "0")
	cheap.DeliveryStated = false
	cheap.DeliveryCharge = 0
	enquiry.Quotes = []Quote{cheap, liveQuote(t, "Q-2", "D-2", "380", "62000", "450", "1500")}

	out := compareOn(t, enquiry, "2026-12-10", nil)
	column := columnFor(t, out, "Q-1")
	if column.Comparable || column.HaveTotal {
		t.Fatal("an ex-godown quote with no freight figure cannot be compared delivered")
	}
	if !strings.Contains(strings.Join(column.Reasons, " "), "no freight figure") {
		t.Errorf("the reason must name the missing freight: %v", column.Reasons)
	}
	if out.Single.Dealers[0] != "Bharath Traders" {
		t.Errorf("the award must go to the only comparable quote: %v", out.Single.Dealers)
	}
	// On an ex-godown basis the same quote is perfectly comparable.
	exWorks := compareOn(t, enquiry, "2026-12-10", func(b *Basis) { b.DeliveryMode = ExWorks })
	if !columnFor(t, exWorks, "Q-1").Comparable {
		t.Error("ex-godown against ex-godown is a fair comparison")
	}
	if got, want := columnFor(t, exWorks, "Q-1").Total, money(t, "254000.00"); got != want {
		t.Errorf("ex-godown total = %s, want %s", got.Decimal(), want.Decimal())
	}
	if !strings.Contains(strings.Join(exWorks.Warnings, " "), "no freight is in any of these figures") {
		t.Errorf("an ex-godown comparison must say freight is missing: %v", exWorks.Warnings)
	}
}

func TestDeliveredQuoteCannotBePutOnAnExGodownBasis(t *testing.T) {
	enquiry := threeLineRFQ(t)
	quote := liveQuote(t, "Q-1", "D-1", "380", "62000", "450", "0")
	quote.DeliveryIncluded = true
	enquiry.Quotes = []Quote{quote}
	out := compareOn(t, enquiry, "2026-12-10", func(b *Basis) { b.DeliveryMode = ExWorks })
	if columnFor(t, out, "Q-1").Comparable {
		t.Fatal("freight buried inside a delivered rate cannot be taken back out")
	}
}

func TestAnotherCurrencyIsRefusedNotConverted(t *testing.T) {
	enquiry := threeLineRFQ(t)
	peso := liveQuote(t, "Q-2", "D-2", "380", "62000", "450", "1500")
	peso.Currency = PHP
	enquiry.Quotes = []Quote{liveQuote(t, "Q-1", "D-1", "385", "63000", "455", "1500"), peso}
	out := compareOn(t, enquiry, "2026-12-10", nil)
	column := columnFor(t, out, "Q-2")
	if column.Comparable {
		t.Fatal("this tool holds no exchange rate and must not invent one")
	}
	if !strings.Contains(strings.Join(column.Reasons, " "), "no exchange rate") {
		t.Errorf("reasons: %v", column.Reasons)
	}
}

func TestEveryQuoteIsEitherComparedOrExplained(t *testing.T) {
	enquiry := threeLineRFQ(t)
	expired := liveQuote(t, "Q-1", "D-1", "380", "62000", "450", "1500")
	expired.ValidUntil = MustParseDate("2026-12-01")
	noRate := liveQuote(t, "Q-2", "D-2", "385", "63000", "455", "1500")
	noRate.TaxBps, noRate.TaxIncluded = TaxNotStated, true
	good := liveQuote(t, "Q-3", "D-3", "390", "64000", "460", "1500")
	enquiry.Quotes = []Quote{expired, noRate, good}

	out := compareOn(t, enquiry, "2026-12-10", nil)
	if out.QuotesTotal != 3 || out.QuotesComparable != 1 {
		t.Fatalf("%d quotes, %d comparable", out.QuotesTotal, out.QuotesComparable)
	}
	if len(out.Excluded) != 2 {
		t.Fatalf("both unusable quotes must be listed with reasons, got %d", len(out.Excluded))
	}
	for _, excluded := range out.Excluded {
		if len(excluded.Reasons) == 0 {
			t.Errorf("%s was excluded with no reason", excluded.DealerName)
		}
	}
	if !strings.Contains(strings.Join(out.Warnings, " "), "2 of 3 quotes are NOT in this comparison") {
		t.Errorf("warnings: %v", out.Warnings)
	}
}

func TestNoQuotesAtAllSaysSo(t *testing.T) {
	enquiry := threeLineRFQ(t)
	out := compareOn(t, enquiry, "2026-12-10", nil)
	if out.Single.Possible || out.Split.Possible {
		t.Fatal("an enquiry with no replies cannot have an award")
	}
	if !strings.Contains(strings.Join(out.Warnings, " "), "No quotes have been recorded") {
		t.Errorf("an empty comparison must say it is empty: %v", out.Warnings)
	}
	if out.Contrast.Have {
		t.Error("there is nothing to contrast")
	}
}

func TestDifferentTaxRatesAreFlagged(t *testing.T) {
	enquiry := threeLineRFQ(t)
	cement := liveQuote(t, "Q-1", "D-1", "380", "62000", "450", "1500")
	cement.TaxBps = 2800
	steel := liveQuote(t, "Q-2", "D-2", "385", "63000", "455", "1500")
	steel.TaxBps = 1800
	enquiry.Quotes = []Quote{cement, steel}
	out := compareOn(t, enquiry, "2026-12-10", nil)
	joined := strings.Join(out.Warnings, " ")
	if !strings.Contains(joined, "different tax rates") || !strings.Contains(joined, "18%") || !strings.Contains(joined, "28%") {
		t.Errorf("differing tax rates on an ex-tax comparison must be flagged: %v", out.Warnings)
	}
}

// ------------------------------------------------------------ payment terms

func TestCreditIsShownButNotPricedByDefault(t *testing.T) {
	enquiry := threeLineRFQ(t)
	cash := liveQuote(t, "Q-1", "D-1", "380", "62000", "450", "1500")
	credit := liveQuote(t, "Q-2", "D-2", "381", "62100", "451", "1500")
	credit.CreditDays = 45
	enquiry.Quotes = []Quote{cash, credit}

	plain := compareOn(t, enquiry, "2026-12-10", nil)
	if columnFor(t, plain, "Q-2").CreditAdj != 0 {
		t.Error("with no finance rate set, credit must not move the ranking")
	}
	if !strings.Contains(columnFor(t, plain, "Q-2").TermsText, "45 days") {
		t.Errorf("the terms still have to be shown: %q", columnFor(t, plain, "Q-2").TermsText)
	}
	if plain.Single.Dealers[0] != "Anand Building Materials" {
		t.Errorf("on price alone the cheaper quote wins: %v", plain.Single.Dealers)
	}

	// 12% a year over 45 days on 265,750.00 is 3,933.70...
	priced := compareOn(t, enquiry, "2026-12-10", func(b *Basis) { b.FinanceBps = 1200 })
	column := columnFor(t, priced, "Q-2")
	if column.CreditAdj >= 0 {
		t.Fatalf("credit should reduce the effective cost, got %s", column.CreditAdj.Decimal())
	}
	if got, want := column.Ranked, column.Total+column.CreditAdj; got != want {
		t.Errorf("ranked %s should be total plus the adjustment %s", got.Decimal(), want.Decimal())
	}
	if priced.Single.Dealers[0] != "Bharath Traders" {
		t.Errorf("priced at 12%% a year the 45-day quote wins: %v", priced.Single.Dealers)
	}
	if !strings.Contains(priced.BasisText, "credit priced at 12% a year") {
		t.Errorf("the basis must say credit is being priced: %q", priced.BasisText)
	}
}

// ----------------------------------------------------------------- rounding

func TestLineAmountsRoundHalfUpAndTotalsAreTheSumOfThem(t *testing.T) {
	enquiry := threeLineRFQ(t)
	enquiry.Lines = []Line{
		{Ref: "1", Item: "Sand", Qty: qty(t, "3"), Unit: "brass"},
		{Ref: "2", Item: "Aggregate", Qty: qty(t, "3"), Unit: "brass"},
	}
	// 3 brass = 8.4950...  cu m; at 2,350.00 a cu m that is 19,963.38... ->
	// each line rounds on its own and the total is the sum of the two.
	enquiry.Quotes = []Quote{{
		ID: "Q-1", DealerID: "D-1", Currency: INR, TaxBps: 500, DeliveryIncluded: true,
		ValidUntil: MustParseDate("2026-12-18"),
		Items: []QuoteItem{
			{Ref: "1", Price: money(t, "2350"), Unit: "m3"},
			{Ref: "2", Price: money(t, "2350"), Unit: "m3"},
		},
	}}
	out := compareOn(t, enquiry, "2026-12-10", nil)
	one := cellFor(t, out, "1", "Q-1").Amount
	two := cellFor(t, out, "2", "Q-1").Amount
	if one != two {
		t.Fatalf("the same arithmetic gave %s and %s", one.Decimal(), two.Decimal())
	}
	// 3 x 2.8316846592 x 2350 = 19,963.376847... -> 19,963.38
	if got, want := one, money(t, "19963.38"); got != want {
		t.Errorf("line amount = %s, want %s", got.Decimal(), want.Decimal())
	}
	if got, want := columnFor(t, out, "Q-1").Goods, one+two; got != want {
		t.Errorf("the total %s is not the sum of the rounded lines %s", got.Decimal(), want.Decimal())
	}
}
