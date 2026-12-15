package rfq

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ExpirySoonDays is when this tool starts calling a quote's validity urgent.
// It is this tool's own convention and nothing else — no rule anywhere says a
// quote must be decided inside three days — and it is here as one named
// constant so it can be changed in one place.
const ExpirySoonDays = 3

// Settings are the operator's own, kept with the data they apply to.
type Settings struct {
	Business      string   `json:"business"`
	Currency      Currency `json:"currency"`
	DialCode      string   `json:"dialCode"`
	TaxMode       string   `json:"taxMode"`
	DeliveryMode  string   `json:"deliveryMode"`
	FinanceBps    int      `json:"financeBps"`
	CreditRefDays int      `json:"creditRefDays"`
}

// DefaultSettings is what a fresh data file starts with: rupees, India's
// dialling code, compared before tax and delivered to site, with payment terms
// listed but not priced.
func DefaultSettings() Settings {
	return Settings{
		Currency:     INR,
		DialCode:     "91",
		TaxMode:      TaxExclusive,
		DeliveryMode: Delivered,
	}
}

// Validate tidies the settings and refuses what cannot work.
func (s *Settings) Validate() error {
	s.Business = strings.TrimSpace(s.Business)
	s.DialCode = onlyDigits(s.DialCode)
	if !s.Currency.Valid() {
		return fmt.Errorf("%q is not a currency this tool handles", s.Currency)
	}
	basis := Basis{Currency: s.Currency, TaxMode: s.TaxMode, DeliveryMode: s.DeliveryMode,
		FinanceBps: s.FinanceBps, CreditRefDays: s.CreditRefDays}
	if err := basis.Validate(); err != nil {
		return err
	}
	s.TaxMode, s.DeliveryMode = basis.TaxMode, basis.DeliveryMode
	return nil
}

// Basis is the comparison footing these settings imply, before the operator
// changes it for one comparison.
func (s Settings) Basis() Basis {
	return Basis{
		Currency: s.Currency, TaxMode: s.TaxMode, DeliveryMode: s.DeliveryMode,
		AsOf: Today(), FinanceBps: s.FinanceBps, CreditRefDays: s.CreditRefDays,
	}
}

// Register is everything in the data file: the operator's settings, their
// dealer list, and their enquiries with the replies recorded against them.
type Register struct {
	Settings Settings `json:"settings"`
	Dealers  []Dealer `json:"dealers"`
	RFQs     []RFQ    `json:"rfqs"`
}

// New is an empty register with the default settings.
func New() *Register {
	return &Register{Settings: DefaultSettings(), Dealers: []Dealer{}, RFQs: []RFQ{}}
}

// Normalise fills in what an older or hand-edited data file may be missing. It
// never silently repairs a figure — it only supplies defaults for things that
// were absent.
func (r *Register) Normalise() {
	if !r.Settings.Currency.Valid() {
		r.Settings.Currency = INR
	}
	if r.Settings.TaxMode == "" {
		r.Settings.TaxMode = TaxExclusive
	}
	if r.Settings.DeliveryMode == "" {
		r.Settings.DeliveryMode = Delivered
	}
	if r.Dealers == nil {
		r.Dealers = []Dealer{}
	}
	if r.RFQs == nil {
		r.RFQs = []RFQ{}
	}
	for i := range r.RFQs {
		if r.RFQs[i].Lines == nil {
			r.RFQs[i].Lines = []Line{}
		}
		if r.RFQs[i].Invites == nil {
			r.RFQs[i].Invites = []Invite{}
		}
		if r.RFQs[i].Quotes == nil {
			r.RFQs[i].Quotes = []Quote{}
		}
		if !r.RFQs[i].Currency.Valid() {
			r.RFQs[i].Currency = r.Settings.Currency
		}
		for j := range r.RFQs[i].Invites {
			if r.RFQs[i].Invites[j].State == "" {
				r.RFQs[i].Invites[j].State = StatePrepared
			}
		}
		for j := range r.RFQs[i].Quotes {
			if !r.RFQs[i].Quotes[j].Currency.Valid() {
				r.RFQs[i].Quotes[j].Currency = r.RFQs[i].Currency
			}
			if r.RFQs[i].Quotes[j].Items == nil {
				r.RFQs[i].Quotes[j].Items = []QuoteItem{}
			}
		}
	}
}

// Dealer finds a dealer by id.
func (r *Register) Dealer(id string) (Dealer, bool) {
	for _, dealer := range r.Dealers {
		if dealer.ID == id {
			return dealer, true
		}
	}
	return Dealer{}, false
}

// PutDealer adds or replaces a dealer.
func (r *Register) PutDealer(in Dealer) (Dealer, error) {
	if err := in.Validate(); err != nil {
		return Dealer{}, err
	}
	if in.ID == "" {
		in.ID = nextID("D", len(r.Dealers), func(i int) string { return r.Dealers[i].ID })
		r.Dealers = append(r.Dealers, in)
		r.sortDealers()
		return in, nil
	}
	for i := range r.Dealers {
		if r.Dealers[i].ID == in.ID {
			r.Dealers[i] = in
			r.sortDealers()
			return in, nil
		}
	}
	return Dealer{}, fmt.Errorf("there is no dealer %s on the list", in.ID)
}

// RemoveDealer takes a dealer off the list, refusing while a quote of theirs is
// still on an enquiry — deleting them would leave a comparison column with no
// name against it.
func (r *Register) RemoveDealer(id string) error {
	using := []string{}
	for _, enquiry := range r.RFQs {
		if len(enquiry.QuotesFrom(id)) > 0 {
			using = append(using, enquiry.ID)
		}
	}
	if len(using) > 0 {
		return fmt.Errorf("this dealer has quotes on %s. Delete those quotes first if you really mean to remove the dealer", strings.Join(using, ", "))
	}
	for i := range r.Dealers {
		if r.Dealers[i].ID != id {
			continue
		}
		r.Dealers = append(r.Dealers[:i], r.Dealers[i+1:]...)
		// their place on any enquiry goes with them
		for j := range r.RFQs {
			kept := r.RFQs[j].Invites[:0]
			for _, invite := range r.RFQs[j].Invites {
				if invite.DealerID != id {
					kept = append(kept, invite)
				}
			}
			r.RFQs[j].Invites = kept
		}
		return nil
	}
	return fmt.Errorf("there is no dealer %s on the list", id)
}

func (r *Register) sortDealers() {
	sort.SliceStable(r.Dealers, func(i, j int) bool { return r.Dealers[i].Name < r.Dealers[j].Name })
}

// RFQ finds an enquiry by id.
func (r *Register) RFQ(id string) (RFQ, bool) {
	for _, enquiry := range r.RFQs {
		if enquiry.ID == id {
			return enquiry, true
		}
	}
	return RFQ{}, false
}

func (r *Register) rfqIndex(id string) int {
	for i := range r.RFQs {
		if r.RFQs[i].ID == id {
			return i
		}
	}
	return -1
}

// PutRFQ adds or replaces an enquiry. Replacing one keeps the invites and the
// quotes already recorded against it: editing the material list does not throw
// away the replies, but it can leave a reply pricing a line that has gone, and
// the comparison says so when it happens.
func (r *Register) PutRFQ(in RFQ) (RFQ, error) {
	if !in.Currency.Valid() {
		in.Currency = r.Settings.Currency
	}
	if err := in.Validate(); err != nil {
		return RFQ{}, err
	}
	if in.ID == "" {
		in.ID = nextID("RFQ", len(r.RFQs), func(i int) string { return r.RFQs[i].ID })
		if in.CreatedOn.Zero() {
			in.CreatedOn = Today()
		}
		in.Invites, in.Quotes = []Invite{}, []Quote{}
		r.RFQs = append(r.RFQs, in)
		return in, nil
	}
	index := r.rfqIndex(in.ID)
	if index < 0 {
		return RFQ{}, fmt.Errorf("there is no enquiry %s", in.ID)
	}
	existing := r.RFQs[index]
	in.Invites, in.Quotes = existing.Invites, existing.Quotes
	if in.CreatedOn.Zero() {
		in.CreatedOn = existing.CreatedOn
	}
	r.RFQs[index] = in
	return in, nil
}

// RemoveRFQ deletes an enquiry and everything recorded on it.
func (r *Register) RemoveRFQ(id string) error {
	index := r.rfqIndex(id)
	if index < 0 {
		return fmt.Errorf("there is no enquiry %s", id)
	}
	r.RFQs = append(r.RFQs[:index], r.RFQs[index+1:]...)
	return nil
}

// SetInvite puts a dealer on an enquiry, or moves their state along.
//
// Nothing here ever sets "sent" by itself. The interface calls this with "sent"
// only when the operator has pressed the button that says they sent it, and the
// state note beside it says so in words.
func (r *Register) SetInvite(rfqID, dealerID, state, channel string, sentOn Date, note string) (Invite, error) {
	index := r.rfqIndex(rfqID)
	if index < 0 {
		return Invite{}, fmt.Errorf("there is no enquiry %s", rfqID)
	}
	if _, ok := r.Dealer(dealerID); !ok {
		return Invite{}, fmt.Errorf("there is no dealer %s on the list", dealerID)
	}
	switch state {
	case StatePrepared, StateSent, StateDeclined:
	case StateReplied:
		return Invite{}, fmt.Errorf("%q is not a state you can set: a dealer counts as having replied when a quote of theirs is recorded, and not before", state)
	default:
		return Invite{}, fmt.Errorf("%q is not an invite state", state)
	}
	if channel != "" {
		known := false
		for _, allowed := range Channels {
			if allowed == channel {
				known = true
				break
			}
		}
		if !known {
			return Invite{}, fmt.Errorf("%q is not a way of sending an enquiry", channel)
		}
	}
	if state == StateSent && sentOn.Zero() {
		sentOn = Today()
	}
	invite := Invite{
		DealerID: dealerID, State: state, Channel: channel,
		SentOn: sentOn, MarkedAt: time.Now(), Note: strings.TrimSpace(note),
	}
	for i := range r.RFQs[index].Invites {
		if r.RFQs[index].Invites[i].DealerID == dealerID {
			r.RFQs[index].Invites[i] = invite
			return invite, nil
		}
	}
	r.RFQs[index].Invites = append(r.RFQs[index].Invites, invite)
	return invite, nil
}

// RemoveInvite takes a dealer off an enquiry.
func (r *Register) RemoveInvite(rfqID, dealerID string) error {
	index := r.rfqIndex(rfqID)
	if index < 0 {
		return fmt.Errorf("there is no enquiry %s", rfqID)
	}
	for i := range r.RFQs[index].Invites {
		if r.RFQs[index].Invites[i].DealerID != dealerID {
			continue
		}
		r.RFQs[index].Invites = append(r.RFQs[index].Invites[:i], r.RFQs[index].Invites[i+1:]...)
		return nil
	}
	return fmt.Errorf("that dealer is not on this enquiry")
}

// PutQuote records a reply, whether it was pasted, read out over the phone or
// typed off a piece of paper. An existing quote id replaces that quote.
func (r *Register) PutQuote(rfqID string, in Quote) (Quote, error) {
	index := r.rfqIndex(rfqID)
	if index < 0 {
		return Quote{}, fmt.Errorf("there is no enquiry %s", rfqID)
	}
	enquiry := r.RFQs[index]
	if _, ok := r.Dealer(in.DealerID); !ok {
		return Quote{}, fmt.Errorf("a quote has to come from a dealer on your list; add them first")
	}
	if !in.Currency.Valid() {
		in.Currency = enquiry.Currency
	}
	if in.ReceivedOn.Zero() {
		in.ReceivedOn = Today()
	}
	if err := in.Validate(enquiry.LineRefs()); err != nil {
		return Quote{}, err
	}
	in.RecordedAt = time.Now()
	if in.ID == "" {
		in.ID = nextID("Q", len(enquiry.Quotes), func(i int) string { return enquiry.Quotes[i].ID })
		r.RFQs[index].Quotes = append(r.RFQs[index].Quotes, in)
		return in, nil
	}
	for i := range r.RFQs[index].Quotes {
		if r.RFQs[index].Quotes[i].ID == in.ID {
			r.RFQs[index].Quotes[i] = in
			return in, nil
		}
	}
	return Quote{}, fmt.Errorf("there is no quote %s on enquiry %s", in.ID, rfqID)
}

// RemoveQuote deletes a reply.
func (r *Register) RemoveQuote(rfqID, quoteID string) error {
	index := r.rfqIndex(rfqID)
	if index < 0 {
		return fmt.Errorf("there is no enquiry %s", rfqID)
	}
	for i := range r.RFQs[index].Quotes {
		if r.RFQs[index].Quotes[i].ID != quoteID {
			continue
		}
		r.RFQs[index].Quotes = append(r.RFQs[index].Quotes[:i], r.RFQs[index].Quotes[i+1:]...)
		return nil
	}
	return fmt.Errorf("there is no quote %s on enquiry %s", quoteID, rfqID)
}

// Compare puts every reply on one enquiry onto one stated basis.
func (r *Register) Compare(rfqID string, basis Basis) (Comparison, error) {
	enquiry, ok := r.RFQ(rfqID)
	if !ok {
		return Comparison{}, fmt.Errorf("there is no enquiry %s", rfqID)
	}
	if basis.Currency == "" {
		basis.Currency = enquiry.Currency
	}
	return Compare(enquiry, r.Dealers, basis)
}

// Prepared writes the message for every dealer on an enquiry, with the links
// that open the operator's own apps.
func (r *Register) Prepared(rfqID string) ([]Prepared, error) {
	enquiry, ok := r.RFQ(rfqID)
	if !ok {
		return nil, fmt.Errorf("there is no enquiry %s", rfqID)
	}
	out := []Prepared{}
	subject := fmt.Sprintf("Enquiry %s", enquiry.ID)
	if enquiry.Title != "" {
		subject += " — " + enquiry.Title
	}
	for _, invite := range enquiry.Invites {
		dealer, ok := r.Dealer(invite.DealerID)
		if !ok {
			continue
		}
		message := RFQMessage(enquiry, r.Settings.Business, dealer.Name)
		link, note := WhatsAppLink(dealer.Phone, r.Settings.DialCode, message)
		state := enquiry.InviteState(invite)
		out = append(out, Prepared{
			DealerID: dealer.ID, DealerName: dealer.Name, Phone: dealer.Phone,
			Message: message, Template: ReplyTemplate(enquiry),
			WhatsApp: link, SMS: SMSLink(dealer.Phone, message),
			Mail:      MailLink(dealer.Email, subject, message),
			PhoneNote: note, State: state, StateNote: StateNote(state),
			SentOn: invite.SentOn, Channel: invite.Channel,
		})
	}
	return out, nil
}

// BoardRow is one enquiry on the home screen, with the state of its replies and
// how long the live ones have left. The validity watch is the point: a quote
// nobody looked at for a week is the pain this tool was built for.
type BoardRow struct {
	RFQID    string   `json:"rfqId"`
	Title    string   `json:"title"`
	Site     string   `json:"site"`
	Currency Currency `json:"currency"`
	NeedBy   Date     `json:"needBy"`
	Lines    int      `json:"lines"`

	Invited  int `json:"invited"`
	Prepared int `json:"prepared"`
	Sent     int `json:"sent"`
	Replied  int `json:"replied"`
	Declined int `json:"declined"`

	Quotes     int `json:"quotes"`
	Live       int `json:"live"`
	Expired    int `json:"expired"`
	NotStated  int `json:"notStated"`
	NotYetOpen int `json:"notYetOpen"`

	SoonestExpiry Date   `json:"soonestExpiry"`
	DaysLeft      int    `json:"daysLeft"`
	HaveSoonest   bool   `json:"haveSoonest"`
	Urgency       string `json:"urgency"`
	Note          string `json:"note"`
}

// Board is every enquiry, worst first: the ones whose live quotes run out
// soonest at the top.
func (r *Register) Board(asOf Date) []BoardRow {
	if asOf.Zero() {
		asOf = Today()
	}
	out := make([]BoardRow, 0, len(r.RFQs))
	for _, enquiry := range r.RFQs {
		row := BoardRow{
			RFQID: enquiry.ID, Title: enquiry.Title, Site: enquiry.Site,
			Currency: enquiry.Currency, NeedBy: enquiry.NeedBy,
			Lines: len(enquiry.Lines), Invited: len(enquiry.Invites),
			Quotes: len(enquiry.Quotes),
		}
		for _, invite := range enquiry.Invites {
			switch enquiry.InviteState(invite) {
			case StateReplied:
				row.Replied++
			case StateSent:
				row.Sent++
			case StateDeclined:
				row.Declined++
			default:
				row.Prepared++
			}
		}
		for _, quote := range enquiry.Quotes {
			state, _, days, haveDays := validityAt(quote, asOf)
			switch state {
			case ValidityLive:
				row.Live++
				if haveDays && (!row.HaveSoonest || days < row.DaysLeft) {
					row.SoonestExpiry, row.DaysLeft, row.HaveSoonest = quote.ValidUntil, days, true
				}
			case ValidityExpired:
				row.Expired++
			case ValidityNotYet:
				row.NotYetOpen++
			default:
				row.NotStated++
			}
		}
		row.Urgency, row.Note = urgencyOf(row)
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ranking := map[string]int{"today": 0, "soon": 1, "ok": 2, "stale": 3, "waiting": 4, "empty": 5}
		if ranking[out[i].Urgency] != ranking[out[j].Urgency] {
			return ranking[out[i].Urgency] < ranking[out[j].Urgency]
		}
		if out[i].HaveSoonest && out[j].HaveSoonest && out[i].DaysLeft != out[j].DaysLeft {
			return out[i].DaysLeft < out[j].DaysLeft
		}
		return out[i].RFQID > out[j].RFQID
	})
	return out
}

func urgencyOf(row BoardRow) (string, string) {
	switch {
	case row.Quotes == 0 && row.Invited == 0:
		return "empty", "Nobody has been asked yet."
	case row.Quotes == 0:
		return "waiting", fmt.Sprintf("%d %s asked, nothing back yet. Nothing here is a price.",
			row.Invited, plural(row.Invited, "dealer", "dealers"))
	case row.Live == 0:
		return "stale", fmt.Sprintf("%d %s recorded and NOT ONE of them is live today: %d expired, %d with no validity date. Ask again before you order anything.",
			row.Quotes, plural(row.Quotes, "quote", "quotes"), row.Expired, row.NotStated)
	case row.HaveSoonest && row.DaysLeft == 0:
		return "today", fmt.Sprintf("A quote runs out TODAY (%s). Decide today or ask for it again.", row.SoonestExpiry)
	case row.HaveSoonest && row.DaysLeft <= ExpirySoonDays:
		return "soon", fmt.Sprintf("The first quote runs out on %s, %d %s away.",
			row.SoonestExpiry, row.DaysLeft, plural(row.DaysLeft, "day", "days"))
	default:
		note := fmt.Sprintf("%d live %s.", row.Live, plural(row.Live, "quote", "quotes"))
		if row.Expired+row.NotStated > 0 {
			note += fmt.Sprintf(" %d more cannot be compared.", row.Expired+row.NotStated)
		}
		return "ok", note
	}
}

// nextID gives the next free id with a prefix, by looking at what is already
// there rather than keeping a counter that a hand-edited file could contradict.
func nextID(prefix string, count int, at func(int) string) string {
	highest := 0
	for i := 0; i < count; i++ {
		id := at(i)
		if !strings.HasPrefix(id, prefix+"-") {
			continue
		}
		if n, err := strconv.Atoi(strings.TrimPrefix(id, prefix+"-")); err == nil && n > highest {
			highest = n
		}
	}
	return fmt.Sprintf("%s-%04d", prefix, highest+1)
}
