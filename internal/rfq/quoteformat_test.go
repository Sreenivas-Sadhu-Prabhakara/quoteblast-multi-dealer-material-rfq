package rfq

import (
	"strings"
	"testing"
)

func parseRFQ(t *testing.T) RFQ {
	t.Helper()
	return RFQ{
		ID: "RFQ-0001", Title: "Slab stage", Currency: INR,
		Lines: []Line{
			{Ref: "1", Item: "OPC 53 cement", Qty: qty(t, "250"), Unit: "bag", Pack: &Pack{Qty: qty(t, "50"), Unit: "kg"}},
			{Ref: "2", Item: "TMT 12 mm", Qty: qty(t, "2"), Unit: "t"},
			{Ref: "3", Item: "Floor tile", Qty: qty(t, "100"), Unit: "m2"},
		},
	}
}

func TestParseReplyReadsAWholeBlock(t *testing.T) {
	enquiry := parseRFQ(t)
	text := `QBQ1
rfq: RFQ-0001
dealer: Anand Building Materials
currency: INR
tax: 18% extra
delivery: extra 1500
terms: 30 days
valid: 2026-12-08 to 2026-12-18
1: 380 per bag of 50 kg
2: 62000 per MT
3: 450 per sqm
note: rates firm for a week only
`
	got, err := ParseReply(enquiry, text)
	if err != nil {
		t.Fatalf("ParseReply: %v", err)
	}
	quote := got.Quote
	if !got.HadFormat || got.RFQID != "RFQ-0001" || got.Dealer != "Anand Building Materials" {
		t.Errorf("header read as %+v", got)
	}
	if quote.TaxBps != 1800 || quote.TaxIncluded {
		t.Errorf("tax read as %d, included %v", quote.TaxBps, quote.TaxIncluded)
	}
	if quote.DeliveryIncluded || !quote.DeliveryStated || quote.DeliveryCharge != money(t, "1500") {
		t.Errorf("delivery read as included=%v stated=%v charge=%s", quote.DeliveryIncluded, quote.DeliveryStated, quote.DeliveryCharge.Decimal())
	}
	if quote.CreditDays != 30 {
		t.Errorf("terms read as %d days", quote.CreditDays)
	}
	if quote.ValidFrom != MustParseDate("2026-12-08") || quote.ValidUntil != MustParseDate("2026-12-18") {
		t.Errorf("validity read as %s to %s", quote.ValidFrom, quote.ValidUntil)
	}
	if len(quote.Items) != 3 {
		t.Fatalf("%d rates read", len(quote.Items))
	}
	if quote.Items[0].Price != money(t, "380") || quote.Items[0].Unit != "bag" || quote.Items[0].Pack.Qty != qty(t, "50") {
		t.Errorf("line 1 read as %+v", quote.Items[0])
	}
	if quote.Items[1].Unit != "t" {
		t.Errorf("per MT should read as tonnes, got %q", quote.Items[1].Unit)
	}
	if quote.Items[2].Unit != "m2" {
		t.Errorf("per sqm should read as square metres, got %q", quote.Items[2].Unit)
	}
	if quote.Note != "rates firm for a week only" {
		t.Errorf("note read as %q", quote.Note)
	}
	if len(got.Warnings) != 0 {
		t.Errorf("a complete reply should warn about nothing: %v", got.Warnings)
	}
}

func TestParseReplyFailsLoudly(t *testing.T) {
	enquiry := parseRFQ(t)
	cases := []struct {
		name    string
		text    string
		wantErr string
	}{
		{
			name:    "not a reply block at all",
			text:    "Sir rates as follows cement 380 steel 62000 thanks",
			wantErr: "does not look like a QBQ1 reply block",
		},
		{
			name:    "a line this enquiry does not have",
			text:    "QBQ1\n1: 380 per bag of 50 kg\n9: 200 per nos\n",
			wantErr: "no line \"9\"",
		},
		{
			name:    "the wrong enquiry pasted",
			text:    "QBQ1\nrfq: RFQ-0007\n1: 380 per bag of 50 kg\n",
			wantErr: "answers enquiry RFQ-0007",
		},
		{
			name:    "a rate that is not a number",
			text:    "QBQ1\n1: three eighty per bag\n",
			wantErr: "is not an amount",
		},
		{
			name:    "a unit nobody knows",
			text:    "QBQ1\n1: 380 per furlong\n",
			wantErr: "not a unit this tool knows",
		},
		{
			name:    "a rate of nought",
			text:    "QBQ1\n1: 0 per bag of 50 kg\n",
			wantErr: "never nought",
		},
		{
			name:    "a tax rate that is not a rate",
			text:    "QBQ1\ntax: as applicable\n1: 380 per bag of 50 kg\n",
			wantErr: "is not a tax rate",
		},
		{
			name:    "a validity nobody can read",
			text:    "QBQ1\nvalid: next week sometime\n1: 380 per bag of 50 kg\n",
			wantErr: "is not a validity",
		},
		{
			name:    "a block with no rates in it",
			text:    "QBQ1\ntax: 18% extra\nterms: 30 days\n",
			wantErr: "no rates in it",
		},
		{
			name:    "a pack size that is not a size",
			text:    "QBQ1\n1: 380 per bag of fifty\n",
			wantErr: "does not say what one bag holds",
		},
		{
			name:    "nothing at all",
			text:    "   \n\n",
			wantErr: "nothing here to read",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseReply(enquiry, c.text)
			if err == nil {
				t.Fatalf("wanted an error containing %q; read %d rates", c.wantErr, len(got.Quote.Items))
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("error %q does not contain %q", err, c.wantErr)
			}
		})
	}
}

func TestParseReplyWarnsAboutWhatIsMissing(t *testing.T) {
	enquiry := parseRFQ(t)
	got, err := ParseReply(enquiry, "QBQ1\n1: 380 per bag of 50 kg\n")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(got.Warnings, " ")
	for _, want := range []string{"lines 2, 3", "NOT QUOTED", "no validity date", "nothing about tax", "whether delivery is included"} {
		if !strings.Contains(joined, want) {
			t.Errorf("warnings do not mention %q: %v", want, got.Warnings)
		}
	}
}

func TestParseReplyReadsADeclinedLine(t *testing.T) {
	enquiry := parseRFQ(t)
	for _, text := range []string{"no", "-", "NIL", "cannot supply", "out of stock"} {
		got, err := ParseReply(enquiry, "QBQ1\n1: "+text+"\n")
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if len(got.Quote.Items) != 1 || !got.Quote.Items[0].Declined {
			t.Errorf("%q did not read as a declined line: %+v", text, got.Quote.Items)
		}
		if got.Quote.Items[0].Price != 0 {
			t.Errorf("%q: a declined line carries no rate", text)
		}
	}
}

func TestParseReplyTakesYourUnitWhenTheDealerGivesNoneAndSaysSo(t *testing.T) {
	enquiry := parseRFQ(t)
	got, err := ParseReply(enquiry, "QBQ1\n2: 62000\n")
	if err != nil {
		t.Fatal(err)
	}
	if got.Quote.Items[0].Unit != "t" {
		t.Errorf("unit read as %q", got.Quote.Items[0].Unit)
	}
	if !strings.Contains(strings.Join(got.Warnings, " "), "no unit") {
		t.Errorf("taking the unit as read must be said out loud: %v", got.Warnings)
	}
	if !strings.Contains(got.Quote.Items[0].Note, "unit not stated") {
		t.Errorf("and recorded on the line: %q", got.Quote.Items[0].Note)
	}
}

func TestParseTaxForms(t *testing.T) {
	cases := []struct {
		raw      string
		bps      int
		included bool
	}{
		{raw: "18% extra", bps: 1800},
		{raw: "18 % extra", bps: 1800},
		{raw: "GST 18% extra", bps: 1800},
		{raw: "18% included", bps: 1800, included: true},
		{raw: "incl 12% VAT", bps: 1200, included: true},
		{raw: "all in 5%", bps: 500, included: true},
		{raw: "28", bps: 2800},
		{raw: "none", bps: 0},
		{raw: "not stated", bps: TaxNotStated},
		{raw: "inclusive", bps: TaxNotStated, included: true},
	}
	for _, c := range cases {
		bps, included, err := parseTax(c.raw)
		if err != nil {
			t.Errorf("parseTax(%q): %v", c.raw, err)
			continue
		}
		if bps != c.bps || included != c.included {
			t.Errorf("parseTax(%q) = %d, %v; want %d, %v", c.raw, bps, included, c.bps, c.included)
		}
	}
}

func TestParseDeliveryForms(t *testing.T) {
	cases := []struct {
		raw      string
		included bool
		stated   bool
		charge   string
	}{
		{raw: "included", included: true},
		{raw: "delivered to site", included: true},
		{raw: "free", included: true},
		{raw: "extra 1500", stated: true, charge: "1500"},
		{raw: "ex-godown 2,500", stated: true, charge: "2500"},
		{raw: "freight extra Rs 800 per load", stated: true, charge: "800"},
		{raw: "extra", stated: false},
		{raw: "ex-godown", stated: false},
	}
	for _, c := range cases {
		included, stated, charge, err := parseDelivery(c.raw)
		if err != nil {
			t.Errorf("parseDelivery(%q): %v", c.raw, err)
			continue
		}
		want := Minor(0)
		if c.charge != "" {
			want = money(t, c.charge)
		}
		if included != c.included || stated != c.stated || charge != want {
			t.Errorf("parseDelivery(%q) = %v, %v, %s; want %v, %v, %s",
				c.raw, included, stated, charge.Decimal(), c.included, c.stated, want.Decimal())
		}
	}
}

func TestParseValidityForms(t *testing.T) {
	received := MustParseDate("2026-12-08")
	cases := []struct {
		raw         string
		from, until string
		bad         bool
	}{
		{raw: "2026-12-08 to 2026-12-18", from: "2026-12-08", until: "2026-12-18"},
		{raw: "until 2026-12-18", until: "2026-12-18"},
		{raw: "2026-12-18", until: "2026-12-18"},
		{raw: "7 days", from: "2026-12-08", until: "2026-12-15"},
		{raw: "2026-12-18 to 2026-12-08", bad: true},
		{raw: "2026-02-30", bad: true},
		{raw: "soon", bad: true},
	}
	for _, c := range cases {
		from, until, err := parseValidity(c.raw, received)
		if c.bad {
			if err == nil {
				t.Errorf("parseValidity(%q) should have failed", c.raw)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseValidity(%q): %v", c.raw, err)
			continue
		}
		if from.String() != c.from && !(c.from == "" && from.Zero()) {
			t.Errorf("parseValidity(%q) from = %s, want %q", c.raw, from, c.from)
		}
		if until.String() != c.until {
			t.Errorf("parseValidity(%q) until = %s, want %q", c.raw, until, c.until)
		}
	}
}

func TestTemplateAndMessageRoundTrip(t *testing.T) {
	// The block the tool writes must be a block the tool can read, once the
	// dealer has replaced the placeholders with figures.
	enquiry := parseRFQ(t)
	template := ReplyTemplate(enquiry)
	if !strings.HasPrefix(template, FormatTag+"\n") {
		t.Fatalf("the template must start with the version tag: %q", template[:20])
	}
	filled := template
	for _, pair := range [][2]string{
		{"<your firm's name>", "Anand Building Materials"},
		{"<e.g. 18% extra, or 18% included>", "18% extra"},
		{"<included, or extra 1500, or ex-godown>", "included"},
		{"<e.g. advance, or 30 days>", "30 days"},
		{"<e.g. until 2026-12-20, or 7 days>", "until 2026-12-20"},
		{"<anything else>", "subject to stock"},
	} {
		filled = strings.ReplaceAll(filled, pair[0], pair[1])
	}
	filled = strings.ReplaceAll(filled, "<rate>", "380")
	got, err := ParseReply(enquiry, filled)
	if err != nil {
		t.Fatalf("the tool could not read its own filled-in template: %v\n%s", err, filled)
	}
	if len(got.Quote.Items) != 3 {
		t.Fatalf("%d of 3 rates read back", len(got.Quote.Items))
	}
	if got.Quote.Items[0].Unit != "bag" || got.Quote.Items[0].Pack.Qty != qty(t, "50") {
		t.Errorf("line 1 read back as %+v", got.Quote.Items[0])
	}
	if got.Quote.Items[2].Unit != "m2" {
		t.Errorf("line 3 read back as %+v", got.Quote.Items[2])
	}
	if !got.Quote.DeliveryIncluded || got.Quote.CreditDays != 30 || got.Quote.ValidUntil != MustParseDate("2026-12-20") {
		t.Errorf("header read back as %+v", got.Quote)
	}

	message := RFQMessage(enquiry, "Sadhu Constructions", "Anand Building Materials")
	for _, want := range []string{"ENQUIRY RFQ-0001", "OPC 53 cement", "250 bag of 50 kg", FormatTag, "Sadhu Constructions", "cannot be compared"} {
		if !strings.Contains(message, want) {
			t.Errorf("the enquiry message does not mention %q", want)
		}
	}
}

func TestWhatsAppLink(t *testing.T) {
	link, note := WhatsAppLink("+91 90000 00001", "91", "hello")
	if link != "https://wa.me/919000000001?text=hello" {
		t.Errorf("link = %q", link)
	}
	if note != "" {
		t.Errorf("a number already in international form needs no note: %q", note)
	}

	link, note = WhatsAppLink("9000000001", "91", "hello")
	if link != "https://wa.me/919000000001?text=hello" {
		t.Errorf("local number link = %q", link)
	}
	if !strings.Contains(note, "91 was put in front") {
		t.Errorf("adding a dialling code must be stated: %q", note)
	}

	link, note = WhatsAppLink("09171234567", "63", "hello")
	if link != "https://wa.me/639171234567?text=hello" {
		t.Errorf("Philippine number link = %q", link)
	}
	if note == "" {
		t.Error("the trunk zero was dropped and a code added; say so")
	}

	if link, note = WhatsAppLink("", "91", "hello"); link != "" || note == "" {
		t.Errorf("no number should give no link and a reason: %q, %q", link, note)
	}
	if link, note = WhatsAppLink("12", "91", "hello"); link != "" || note == "" {
		t.Errorf("a number too short to be one should give no link: %q, %q", link, note)
	}
	if link, note = WhatsAppLink("9000000001", "", "hello"); link != "" || !strings.Contains(note, "no dialling code is set") {
		t.Errorf("without a dialling code there is no link to build: %q, %q", link, note)
	}

	// The message has to survive the URL, spaces, newlines, ampersands and all.
	link, _ = WhatsAppLink("+919000000001", "91", "1: 380 & 2: 62000\nvalid: until 2026-12-20")
	if strings.Contains(link, "\n") || !strings.Contains(link, "%26") {
		t.Errorf("the message was not escaped into the link: %q", link)
	}
}

func TestSMSAndMailLinks(t *testing.T) {
	if got := SMSLink("+91 90000 00001", "hello there"); got != "sms:+919000000001?&body=hello+there" {
		t.Errorf("sms link = %q", got)
	}
	if got := SMSLink("", "hello"); got != "" {
		t.Errorf("no number, no link: %q", got)
	}
	if got := MailLink("dealer@example.com", "Enquiry", "body"); !strings.HasPrefix(got, "mailto:dealer@example.com?subject=Enquiry") {
		t.Errorf("mail link = %q", got)
	}
	if got := MailLink("not an address", "Enquiry", "body"); got != "" {
		t.Errorf("a string with no @ is not an address: %q", got)
	}
}

func TestStateNoteNeverClaimsTheToolSent(t *testing.T) {
	if !strings.Contains(StateNote(StatePrepared), "NOT sent") {
		t.Errorf("prepared: %q", StateNote(StatePrepared))
	}
	if !strings.Contains(StateNote(StateSent), "This tool did not send it") {
		t.Errorf("sent: %q", StateNote(StateSent))
	}
	if !strings.Contains(StateNote(StateReplied), "somebody entered it") {
		t.Errorf("replied: %q", StateNote(StateReplied))
	}
}
