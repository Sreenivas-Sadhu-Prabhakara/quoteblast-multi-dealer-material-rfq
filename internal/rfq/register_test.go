package rfq

import (
	"strings"
	"testing"
)

func seeded(t *testing.T) *Register {
	t.Helper()
	r := New()
	for _, dealer := range []Dealer{
		{Name: "Anand Building Materials", Phone: "+91 90000 00001", Place: "Hubballi"},
		{Name: "Bharath Traders", Phone: "9000000002", Place: "Dharwad"},
	} {
		if _, err := r.PutDealer(dealer); err != nil {
			t.Fatalf("PutDealer: %v", err)
		}
	}
	enquiry, err := r.PutRFQ(RFQ{
		Title: "Slab stage", Site: "Vidyanagar", Currency: INR,
		Lines: []Line{
			{Ref: "1", Item: "OPC 53 cement", Qty: qty(t, "250"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}},
			{Ref: "2", Item: "TMT 12 mm", Qty: qty(t, "2"), Unit: "t"},
		},
	})
	if err != nil {
		t.Fatalf("PutRFQ: %v", err)
	}
	if enquiry.ID != "RFQ-0001" {
		t.Fatalf("first enquiry got id %q", enquiry.ID)
	}
	return r
}

func TestIDsAreTakenFromWhatIsAlreadyThere(t *testing.T) {
	r := seeded(t)
	second, err := r.PutRFQ(RFQ{Title: "Plaster stage", Currency: INR,
		Lines: []Line{{Ref: "1", Item: "Sand", Qty: qty(t, "3"), Unit: "brass"}}})
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != "RFQ-0002" {
		t.Errorf("second enquiry got %q", second.ID)
	}
	if r.Dealers[0].ID == r.Dealers[1].ID {
		t.Error("two dealers share an id")
	}
}

func TestAnInviteIsPreparedAndNeverSendsItself(t *testing.T) {
	r := seeded(t)
	dealer := r.Dealers[0]
	if _, err := r.SetInvite("RFQ-0001", dealer.ID, StatePrepared, "whatsapp", Date{}, ""); err != nil {
		t.Fatal(err)
	}
	prepared, err := r.Prepared("RFQ-0001")
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared) != 1 {
		t.Fatalf("%d messages prepared", len(prepared))
	}
	if prepared[0].State != StatePrepared || !strings.Contains(prepared[0].StateNote, "NOT sent") {
		t.Errorf("a prepared message reads as %q / %q", prepared[0].State, prepared[0].StateNote)
	}
	if !strings.HasPrefix(prepared[0].WhatsApp, "https://wa.me/919000000001?text=") {
		t.Errorf("whatsapp link = %q", prepared[0].WhatsApp)
	}
	if !strings.Contains(prepared[0].Message, "ENQUIRY RFQ-0001") {
		t.Error("the message should carry the enquiry id")
	}

	if _, err := r.SetInvite("RFQ-0001", dealer.ID, StateSent, "whatsapp", MustParseDate("2026-12-08"), ""); err != nil {
		t.Fatal(err)
	}
	prepared, _ = r.Prepared("RFQ-0001")
	if prepared[0].State != StateSent || !strings.Contains(prepared[0].StateNote, "did not send it") {
		t.Errorf("marked sent reads as %q / %q", prepared[0].State, prepared[0].StateNote)
	}

	// "Replied" cannot be asserted; it has to be earned by a quote.
	if _, err := r.SetInvite("RFQ-0001", dealer.ID, StateReplied, "", Date{}, ""); err == nil {
		t.Error("replied must not be settable by hand")
	}
	if _, err := r.SetInvite("RFQ-0001", dealer.ID, "posted", "", Date{}, ""); err == nil {
		t.Error("an unknown state must be refused")
	}
	if _, err := r.SetInvite("RFQ-0001", dealer.ID, StateSent, "carrier pigeon", Date{}, ""); err == nil {
		t.Error("an unknown channel must be refused")
	}
}

func TestRepliedIsDerivedFromAQuoteExisting(t *testing.T) {
	r := seeded(t)
	dealer := r.Dealers[0]
	if _, err := r.SetInvite("RFQ-0001", dealer.ID, StateSent, "whatsapp", Date{}, ""); err != nil {
		t.Fatal(err)
	}
	quote := Quote{
		DealerID: dealer.ID, Currency: INR, TaxBps: 1800, DeliveryIncluded: true,
		ValidUntil: MustParseDate("2026-12-20"),
		Items: []QuoteItem{
			{Ref: "1", Price: money(t, "380"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}},
			{Ref: "2", Price: money(t, "62000"), Unit: "t"},
		},
	}
	saved, err := r.PutQuote("RFQ-0001", quote)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID != "Q-0001" {
		t.Errorf("quote id %q", saved.ID)
	}
	if saved.RecordedAt.IsZero() {
		t.Error("the tool should record when it wrote the quote down")
	}
	prepared, _ := r.Prepared("RFQ-0001")
	if prepared[0].State != StateReplied {
		t.Errorf("with a quote recorded the dealer reads as %q", prepared[0].State)
	}
	if err := r.RemoveQuote("RFQ-0001", saved.ID); err != nil {
		t.Fatal(err)
	}
	prepared, _ = r.Prepared("RFQ-0001")
	if prepared[0].State == StateReplied {
		t.Error("with the quote deleted the dealer must stop reading as replied")
	}
}

func TestAQuoteIsRefusedWhenItDoesNotFitTheEnquiry(t *testing.T) {
	r := seeded(t)
	dealer := r.Dealers[0]
	bad := []struct {
		name  string
		quote Quote
	}{
		{name: "a dealer who is not on the list", quote: Quote{DealerID: "D-9999", Currency: INR,
			Items: []QuoteItem{{Ref: "1", Price: money(t, "380"), Unit: "bag"}}}},
		{name: "a line the enquiry does not have", quote: Quote{DealerID: dealer.ID, Currency: INR,
			Items: []QuoteItem{{Ref: "9", Price: money(t, "380"), Unit: "bag"}}}},
		{name: "no lines at all", quote: Quote{DealerID: dealer.ID, Currency: INR, Items: []QuoteItem{}}},
		{name: "a rate of nought", quote: Quote{DealerID: dealer.ID, Currency: INR,
			Items: []QuoteItem{{Ref: "1", Price: 0, Unit: "bag"}}}},
		{name: "the same line twice", quote: Quote{DealerID: dealer.ID, Currency: INR, Items: []QuoteItem{
			{Ref: "1", Price: money(t, "380"), Unit: "bag"}, {Ref: "1", Price: money(t, "375"), Unit: "bag"}}}},
		{name: "validity that ends before it starts", quote: Quote{DealerID: dealer.ID, Currency: INR,
			ValidFrom: MustParseDate("2026-12-20"), ValidUntil: MustParseDate("2026-12-10"),
			Items: []QuoteItem{{Ref: "1", Price: money(t, "380"), Unit: "bag"}}}},
	}
	for _, c := range bad {
		if _, err := r.PutQuote("RFQ-0001", c.quote); err == nil {
			t.Errorf("%s should have been refused", c.name)
		}
	}
}

func TestADealerWithQuotesCannotBeDeletedQuietly(t *testing.T) {
	r := seeded(t)
	dealer := r.Dealers[0]
	if _, err := r.PutQuote("RFQ-0001", Quote{
		DealerID: dealer.ID, Currency: INR, TaxBps: 1800, DeliveryIncluded: true,
		ValidUntil: MustParseDate("2026-12-20"),
		Items:      []QuoteItem{{Ref: "1", Price: money(t, "380"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}}},
	}); err != nil {
		t.Fatal(err)
	}
	err := r.RemoveDealer(dealer.ID)
	if err == nil {
		t.Fatal("removing a dealer with live quotes would leave a nameless column")
	}
	if !strings.Contains(err.Error(), "RFQ-0001") {
		t.Errorf("the refusal should name the enquiry: %v", err)
	}
	// The other dealer, with nothing recorded, goes without complaint.
	if err := r.RemoveDealer(r.Dealers[1].ID); err != nil {
		t.Errorf("removing an unused dealer: %v", err)
	}
}

func TestEditingAnEnquiryKeepsTheRepliesAlreadyIn(t *testing.T) {
	r := seeded(t)
	dealer := r.Dealers[0]
	if _, err := r.PutQuote("RFQ-0001", Quote{
		DealerID: dealer.ID, Currency: INR, TaxBps: 1800, DeliveryIncluded: true,
		ValidUntil: MustParseDate("2026-12-20"),
		Items:      []QuoteItem{{Ref: "1", Price: money(t, "380"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}}},
	}); err != nil {
		t.Fatal(err)
	}
	enquiry, _ := r.RFQ("RFQ-0001")
	enquiry.Title = "Slab stage, revised"
	if _, err := r.PutRFQ(enquiry); err != nil {
		t.Fatal(err)
	}
	after, _ := r.RFQ("RFQ-0001")
	if after.Title != "Slab stage, revised" || len(after.Quotes) != 1 {
		t.Errorf("after editing: %q with %d quotes", after.Title, len(after.Quotes))
	}
}

func TestBoardPutsTheRunningOutFirst(t *testing.T) {
	r := seeded(t)
	dealer := r.Dealers[0]
	second, _ := r.PutRFQ(RFQ{Title: "Plaster", Currency: INR,
		Lines: []Line{{Ref: "1", Item: "Sand", Qty: qty(t, "3"), Unit: "brass"}}})
	third, _ := r.PutRFQ(RFQ{Title: "Nothing asked yet", Currency: INR,
		Lines: []Line{{Ref: "1", Item: "Paint", Qty: qty(t, "20"), Unit: "l"}}})

	// one quote with a week left, one running out today, one expired
	if _, err := r.PutQuote("RFQ-0001", Quote{DealerID: dealer.ID, Currency: INR, TaxBps: 1800,
		DeliveryIncluded: true, ValidUntil: MustParseDate("2026-12-20"),
		Items: []QuoteItem{{Ref: "1", Price: money(t, "380"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutQuote(second.ID, Quote{DealerID: dealer.ID, Currency: INR, TaxBps: 1800,
		DeliveryIncluded: true, ValidUntil: MustParseDate("2026-12-10"),
		Items: []QuoteItem{{Ref: "1", Price: money(t, "4500"), Unit: "brass"}}}); err != nil {
		t.Fatal(err)
	}

	board := r.Board(MustParseDate("2026-12-10"))
	if len(board) != 3 {
		t.Fatalf("%d rows", len(board))
	}
	if board[0].RFQID != second.ID || board[0].Urgency != "today" {
		t.Errorf("the quote running out today should be first: %+v", board[0])
	}
	if !strings.Contains(board[0].Note, "runs out TODAY") {
		t.Errorf("note = %q", board[0].Note)
	}
	if board[1].RFQID != "RFQ-0001" || board[1].Urgency != "ok" {
		t.Errorf("row 2 = %+v", board[1])
	}
	if board[2].RFQID != third.ID || board[2].Urgency != "empty" {
		t.Errorf("row 3 = %+v", board[2])
	}

	// A week later every quote has gone stale, and that must read loudly.
	later := r.Board(MustParseDate("2026-12-25"))
	for _, row := range later {
		if row.Quotes > 0 {
			if row.Urgency != "stale" || !strings.Contains(row.Note, "NOT ONE of them is live") {
				t.Errorf("%s reads %q / %q", row.RFQID, row.Urgency, row.Note)
			}
		}
	}
}

func TestSettingsRefuseNonsense(t *testing.T) {
	r := New()
	r.Settings.Currency = "USD"
	if err := r.Settings.Validate(); err == nil {
		t.Error("an unknown currency must be refused")
	}
	r.Settings = DefaultSettings()
	r.Settings.TaxMode = "net of everything"
	if err := r.Settings.Validate(); err == nil {
		t.Error("an unknown tax basis must be refused")
	}
	r.Settings = DefaultSettings()
	r.Settings.DialCode = "+91 "
	if err := r.Settings.Validate(); err != nil {
		t.Fatal(err)
	}
	if r.Settings.DialCode != "91" {
		t.Errorf("the dialling code should be kept as digits: %q", r.Settings.DialCode)
	}
}

func TestNormaliseFillsAnOlderFile(t *testing.T) {
	r := &Register{RFQs: []RFQ{{ID: "RFQ-0001", Title: "x", Lines: nil, Invites: nil, Quotes: nil}}}
	r.Normalise()
	if r.Dealers == nil || r.RFQs[0].Lines == nil || r.RFQs[0].Invites == nil || r.RFQs[0].Quotes == nil {
		t.Error("a hand-edited file with missing lists should load with empty ones")
	}
	if !r.RFQs[0].Currency.Valid() {
		t.Error("an enquiry with no currency should take the register's")
	}
}
