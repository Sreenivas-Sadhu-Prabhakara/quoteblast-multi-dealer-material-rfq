package rfq

import (
	"fmt"
	"strings"
	"time"
)

// TaxNotStated is the tax rate of a quote that did not state one. It is not
// zero, because zero is a rate — a dealer who says "no tax" has told you
// something, and a dealer who said nothing has not.
const TaxNotStated = -1

// Invite states. A message this tool prepared is "prepared" and nothing else
// until the contractor says they sent it: the tool makes no outbound call of
// any kind and never marks its own work as delivered. "Replied" is not stored
// at all — it is derived from a quote actually existing against the dealer, so
// nothing can read as replied with no quote behind it.
const (
	StatePrepared = "prepared"
	StateSent     = "sent"
	StateDeclined = "declined"
	StateReplied  = "replied" // derived, never stored
)

// Channels an RFQ can go out by. Each is something the contractor does on their
// own phone or in their own hand; none of them is something this tool performs.
var Channels = []string{"whatsapp", "sms", "email", "phone", "handed over"}

// Quote sources. Where the figures in front of you came from matters: a reply
// the dealer typed is not the same evidence as a price somebody read out over
// the phone, and the comparison says which is which.
var Sources = []string{"pasted reply", "phone", "typed from paper"}

// Line is one material on the enquiry.
type Line struct {
	Ref  string `json:"ref"`  // the short code the dealer quotes against: 1, 2, 3
	Item string `json:"item"` // "OPC 53 grade cement"
	Spec string `json:"spec"` // grade, brand, size — whatever the dealer must match
	Qty  Qty    `json:"qty"`
	Unit string `json:"unit"`
	Pack *Pack  `json:"pack,omitempty"` // what one bag/box/bundle holds, if Unit is a pack
}

// Measure is the line as something the units engine can reconcile.
func (l Line) Measure() Measure { return Measure{Qty: l.Qty, Unit: l.Unit, Pack: l.Pack} }

// Describe renders the quantity for the screen with its unit always attached.
func (l Line) Describe() string {
	out := l.Qty.Decimal() + " " + l.Unit
	if size := l.Pack.Describe(); size != "" {
		out += " of " + size
	}
	return out
}

// Validate checks a line before it goes on an RFQ.
func (l *Line) Validate() error {
	l.Ref = strings.TrimSpace(l.Ref)
	l.Item = strings.TrimSpace(l.Item)
	l.Spec = strings.TrimSpace(l.Spec)
	if l.Ref == "" {
		return fmt.Errorf("every line needs a reference the dealer can quote against")
	}
	if strings.ContainsAny(l.Ref, ":\n\r") {
		return fmt.Errorf("a line reference cannot contain a colon or a line break: %q", l.Ref)
	}
	if l.Item == "" {
		return fmt.Errorf("line %s has no material named", l.Ref)
	}
	if l.Qty <= 0 {
		return fmt.Errorf("line %s has no quantity", l.Ref)
	}
	unit, err := ParseUnit(l.Unit)
	if err != nil {
		return fmt.Errorf("line %s: %w", l.Ref, err)
	}
	l.Unit = unit.Code
	if l.Pack != nil {
		if l.Pack.Qty == 0 {
			l.Pack = nil
		} else {
			packUnit, err := ParseUnit(l.Pack.Unit)
			if err != nil {
				return fmt.Errorf("line %s pack size: %w", l.Ref, err)
			}
			if packUnit.Pack {
				return fmt.Errorf("line %s: a pack size cannot be a %s — say how many kg, litres, metres or pieces one %s holds",
					l.Ref, packUnit.Code, unit.Code)
			}
			if l.Pack.Qty < 0 {
				return fmt.Errorf("line %s: a pack cannot hold a negative quantity", l.Ref)
			}
			l.Pack.Unit = packUnit.Code
			if !unit.Pack {
				return fmt.Errorf("line %s is in %s, which is already a measurement: a pack size belongs on a line quoted per bag, box, bundle or trip",
					l.Ref, unit.Code)
			}
		}
	}
	return nil
}

// Dealer is a supplier the contractor sends enquiries to.
//
// The name, the phone number and the address of somebody's suppliers are
// personal data about the people who work there. They are held in the local
// data file and nowhere else: no account, no directory, no outbound call, and
// never in a log line or an exported file name.
type Dealer struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
	Email string `json:"email"`
	Place string `json:"place"`
	Deals string `json:"deals"` // what they supply, in the contractor's own words
	Notes string `json:"notes"`
}

// Validate tidies and checks a dealer record.
func (d *Dealer) Validate() error {
	d.Name = strings.TrimSpace(d.Name)
	d.Phone = strings.TrimSpace(d.Phone)
	d.Email = strings.TrimSpace(d.Email)
	d.Place = strings.TrimSpace(d.Place)
	d.Deals = strings.TrimSpace(d.Deals)
	d.Notes = strings.TrimSpace(d.Notes)
	if d.Name == "" {
		return fmt.Errorf("a dealer needs a name")
	}
	if d.Phone == "" && d.Email == "" {
		return fmt.Errorf("%s needs a phone number or an email address, or there is no way to send them anything", d.Name)
	}
	return nil
}

// Invite is one dealer's place on one RFQ: what was prepared for them, whether
// the contractor says it went out, and how.
type Invite struct {
	DealerID string    `json:"dealerId"`
	State    string    `json:"state"`
	Channel  string    `json:"channel"`
	SentOn   Date      `json:"sentOn"`
	MarkedAt time.Time `json:"markedAt"`
	Note     string    `json:"note"`
}

// QuoteItem is one line of a dealer's reply.
//
// There is no zero price here, ever. A dealer who did not price a line has no
// QuoteItem on the quote at all, and a dealer who said they cannot supply it
// has one with Declined set. Nothing in this tool turns silence into nought.
type QuoteItem struct {
	Ref      string `json:"ref"`
	Price    Minor  `json:"price"` // per Unit, in the quote's currency
	Unit     string `json:"unit"`
	Pack     *Pack  `json:"pack,omitempty"` // what the dealer's own bag/box/bundle holds
	Declined bool   `json:"declined"`       // the dealer said they cannot supply this line
	Note     string `json:"note"`
}

// Validate checks one reply line.
func (q *QuoteItem) Validate() error {
	q.Ref = strings.TrimSpace(q.Ref)
	q.Note = strings.TrimSpace(q.Note)
	if q.Ref == "" {
		return fmt.Errorf("a quoted line needs the RFQ line reference it answers")
	}
	if q.Declined {
		q.Price, q.Unit, q.Pack = 0, "", nil
		return nil
	}
	if q.Price <= 0 {
		return fmt.Errorf("line %s has no rate: a dealer who did not price this line is recorded as not having quoted it, not as quoting nought", q.Ref)
	}
	unit, err := ParseUnit(q.Unit)
	if err != nil {
		return fmt.Errorf("line %s: %w", q.Ref, err)
	}
	q.Unit = unit.Code
	if q.Pack != nil {
		if q.Pack.Qty == 0 {
			q.Pack = nil
		} else {
			packUnit, err := ParseUnit(q.Pack.Unit)
			if err != nil {
				return fmt.Errorf("line %s pack size: %w", q.Ref, err)
			}
			if packUnit.Pack {
				return fmt.Errorf("line %s: a pack size cannot be a %s", q.Ref, packUnit.Code)
			}
			q.Pack.Unit = packUnit.Code
			if !unit.Pack {
				return fmt.Errorf("line %s is priced per %s, which is already a measurement: a pack size belongs on a rate quoted per bag, box, bundle or trip", q.Ref, unit.Code)
			}
		}
	}
	return nil
}

// Rate renders the dealer's rate the way they wrote it.
func (q QuoteItem) Rate(c Currency) string {
	if q.Declined {
		return "declined"
	}
	out := c.Symbol() + q.Price.Decimal() + " per " + q.Unit
	if size := q.Pack.Describe(); size != "" {
		out += " of " + size
	}
	return out
}

// Quote is one dealer's reply to one RFQ, on whatever basis they chose to give
// it. Putting the different bases onto one footing is what this tool does; the
// quote itself is stored exactly as it arrived.
type Quote struct {
	ID       string   `json:"id"`
	DealerID string   `json:"dealerId"`
	Source   string   `json:"source"`
	Currency Currency `json:"currency"`

	// ReceivedOn is the day the contractor says the quote came in. RecordedAt
	// is when this tool wrote it down. They are different facts and are kept
	// apart deliberately.
	ReceivedOn Date      `json:"receivedOn"`
	RecordedAt time.Time `json:"recordedAt"`

	// TaxBps is the rate the quote states, in basis points: 1800 is 18 per
	// cent. TaxNotStated (-1) means the quote said nothing about tax, which is
	// not the same as a quote that says there is none.
	TaxBps      int  `json:"taxBps"`
	TaxIncluded bool `json:"taxIncluded"`

	// DeliveryIncluded is a quote delivered to site. Otherwise DeliveryStated
	// says whether the dealer gave a freight figure at all, and DeliveryCharge
	// is that figure. A quote that is ex-godown with no freight figure cannot
	// be put on a delivered basis and this tool refuses to pretend otherwise.
	DeliveryIncluded bool  `json:"deliveryIncluded"`
	DeliveryStated   bool  `json:"deliveryStated"`
	DeliveryCharge   Minor `json:"deliveryCharge"`

	CreditDays int    `json:"creditDays"`
	TermsNote  string `json:"termsNote"`

	// ValidFrom and ValidUntil bound the offer. A quote is live through the
	// whole of ValidUntil. Both zero means the dealer gave no validity, which
	// this tool reports as unknown and keeps out of the ranking — it never
	// treats silence as "still live".
	ValidFrom  Date `json:"validFrom"`
	ValidUntil Date `json:"validUntil"`

	Items []QuoteItem `json:"items"`
	Note  string      `json:"note"`
}

// Validate tidies and checks a quote.
func (q *Quote) Validate(lineRefs map[string]bool) error {
	q.Source = strings.TrimSpace(q.Source)
	q.Note = strings.TrimSpace(q.Note)
	q.TermsNote = strings.TrimSpace(q.TermsNote)
	if q.DealerID == "" {
		return fmt.Errorf("a quote has to belong to a dealer")
	}
	if !q.Currency.Valid() {
		return fmt.Errorf("%q is not a currency this tool handles", q.Currency)
	}
	if q.Source == "" {
		q.Source = "typed from paper"
	}
	if q.TaxBps < TaxNotStated || q.TaxBps > 100000 {
		return fmt.Errorf("a tax rate of %d basis points is not a rate", q.TaxBps)
	}
	if q.CreditDays < 0 || q.CreditDays > 3650 {
		return fmt.Errorf("%d days of credit is not a payment term", q.CreditDays)
	}
	if !q.ValidFrom.Zero() && !q.ValidUntil.Zero() && q.ValidUntil.Before(q.ValidFrom) {
		return fmt.Errorf("the quote is valid until %s, before it starts on %s", q.ValidUntil, q.ValidFrom)
	}
	if q.DeliveryIncluded {
		q.DeliveryStated, q.DeliveryCharge = false, 0
	}
	if !q.DeliveryStated {
		q.DeliveryCharge = 0
	}
	if q.DeliveryCharge < 0 {
		return fmt.Errorf("freight cannot be a negative amount")
	}
	seen := map[string]bool{}
	for i := range q.Items {
		if err := q.Items[i].Validate(); err != nil {
			return err
		}
		ref := q.Items[i].Ref
		if seen[ref] {
			return fmt.Errorf("the quote prices line %s twice", ref)
		}
		seen[ref] = true
		if lineRefs != nil && !lineRefs[ref] {
			return fmt.Errorf("the quote prices line %q, which is not on this RFQ", ref)
		}
	}
	if len(q.Items) == 0 {
		return fmt.Errorf("a quote with no lines priced is not a quote: record the dealer as having declined instead")
	}
	return nil
}

// Item finds the dealer's reply for one RFQ line.
func (q Quote) Item(ref string) (QuoteItem, bool) {
	for _, item := range q.Items {
		if item.Ref == ref {
			return item, true
		}
	}
	return QuoteItem{}, false
}

// TaxText says what the quote says about tax, in words, for the screen.
func (q Quote) TaxText() string {
	switch {
	case q.TaxBps == TaxNotStated && q.TaxIncluded:
		return "tax-inclusive, rate not stated"
	case q.TaxBps == TaxNotStated:
		return "tax not stated"
	case q.TaxIncluded:
		return fmt.Sprintf("%s inclusive of tax", bpsText(q.TaxBps))
	default:
		return fmt.Sprintf("%s tax extra", bpsText(q.TaxBps))
	}
}

// DeliveryText says what the quote says about freight.
func (q Quote) DeliveryText() string {
	switch {
	case q.DeliveryIncluded:
		return "delivered to site, freight included"
	case q.DeliveryStated:
		return fmt.Sprintf("ex-godown, freight %s%s", q.Currency.Symbol(), q.DeliveryCharge.Decimal())
	default:
		return "ex-godown, no freight figure given"
	}
}

// TermsText says what the quote says about payment.
func (q Quote) TermsText() string {
	base := "payment not stated"
	if q.CreditDays == 0 && q.TermsNote == "" {
		return base
	}
	if q.CreditDays == 0 {
		return q.TermsNote
	}
	base = fmt.Sprintf("%d days' credit", q.CreditDays)
	if q.TermsNote != "" {
		base += " · " + q.TermsNote
	}
	return base
}

func bpsText(bps int) string {
	whole, frac := bps/100, bps%100
	if frac == 0 {
		return fmt.Sprintf("%d%%", whole)
	}
	text := fmt.Sprintf("%d.%02d", whole, frac)
	text = strings.TrimRight(text, "0")
	return strings.TrimSuffix(text, ".") + "%"
}

// RFQ is one enquiry: a material list, the dealers it went to, and the replies.
type RFQ struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Site      string   `json:"site"`
	Currency  Currency `json:"currency"`
	NeedBy    Date     `json:"needBy"`
	CreatedOn Date     `json:"createdOn"`
	Notes     string   `json:"notes"`
	Lines     []Line   `json:"lines"`
	Invites   []Invite `json:"invites"`
	Quotes    []Quote  `json:"quotes"`
}

// Validate tidies and checks the enquiry itself, not the replies.
func (r *RFQ) Validate() error {
	r.Title = strings.TrimSpace(r.Title)
	r.Site = strings.TrimSpace(r.Site)
	r.Notes = strings.TrimSpace(r.Notes)
	if r.Title == "" {
		return fmt.Errorf("the enquiry needs a title")
	}
	if !r.Currency.Valid() {
		return fmt.Errorf("%q is not a currency this tool handles", r.Currency)
	}
	if len(r.Lines) == 0 {
		return fmt.Errorf("an enquiry with no materials on it is not an enquiry")
	}
	seen := map[string]bool{}
	for i := range r.Lines {
		if err := r.Lines[i].Validate(); err != nil {
			return err
		}
		if seen[r.Lines[i].Ref] {
			return fmt.Errorf("line reference %q is used twice", r.Lines[i].Ref)
		}
		seen[r.Lines[i].Ref] = true
	}
	return nil
}

// LineRefs is the set of references dealers may quote against.
func (r RFQ) LineRefs() map[string]bool {
	out := make(map[string]bool, len(r.Lines))
	for _, line := range r.Lines {
		out[line.Ref] = true
	}
	return out
}

// Line finds a line by its reference.
func (r RFQ) Line(ref string) (Line, bool) {
	for _, line := range r.Lines {
		if line.Ref == ref {
			return line, true
		}
	}
	return Line{}, false
}

// InviteFor finds a dealer's place on the enquiry.
func (r RFQ) InviteFor(dealerID string) (Invite, bool) {
	for _, invite := range r.Invites {
		if invite.DealerID == dealerID {
			return invite, true
		}
	}
	return Invite{}, false
}

// QuotesFrom is every quote recorded against a dealer on this enquiry.
func (r RFQ) QuotesFrom(dealerID string) []Quote {
	out := []Quote{}
	for _, quote := range r.Quotes {
		if quote.DealerID == dealerID {
			out = append(out, quote)
		}
	}
	return out
}

// InviteState is the state to show for a dealer: the stored one, unless a quote
// exists, in which case it is "replied". Derived, so the board can never say a
// dealer replied when there is no reply to show.
func (r RFQ) InviteState(invite Invite) string {
	if len(r.QuotesFrom(invite.DealerID)) > 0 {
		return StateReplied
	}
	if invite.State == "" {
		return StatePrepared
	}
	return invite.State
}
