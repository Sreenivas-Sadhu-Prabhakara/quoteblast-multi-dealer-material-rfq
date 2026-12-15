package rfq

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// The two bases a comparison can be struck on. Which one is in force is printed
// on every comparison this tool produces, because a tax-inclusive figure set
// against a tax-exclusive one is not a comparison, it is a recommendation to
// the wrong dealer.
const (
	TaxExclusive = "exclusive"
	TaxInclusive = "inclusive"
	Delivered    = "delivered"
	ExWorks      = "exworks"
)

// Cell statuses. "quoted" is the only one that carries a comparable amount;
// every other one carries a reason instead, and none of them is nought.
const (
	CellQuoted         = "quoted"
	CellNotQuoted      = "notQuoted"
	CellDeclined       = "declined"
	CellUnreconcilable = "unreconcilable"
	CellExcluded       = "quoteExcluded"
)

// Validity states of a quote at the comparison date.
const (
	ValidityLive      = "live"
	ValidityExpired   = "expired"
	ValidityNotYet    = "notYet"
	ValidityNotStated = "notStated"
)

// Basis is the common footing every quote is put on before any of them is
// compared with any other. Nothing in this tool produces a figure without one.
type Basis struct {
	Currency      Currency `json:"currency"`
	TaxMode       string   `json:"taxMode"`      // exclusive | inclusive
	DeliveryMode  string   `json:"deliveryMode"` // delivered | exworks
	AsOf          Date     `json:"asOf"`
	FinanceBps    int      `json:"financeBps"`    // annual simple rate for pricing credit; 0 = terms shown, not priced
	CreditRefDays int      `json:"creditRefDays"` // the credit period treated as par
}

// DefaultBasis is the footing a comparison starts on: ex-tax, delivered to
// site, as at today, with payment terms shown but not priced.
func DefaultBasis(currency Currency) Basis {
	return Basis{Currency: currency, TaxMode: TaxExclusive, DeliveryMode: Delivered, AsOf: Today()}
}

// Validate fills in what was left out and refuses what makes no sense.
func (b *Basis) Validate() error {
	if !b.Currency.Valid() {
		return fmt.Errorf("a comparison has to be struck in one currency; %q is not one this tool handles", b.Currency)
	}
	switch strings.ToLower(strings.TrimSpace(b.TaxMode)) {
	case "", TaxExclusive:
		b.TaxMode = TaxExclusive
	case TaxInclusive:
		b.TaxMode = TaxInclusive
	default:
		return fmt.Errorf("%q is not a tax basis: use %q or %q", b.TaxMode, TaxExclusive, TaxInclusive)
	}
	switch strings.ToLower(strings.TrimSpace(b.DeliveryMode)) {
	case "", Delivered:
		b.DeliveryMode = Delivered
	case ExWorks:
		b.DeliveryMode = ExWorks
	default:
		return fmt.Errorf("%q is not a delivery basis: use %q or %q", b.DeliveryMode, Delivered, ExWorks)
	}
	if b.AsOf.Zero() {
		b.AsOf = Today()
	}
	if b.FinanceBps < 0 || b.FinanceBps > 10000 {
		return fmt.Errorf("a finance rate of %d basis points a year is not a rate this tool will use", b.FinanceBps)
	}
	if b.CreditRefDays < 0 || b.CreditRefDays > 3650 {
		return fmt.Errorf("%d days is not a reference credit period", b.CreditRefDays)
	}
	return nil
}

// Describe is the sentence printed at the top of every comparison, and beside
// every total this tool produces. It is not decoration: a figure from here
// means nothing without it.
func (b Basis) Describe() string {
	parts := []string{}
	if b.TaxMode == TaxInclusive {
		parts = append(parts, "inclusive of tax at each dealer's own stated rate")
	} else {
		parts = append(parts, "before tax")
	}
	if b.DeliveryMode == Delivered {
		parts = append(parts, "delivered to site with freight counted")
	} else {
		parts = append(parts, "ex-godown, freight NOT counted — you carry it")
	}
	parts = append(parts, "in "+string(b.Currency))
	if b.FinanceBps > 0 {
		parts = append(parts, fmt.Sprintf("credit priced at %s a year simple against %d days' par",
			bpsText(b.FinanceBps), b.CreditRefDays))
	} else {
		parts = append(parts, "payment terms listed but not priced")
	}
	return fmt.Sprintf("Compared %s, as at %s.", strings.Join(parts, ", "), b.AsOf)
}

// Cell is one dealer's answer on one line, put on the basis — or the reason
// there is no figure. HaveAmount is the only thing that makes Amount mean
// anything; a missing line is never nought.
type Cell struct {
	QuoteID    string `json:"quoteId"`
	Status     string `json:"status"`
	Amount     Minor  `json:"amount"`
	HaveAmount bool   `json:"haveAmount"`
	AsQuoted   string `json:"asQuoted"`
	Basis      string `json:"basis"`
	Assumption string `json:"assumption"`
	Reason     string `json:"reason"`
	Note       string `json:"note"`
	Best       bool   `json:"best"`
}

// LineRow is one RFQ line across every dealer.
type LineRow struct {
	Ref        string `json:"ref"`
	Item       string `json:"item"`
	Spec       string `json:"spec"`
	Quantity   string `json:"quantity"`
	Cells      []Cell `json:"cells"`
	BestAmount Minor  `json:"bestAmount"`
	HaveBest   bool   `json:"haveBest"`
	BestOf     int    `json:"bestOf"` // how many dealers were in the running on this line
	Tied       int    `json:"tied"`
	NoPrice    string `json:"noPrice"` // why nobody has priced this line, when nobody has
}

// DealerColumn is one quote, normalised and totalled on the basis.
type DealerColumn struct {
	QuoteID      string   `json:"quoteId"`
	DealerID     string   `json:"dealerId"`
	DealerName   string   `json:"dealerName"`
	DealerPlace  string   `json:"dealerPlace"`
	Source       string   `json:"source"`
	ReceivedOn   Date     `json:"receivedOn"`
	Validity     string   `json:"validity"`
	ValidityText string   `json:"validityText"`
	DaysLeft     int      `json:"daysLeft"`
	HaveDaysLeft bool     `json:"haveDaysLeft"`
	Comparable   bool     `json:"comparable"`
	Reasons      []string `json:"reasons"`
	TaxText      string   `json:"taxText"`
	DeliveryText string   `json:"deliveryText"`
	TermsText    string   `json:"termsText"`
	CreditDays   int      `json:"creditDays"`
	Note         string   `json:"note"`

	LinesQuoted         int      `json:"linesQuoted"`
	LinesDeclined       int      `json:"linesDeclined"`
	LinesNotQuoted      int      `json:"linesNotQuoted"`
	LinesUnreconcilable int      `json:"linesUnreconcilable"`
	MissingRefs         []string `json:"missingRefs"`
	Complete            bool     `json:"complete"`

	Goods       Minor  `json:"goods"`
	Delivery    Minor  `json:"delivery"`
	Total       Minor  `json:"total"`
	CreditAdj   Minor  `json:"creditAdj"`
	Ranked      Minor  `json:"ranked"`
	HaveTotal   bool   `json:"haveTotal"`
	TotalCaveat string `json:"totalCaveat"`
}

// Excluded is a quote that is not in the comparison, and why. Every quote on
// the enquiry appears either as a column or here: none is ever dropped quietly.
type Excluded struct {
	QuoteID    string   `json:"quoteId"`
	DealerName string   `json:"dealerName"`
	Validity   string   `json:"validity"`
	Reasons    []string `json:"reasons"`
}

// Comparison is the whole answer.
type Comparison struct {
	RFQID     string `json:"rfqId"`
	RFQTitle  string `json:"rfqTitle"`
	Site      string `json:"site"`
	Basis     Basis  `json:"basis"`
	BasisText string `json:"basisText"`

	Dealers  []DealerColumn `json:"dealers"`
	Lines    []LineRow      `json:"lines"`
	Split    Award          `json:"split"`
	Single   Award          `json:"single"`
	Contrast Contrast       `json:"contrast"`
	Excluded []Excluded     `json:"excluded"`
	Warnings []string       `json:"warnings"`

	QuotesTotal      int `json:"quotesTotal"`
	QuotesComparable int `json:"quotesComparable"`
}

// Compare puts every quote on the enquiry onto one stated basis and works out
// both award shapes.
//
// What it will not do is guess. A quote in another currency, a tax-inclusive
// quote with no rate, an ex-godown quote with no freight figure, a rate per
// metre against a line in kilogrammes, a quote that expired yesterday — each of
// those is reported with its reason and kept out of the ranking. The alternative
// — filling the gap with nought, or with the nearest plausible number — is how a
// comparison recommends the wrong dealer, and that is worse than no comparison.
func Compare(enquiry RFQ, dealers []Dealer, basis Basis) (Comparison, error) {
	if err := basis.Validate(); err != nil {
		return Comparison{}, err
	}
	if len(enquiry.Lines) == 0 {
		return Comparison{}, fmt.Errorf("this enquiry has no materials on it, so there is nothing to compare")
	}

	names := map[string]Dealer{}
	for _, d := range dealers {
		names[d.ID] = d
	}

	out := Comparison{
		RFQID:       enquiry.ID,
		RFQTitle:    enquiry.Title,
		Site:        enquiry.Site,
		Basis:       basis,
		BasisText:   basis.Describe(),
		Dealers:     []DealerColumn{},
		Lines:       []LineRow{},
		Excluded:    []Excluded{},
		Warnings:    []string{},
		QuotesTotal: len(enquiry.Quotes),
	}

	// Columns in a stable order: dealer name, then quote id, so the table does
	// not reshuffle itself between two looks at the same data.
	quotes := append([]Quote(nil), enquiry.Quotes...)
	sort.SliceStable(quotes, func(i, j int) bool {
		a, b := names[quotes[i].DealerID].Name, names[quotes[j].DealerID].Name
		if a != b {
			return a < b
		}
		return quotes[i].ID < quotes[j].ID
	})

	cells := make(map[string]map[string]Cell, len(quotes)) // quote id -> line ref -> cell

	for _, quote := range quotes {
		dealer := names[quote.DealerID]
		column := DealerColumn{
			QuoteID:      quote.ID,
			DealerID:     quote.DealerID,
			DealerName:   dealer.Name,
			DealerPlace:  dealer.Place,
			Source:       quote.Source,
			ReceivedOn:   quote.ReceivedOn,
			TaxText:      quote.TaxText(),
			DeliveryText: quote.DeliveryText(),
			TermsText:    quote.TermsText(),
			CreditDays:   quote.CreditDays,
			Note:         quote.Note,
			Reasons:      []string{},
			MissingRefs:  []string{},
			Comparable:   true,
		}
		if column.DealerName == "" {
			column.DealerName = "a dealer who is no longer on the list"
			column.Comparable = false
			column.Reasons = append(column.Reasons, "the dealer this quote came from has been removed from the dealer list")
		}

		column.Validity, column.ValidityText, column.DaysLeft, column.HaveDaysLeft = validityAt(quote, basis.AsOf)
		if column.Validity != ValidityLive {
			column.Comparable = false
			column.Reasons = append(column.Reasons, column.ValidityText)
		}
		if quote.Currency != basis.Currency {
			column.Comparable = false
			column.Reasons = append(column.Reasons, fmt.Sprintf(
				"the quote is in %s and this comparison is in %s; this tool holds no exchange rate and will not invent one",
				quote.Currency, basis.Currency))
		}
		if reason := taxReconcilable(quote, basis); reason != "" {
			column.Comparable = false
			column.Reasons = append(column.Reasons, reason)
		}
		if reason := deliveryReconcilable(quote, basis); reason != "" {
			column.Comparable = false
			column.Reasons = append(column.Reasons, reason)
		}

		cells[quote.ID] = map[string]Cell{}
		goods := Minor(0)
		for _, line := range enquiry.Lines {
			cell := priceLine(line, quote, basis, column.Comparable)
			cells[quote.ID][line.Ref] = cell
			switch cell.Status {
			case CellQuoted:
				column.LinesQuoted++
				goods += cell.Amount
			case CellDeclined:
				column.LinesDeclined++
				column.MissingRefs = append(column.MissingRefs, line.Ref)
			case CellNotQuoted:
				column.LinesNotQuoted++
				column.MissingRefs = append(column.MissingRefs, line.Ref)
			case CellUnreconcilable:
				column.LinesUnreconcilable++
				column.MissingRefs = append(column.MissingRefs, line.Ref)
			}
		}
		column.Complete = column.Comparable && column.LinesQuoted == len(enquiry.Lines)

		if column.Comparable {
			column.Goods = goods
			column.Delivery, column.TotalCaveat = deliveryOnBasis(quote, basis)
			column.Total = column.Goods + column.Delivery
			column.CreditAdj = creditAdjustment(column.Total, quote.CreditDays, basis)
			column.Ranked = column.Total + column.CreditAdj
			column.HaveTotal = true
			if !column.Complete {
				column.TotalCaveat = strings.TrimSpace(column.TotalCaveat + " This total covers only the lines they priced, not the whole list.")
			}
			out.QuotesComparable++
		} else {
			out.Excluded = append(out.Excluded, Excluded{
				QuoteID:    quote.ID,
				DealerName: column.DealerName,
				Validity:   column.Validity,
				Reasons:    column.Reasons,
			})
		}
		out.Dealers = append(out.Dealers, column)
	}

	// Lines, with the cheapest comparable price on each marked.
	for _, line := range enquiry.Lines {
		row := LineRow{
			Ref:      line.Ref,
			Item:     line.Item,
			Spec:     line.Spec,
			Quantity: line.Describe(),
			Cells:    []Cell{},
		}
		best := Minor(0)
		have := false
		for _, column := range out.Dealers {
			cell := cells[column.QuoteID][line.Ref]
			if column.Comparable && cell.Status == CellQuoted {
				row.BestOf++
				if !have || cell.Amount < best {
					best, have = cell.Amount, true
				}
			}
		}
		for _, column := range out.Dealers {
			cell := cells[column.QuoteID][line.Ref]
			if have && column.Comparable && cell.Status == CellQuoted && cell.Amount == best {
				cell.Best = true
				row.Tied++
			}
			row.Cells = append(row.Cells, cell)
		}
		row.BestAmount, row.HaveBest = best, have
		if !have {
			row.NoPrice = noPriceReason(line, out.Dealers, cells)
			out.Warnings = append(out.Warnings, fmt.Sprintf("Nobody has a comparable price for line %s, %s. %s",
				line.Ref, line.Item, row.NoPrice))
		}
		out.Lines = append(out.Lines, row)
	}

	out.Split = splitAward(out, basis)
	out.Single = singleAward(out, enquiry, basis)
	out.Contrast = contrastAwards(out.Split, out.Single, basis.Currency)
	out.Warnings = append(out.Warnings, basisWarnings(out, enquiry, basis)...)
	return out, nil
}

// validityAt reads a quote's validity window at the comparison date.
//
// A quote is live through the whole of its last day: asked about on the day it
// expires, it is still live, and the day after it is not. A quote with no
// validity window is reported as unknown — never as live.
func validityAt(quote Quote, asOf Date) (state, text string, daysLeft int, haveDays bool) {
	switch {
	case quote.ValidUntil.Zero() && quote.ValidFrom.Zero():
		return ValidityNotStated, "the dealer gave no validity date, so there is nothing to say this offer still stands; ask them before you rely on it", 0, false
	case !quote.ValidFrom.Zero() && asOf.Before(quote.ValidFrom):
		return ValidityNotYet, fmt.Sprintf("this offer does not open until %s", quote.ValidFrom), quote.ValidFrom.DaysUntil(asOf), false
	case quote.ValidUntil.Zero():
		return ValidityNotStated, fmt.Sprintf("the offer opens on %s but no last day was given, so there is nothing to say it still stands", quote.ValidFrom), 0, false
	case asOf.After(quote.ValidUntil):
		days := quote.ValidUntil.DaysUntil(asOf)
		return ValidityExpired, fmt.Sprintf("EXPIRED — this offer ran out on %s, %d %s ago",
			quote.ValidUntil, days, plural(days, "day", "days")), 0, false
	default:
		days := asOf.DaysUntil(quote.ValidUntil)
		return ValidityLive, fmt.Sprintf("live until %s (%d %s left, counting today)",
			quote.ValidUntil, days, plural(days, "day", "days")), days, true
	}
}

func plural(n int, one, many string) string {
	if n == 1 || n == -1 {
		return one
	}
	return many
}

// taxReconcilable reports why a quote cannot be put on the basis's tax footing,
// or "" if it can.
func taxReconcilable(quote Quote, basis Basis) string {
	if quote.TaxBps != TaxNotStated {
		return ""
	}
	if basis.TaxMode == TaxExclusive && quote.TaxIncluded {
		return "the quote is inclusive of tax but does not say at what rate, so the tax cannot be taken out of it to compare before tax; ask the dealer for the rate"
	}
	if basis.TaxMode == TaxInclusive && !quote.TaxIncluded {
		return "the quote is before tax and does not say the rate, so a tax-inclusive figure cannot be worked out; ask the dealer for the rate"
	}
	return ""
}

// deliveryReconcilable reports why a quote cannot be put on the basis's
// delivery footing, or "" if it can.
//
// This is the refusal that matters most. An ex-godown quote with no freight
// figure looks cheapest on a delivered comparison precisely because the freight
// is missing, so treating the missing figure as nought picks the wrong dealer
// every time.
func deliveryReconcilable(quote Quote, basis Basis) string {
	if basis.DeliveryMode == Delivered && !quote.DeliveryIncluded && !quote.DeliveryStated {
		return "the quote is ex-godown and gives no freight figure, so it cannot be set against delivered prices; ask the dealer what delivery to site costs, or compare ex-godown instead"
	}
	if basis.DeliveryMode == ExWorks && quote.DeliveryIncluded {
		return "the quote is delivered to site with the freight inside the rate, and the dealer has not separated it, so it cannot be set against ex-godown prices; compare delivered instead"
	}
	return ""
}

// priceLine works one dealer's rate for one line onto the basis.
func priceLine(line Line, quote Quote, basis Basis, quoteComparable bool) Cell {
	cell := Cell{QuoteID: quote.ID}
	item, found := quote.Item(line.Ref)
	if !found {
		cell.Status = CellNotQuoted
		cell.Reason = "not quoted — this dealer's reply says nothing about this line"
		return cell
	}
	cell.Note = item.Note
	cell.AsQuoted = item.Rate(quote.Currency)
	if item.Declined {
		cell.Status = CellDeclined
		cell.Reason = "the dealer says they cannot supply this line"
		return cell
	}

	conversion, err := ConvertQty(line.Measure(), item.Unit, item.Pack)
	if err != nil {
		cell.Status = CellUnreconcilable
		cell.Reason = err.Error()
		return cell
	}
	cell.Assumption = conversion.Assumption

	if !quoteComparable {
		cell.Status = CellExcluded
		cell.Reason = "this quote is not in the comparison — see the reason on the dealer's column"
		cell.Basis = conversion.Basis
		return cell
	}

	gross := new(big.Rat).Mul(big.NewRat(int64(item.Price), 1), conversion.Qty)
	amount := roundMinor(gross)
	amount, taxNote := onTaxBasis(amount, quote, basis)

	cell.Status = CellQuoted
	cell.Amount = amount
	cell.HaveAmount = true
	cell.Basis = conversion.Basis
	if taxNote != "" {
		cell.Basis += "; " + taxNote
	}
	return cell
}

// onTaxBasis converts an amount onto the basis's tax footing, exactly, and says
// what it did. Callers must have checked taxReconcilable first: a quote that
// needs a rate it does not have never reaches here.
func onTaxBasis(amount Minor, quote Quote, basis Basis) (Minor, string) {
	bps := quote.TaxBps
	switch {
	case basis.TaxMode == TaxExclusive && quote.TaxIncluded:
		// strip: ex = inc * 10000 / (10000 + bps)
		out := roundMinor(new(big.Rat).Mul(big.NewRat(int64(amount), 1), big.NewRat(10000, int64(10000+bps))))
		return out, fmt.Sprintf("%s of tax taken out to compare before tax", bpsText(bps))
	case basis.TaxMode == TaxInclusive && !quote.TaxIncluded:
		out := roundMinor(new(big.Rat).Mul(big.NewRat(int64(amount), 1), big.NewRat(int64(10000+bps), 10000)))
		return out, fmt.Sprintf("%s of tax added to compare inclusive of tax", bpsText(bps))
	case basis.TaxMode == TaxInclusive:
		return amount, "already inclusive of tax"
	default:
		return amount, ""
	}
}

// deliveryOnBasis is the freight to add to this quote's goods total, on the
// basis, with anything the reader has to know about it.
func deliveryOnBasis(quote Quote, basis Basis) (Minor, string) {
	if basis.DeliveryMode == ExWorks {
		return 0, "Freight is NOT in this figure: on an ex-godown basis you are carrying the material yourself, and what that costs is not in any of these totals."
	}
	if quote.DeliveryIncluded {
		return 0, ""
	}
	charge, note := onTaxBasis(quote.DeliveryCharge, quote, basis)
	caveat := fmt.Sprintf("Freight of %s%s is in this total, as a single charge for the whole load.",
		quote.Currency.Symbol(), quote.DeliveryCharge.Decimal())
	if note != "" {
		caveat += " The dealer's stated tax rate was applied to the freight as well as to the goods."
	}
	return charge, caveat
}

// creditAdjustment prices the dealer's payment terms, when the operator has set
// a finance rate. Simple interest, on the delivered total, over the days of
// credit beyond par, on a 365-day year — stated here, in the basis line and in
// the documentation, because there is no single right way to do it and a reader
// is entitled to know which one is in front of them.
//
// With no finance rate set (the default) this returns nought: the terms are
// listed on every column and priced into nothing.
func creditAdjustment(total Minor, creditDays int, basis Basis) Minor {
	if basis.FinanceBps == 0 {
		return 0
	}
	extra := creditDays - basis.CreditRefDays
	if extra == 0 {
		return 0
	}
	value := new(big.Rat).Mul(big.NewRat(int64(total), 1), big.NewRat(int64(basis.FinanceBps), 10000))
	value.Mul(value, big.NewRat(int64(extra), 365))
	return -roundMinor(value)
}

// noPriceReason explains an empty line, which is the most dangerous row on the
// sheet: an untouched line reads as "nobody charges for this" unless something
// says otherwise.
func noPriceReason(line Line, columns []DealerColumn, cells map[string]map[string]Cell) string {
	notQuoted, declined, unreconcilable, excluded := 0, 0, 0, 0
	for _, column := range columns {
		switch cells[column.QuoteID][line.Ref].Status {
		case CellNotQuoted:
			notQuoted++
		case CellDeclined:
			declined++
		case CellUnreconcilable:
			unreconcilable++
		case CellExcluded:
			excluded++
		}
	}
	parts := []string{}
	if notQuoted > 0 {
		parts = append(parts, fmt.Sprintf("%d left it out of their reply", notQuoted))
	}
	if declined > 0 {
		parts = append(parts, fmt.Sprintf("%d said they cannot supply it", declined))
	}
	if unreconcilable > 0 {
		parts = append(parts, fmt.Sprintf("%d quoted it on a basis that cannot be reconciled with your line", unreconcilable))
	}
	if excluded > 0 {
		parts = append(parts, fmt.Sprintf("%d are in quotes that are not in this comparison", excluded))
	}
	if len(parts) == 0 {
		return "No dealer has been asked about it yet."
	}
	return "Of the quotes on this enquiry, " + strings.Join(parts, ", ") + "."
}

// basisWarnings are the things a reader of a correct comparison still has to be
// told.
func basisWarnings(out Comparison, enquiry RFQ, basis Basis) []string {
	warnings := []string{}
	if out.QuotesTotal == 0 {
		return append(warnings, "No quotes have been recorded on this enquiry yet. Nothing below is a price.")
	}
	if excluded := out.QuotesTotal - out.QuotesComparable; excluded > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"%d of %d quotes are NOT in this comparison and are listed with the reason underneath. They are not cheap or dear; they are not comparable.",
			excluded, out.QuotesTotal))
	}

	// Different tax rates between dealers: on an ex-tax basis the ranking is
	// right and the cash is not.
	rates := map[int]bool{}
	for _, column := range out.Dealers {
		if !column.Comparable {
			continue
		}
		for _, quote := range enquiry.Quotes {
			if quote.ID == column.QuoteID && quote.TaxBps != TaxNotStated {
				rates[quote.TaxBps] = true
			}
		}
	}
	if basis.TaxMode == TaxExclusive && len(rates) > 1 {
		list := make([]string, 0, len(rates))
		for bps := range rates {
			list = append(list, bpsText(bps))
		}
		sort.Strings(list)
		warnings = append(warnings, fmt.Sprintf(
			"These quotes state different tax rates (%s). Before tax they rank by the goods price, which is the right comparison if you recover the tax — but the money leaving your account differs. Switch the basis to tax-inclusive to see that.",
			strings.Join(list, " and ")))
	}

	incomplete := []string{}
	for _, column := range out.Dealers {
		if column.Comparable && !column.Complete {
			incomplete = append(incomplete, fmt.Sprintf("%s (%d of %d lines)",
				column.DealerName, column.LinesQuoted, len(enquiry.Lines)))
		}
	}
	if len(incomplete) > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"%s did not price the whole list, so their total is not a price for your basket and they cannot win the single-dealer award.",
			strings.Join(incomplete, ", ")))
	}
	if basis.DeliveryMode == ExWorks {
		warnings = append(warnings, "This comparison is ex-godown: no freight is in any of these figures, and freight is often what decides a split award.")
	}
	return warnings
}
