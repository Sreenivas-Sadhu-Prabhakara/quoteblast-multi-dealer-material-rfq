package rfq

import (
	"fmt"
	"strconv"
	"strings"
)

// THE REPLY FORMAT LIVES IN THIS FILE AND NOWHERE ELSE.
//
// QBQ1 is **this tool's own working format**. It is not a standard, it is not
// published by anybody, and no dealer, trade body or authority has agreed to
// it. It exists because a reply typed into WhatsApp as free text has to be read
// back by something, and a format a human can type by hand in a chat window is
// the only format that works when the other end has no software at all.
//
// Everything about reading and writing it — the tag, the keys, the line form —
// is here, so there is one place to change if the format changes, and the tag
// says which version a block was written under.
//
// There is no server. Nothing is submitted anywhere. The contractor sends the
// block, the dealer types the figures into their reply, and the contractor
// pastes what came back into this tool, which reads it and says loudly what it
// could not read.
const (
	// FormatTag is the first line of every reply block.
	FormatTag = "QBQ1"
	// FormatName is what to call it on screen.
	FormatName = "QBQ1 — this tool's own reply format"
)

// ReplyTemplate is the block the dealer fills in, with every RFQ line already
// numbered and its unit already stated, so the dealer only has to type rates.
func ReplyTemplate(enquiry RFQ) string {
	var b strings.Builder
	b.WriteString(FormatTag + "\n")
	fmt.Fprintf(&b, "rfq: %s\n", enquiry.ID)
	b.WriteString("dealer: <your firm's name>\n")
	fmt.Fprintf(&b, "currency: %s\n", enquiry.Currency)
	b.WriteString("tax: <e.g. 18% extra, or 18% included>\n")
	b.WriteString("delivery: <included, or extra 1500, or ex-godown>\n")
	b.WriteString("terms: <e.g. advance, or 30 days>\n")
	b.WriteString("valid: <e.g. until 2026-12-20, or 7 days>\n")
	for _, line := range enquiry.Lines {
		per := "per " + line.Unit
		if size := line.Pack.Describe(); size != "" {
			per += " of " + size
		}
		fmt.Fprintf(&b, "%s: <rate> %s   (%s, %s)\n", line.Ref, per, line.Item, line.Describe())
	}
	b.WriteString("note: <anything else>\n")
	return b.String()
}

// ParsedReply is what came out of a pasted block: the quote, anything the
// parser had to take as read, and the enquiry the block says it answers.
type ParsedReply struct {
	Quote     Quote
	RFQID     string
	Dealer    string
	Warnings  []string
	HadFormat bool
}

// ParseReply reads a dealer's reply block against the enquiry it answers.
//
// It is deliberately loud. Every line it cannot read is an error that names the
// line number and the text, because a reply half-read is worse than a reply not
// read: the half that was dropped looks exactly like a dealer who did not quote.
func ParseReply(enquiry RFQ, text string) (ParsedReply, error) {
	out := ParsedReply{
		Quote: Quote{
			Currency: enquiry.Currency,
			TaxBps:   TaxNotStated,
			Source:   "pasted reply",
			Items:    []QuoteItem{},
		},
		Warnings: []string{},
	}
	refs := enquiry.LineRefs()

	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	started := false
	notes := []string{}
	for number, raw := range lines {
		line := strings.TrimSpace(raw)
		line = strings.TrimPrefix(line, ">") // WhatsApp quotes a message with >
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !started {
			if strings.EqualFold(line, FormatTag) {
				started, out.HadFormat = true, true
				continue
			}
			// Tolerate a block pasted without its first line, but say so, and
			// only once we have seen something that looks like a key.
			if !strings.Contains(line, ":") {
				return out, fmt.Errorf("line %d, %q: this does not look like a %s reply block. The first line should read %s",
					number+1, truncate(line), FormatTag, FormatTag)
			}
			out.Warnings = append(out.Warnings, fmt.Sprintf(
				"The pasted text did not start with %s, so it may not be a reply to this enquiry at all. Check every figure below against what the dealer actually sent.", FormatTag))
			started = true
		}

		key, value, found := strings.Cut(line, ":")
		if !found {
			return out, fmt.Errorf("line %d, %q: every line of a reply block is \"something: value\"", number+1, truncate(line))
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		// The template carries bracketed hints; a dealer who left one in has
		// not answered that key.
		if strings.HasPrefix(value, "<") || value == "" {
			continue
		}
		value = stripTrailingComment(value)

		switch key {
		case "rfq":
			out.RFQID = value
			if enquiry.ID != "" && !strings.EqualFold(value, enquiry.ID) {
				return out, fmt.Errorf("line %d: this reply answers enquiry %s, and you are recording it against %s. Open the right enquiry, or ask the dealer which one they priced",
					number+1, value, enquiry.ID)
			}
		case "dealer":
			out.Dealer = value
		case "currency":
			currency, err := ParseCurrency(value, "")
			if err != nil {
				return out, fmt.Errorf("line %d: %w", number+1, err)
			}
			out.Quote.Currency = currency
		case "tax":
			bps, included, err := parseTax(value)
			if err != nil {
				return out, fmt.Errorf("line %d: %w", number+1, err)
			}
			out.Quote.TaxBps, out.Quote.TaxIncluded = bps, included
		case "delivery", "freight":
			included, stated, charge, err := parseDelivery(value)
			if err != nil {
				return out, fmt.Errorf("line %d: %w", number+1, err)
			}
			out.Quote.DeliveryIncluded, out.Quote.DeliveryStated, out.Quote.DeliveryCharge = included, stated, charge
		case "terms", "payment":
			days, note := parseTerms(value)
			out.Quote.CreditDays, out.Quote.TermsNote = days, note
		case "valid", "validity":
			from, until, err := parseValidity(value, out.Quote.ReceivedOn)
			if err != nil {
				return out, fmt.Errorf("line %d: %w", number+1, err)
			}
			out.Quote.ValidFrom, out.Quote.ValidUntil = from, until
		case "note", "notes", "remark", "remarks":
			notes = append(notes, value)
		default:
			ref := strings.TrimSpace(strings.TrimPrefix(key, "line"))
			if !refs[ref] {
				return out, fmt.Errorf("line %d, %q: this enquiry has no line %q. Its lines are %s",
					number+1, truncate(line), ref, strings.Join(sortedRefs(enquiry), ", "))
			}
			rfqLine, _ := enquiry.Line(ref)
			item, warning, err := parseQuoteLine(ref, value, rfqLine)
			if err != nil {
				return out, fmt.Errorf("line %d, %q: %w", number+1, truncate(raw), err)
			}
			if warning != "" {
				out.Warnings = append(out.Warnings, warning)
			}
			out.Quote.Items = append(out.Quote.Items, item)
		}
	}

	if !started {
		return out, fmt.Errorf("there is nothing here to read. Paste the dealer's whole reply, starting at the %s line", FormatTag)
	}
	out.Quote.Note = strings.Join(notes, " · ")
	if len(out.Quote.Items) == 0 {
		return out, fmt.Errorf("the reply has no rates in it. Every rate line looks like \"1: 380 per bag of 50 kg\"")
	}

	quoted := map[string]bool{}
	for _, item := range out.Quote.Items {
		quoted[item.Ref] = true
	}
	silent := []string{}
	for _, line := range enquiry.Lines {
		if !quoted[line.Ref] {
			silent = append(silent, line.Ref)
		}
	}
	if len(silent) > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf(
			"The reply says nothing about %s %s. %s will show as NOT QUOTED on the comparison — never as nought.",
			plural(len(silent), "line", "lines"), strings.Join(silent, ", "),
			plural(len(silent), "That line", "Those lines")))
	}
	if out.Quote.ValidUntil.Zero() {
		out.Warnings = append(out.Warnings, "The reply gives no validity date. Until you enter one, this quote stays out of every comparison: nothing in it says the offer still stands.")
	}
	if out.Quote.TaxBps == TaxNotStated {
		out.Warnings = append(out.Warnings, "The reply says nothing about tax. Ask the dealer whether their rates are before or after it — a comparison cannot be struck without knowing.")
	}
	if !out.Quote.DeliveryIncluded && !out.Quote.DeliveryStated {
		out.Warnings = append(out.Warnings, "The reply does not say whether delivery is included or what it costs. On a delivered comparison this quote will be left out until it does.")
	}
	return out, nil
}

// parseQuoteLine reads "380 per bag of 50 kg", "62000 per t", "no", "-".
func parseQuoteLine(ref, value string, line Line) (QuoteItem, string, error) {
	item := QuoteItem{Ref: ref}
	lowered := strings.ToLower(value)
	for _, no := range []string{"no", "-", "nil", "none", "cannot supply", "can not supply", "not available", "na", "n/a", "out of stock"} {
		if lowered == no {
			item.Declined = true
			return item, "", nil
		}
	}

	rest := value
	var packText string
	if before, after, found := cutFold(rest, " of "); found {
		rest, packText = before, after
	}
	var unitText string
	if before, after, found := cutFold(rest, " per "); found {
		rest, unitText = before, after
	} else if before, after, found := cutFold(rest, "/"); found {
		rest, unitText = before, after
	}

	price, err := ParseMinor(rest)
	if err != nil {
		return item, "", fmt.Errorf("%w. A rate line looks like \"%s: 380 per %s\"", err, ref, line.Unit)
	}
	if price <= 0 {
		return item, "", fmt.Errorf("a rate of %s is not a rate. If the dealer cannot supply this line, write \"%s: no\" — never nought",
			price.Decimal(), ref)
	}
	item.Price = price

	warning := ""
	if strings.TrimSpace(unitText) == "" {
		item.Unit = line.Unit
		item.Pack = line.Pack
		warning = fmt.Sprintf(
			"Line %s gave a rate of %s with no unit, so YOUR line's own unit (%s) was taken. Check the dealer meant that and not something else.",
			ref, price.Decimal(), line.Describe())
		item.Note = fmt.Sprintf("unit not stated in the reply; read as per %s", line.Unit)
		return item, warning, nil
	}
	unit, err := ParseUnit(unitText)
	if err != nil {
		return item, "", err
	}
	item.Unit = unit.Code

	if packText = strings.TrimSpace(packText); packText != "" {
		fields := strings.Fields(packText)
		if len(fields) < 2 {
			return item, "", fmt.Errorf("%q does not say what one %s holds; write it as \"of 50 kg\"", packText, unit.Code)
		}
		packQty, err := ParseQty(fields[0])
		if err != nil {
			return item, "", fmt.Errorf("the pack size: %w", err)
		}
		packUnit, err := ParseUnit(strings.Join(fields[1:], " "))
		if err != nil {
			return item, "", fmt.Errorf("the pack size: %w", err)
		}
		item.Pack = &Pack{Qty: packQty, Unit: packUnit.Code}
	}
	if err := item.Validate(); err != nil {
		return item, "", err
	}
	return item, warning, nil
}

// parseTax reads "18% extra", "18% included", "incl 18%", "none", "nil".
func parseTax(value string) (bps int, included bool, err error) {
	lowered := strings.ToLower(value)
	switch strings.TrimSpace(lowered) {
	case "none", "nil", "no tax", "exempt", "0", "0%":
		return 0, false, nil
	case "not stated", "unknown", "?":
		return TaxNotStated, false, nil
	}
	for _, mark := range []string{"included", "inclusive", "incl", "inc", "all in", "all-in"} {
		if strings.Contains(lowered, mark) {
			included = true
			lowered = strings.ReplaceAll(lowered, mark, " ")
		}
	}
	for _, mark := range []string{"extra", "exclusive", "excl", "plus", "additional", "on top", "+"} {
		lowered = strings.ReplaceAll(lowered, mark, " ")
	}
	for _, mark := range []string{"gst", "vat", "tax", "%", "of"} {
		lowered = strings.ReplaceAll(lowered, mark, " ")
	}
	fields := strings.Fields(lowered)
	if len(fields) == 0 {
		if included {
			return TaxNotStated, true, nil
		}
		return TaxNotStated, false, nil
	}
	rate, err := ParseMinor(fields[0]) // percent with up to two decimals = basis points
	if err != nil {
		return 0, false, fmt.Errorf("%q is not a tax rate. Write it as \"18%% extra\" or \"18%% included\"", value)
	}
	if rate < 0 || rate > 10000 {
		return 0, false, fmt.Errorf("%q is not a tax rate this tool will use", value)
	}
	return int(rate), included, nil
}

// parseDelivery reads "included", "extra 1500", "ex-godown", "ex-godown 1500".
func parseDelivery(value string) (included, stated bool, charge Minor, err error) {
	lowered := strings.ToLower(value)
	for _, mark := range []string{"included", "inclusive", "incl", "free", "delivered", "to site", "door"} {
		if strings.Contains(lowered, mark) {
			return true, false, 0, nil
		}
	}
	cleaned := lowered
	for _, mark := range []string{"extra", "additional", "ex-godown", "ex godown", "ex-works", "ex works", "exw", "plus", "freight", "transport", "charges", "charge", "rs", "+", "per load", "per trip"} {
		cleaned = strings.ReplaceAll(cleaned, mark, " ")
	}
	fields := strings.Fields(cleaned)
	if len(fields) == 0 {
		// The dealer said freight is extra but not how much. That is exactly
		// the state this tool refuses to compare, so it is recorded as it is.
		return false, false, 0, nil
	}
	amount, err := ParseMinor(fields[0])
	if err != nil {
		return false, false, 0, fmt.Errorf("%q does not say what delivery costs. Write \"included\", or \"extra 1500\", or \"ex-godown\" if they have not said", value)
	}
	if amount < 0 {
		return false, false, 0, fmt.Errorf("freight cannot be a negative amount")
	}
	return false, true, amount, nil
}

// parseTerms reads "30 days", "advance", "cash on delivery", keeping whatever
// it could not turn into a number of days as a note.
func parseTerms(value string) (days int, note string) {
	lowered := strings.ToLower(value)
	for _, field := range strings.Fields(lowered) {
		trimmed := strings.TrimSuffix(strings.TrimSuffix(field, "days"), "day")
		if n, err := strconv.Atoi(strings.TrimSpace(trimmed)); err == nil && n >= 0 && n <= 3650 {
			return n, value
		}
	}
	return 0, value
}

// parseValidity reads "2026-12-08 to 2026-12-18", "until 2026-12-18",
// "2026-12-18", "7 days".
func parseValidity(value string, receivedOn Date) (from, until Date, err error) {
	lowered := strings.ToLower(strings.TrimSpace(value))
	if before, after, found := strings.Cut(lowered, " to "); found {
		from, err = ParseDate(strings.TrimSpace(before))
		if err != nil {
			return Date{}, Date{}, err
		}
		until, err = ParseDate(strings.TrimSpace(after))
		if err != nil {
			return Date{}, Date{}, err
		}
		if !from.Zero() && !until.Zero() && until.Before(from) {
			return Date{}, Date{}, fmt.Errorf("%q ends before it starts", value)
		}
		return from, until, nil
	}
	cleaned := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(lowered, "until"), "upto"))
	cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, "up to"))
	cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, "valid"))
	if fields := strings.Fields(cleaned); len(fields) == 2 && (fields[1] == "days" || fields[1] == "day") {
		n, convErr := strconv.Atoi(fields[0])
		if convErr != nil || n < 0 || n > 3650 {
			return Date{}, Date{}, fmt.Errorf("%q is not a number of days", value)
		}
		start := receivedOn
		if start.Zero() {
			start = Today()
		}
		return start, start.AddDays(n), nil
	}
	until, err = ParseDate(cleaned)
	if err != nil {
		return Date{}, Date{}, fmt.Errorf("%q is not a validity. Write \"until 2026-12-20\", or \"2026-12-10 to 2026-12-20\", or \"7 days\"", value)
	}
	return Date{}, until, nil
}

// cutFold is strings.Cut on a separator matched without regard to case.
func cutFold(s, sep string) (before, after string, found bool) {
	index := strings.Index(strings.ToLower(s), strings.ToLower(sep))
	if index < 0 {
		return s, "", false
	}
	return s[:index], s[index+len(sep):], true
}

// stripTrailingComment drops the "(cement, 250 bags of 50 kg)" the template puts
// on each line so a dealer can tell which line is which.
func stripTrailingComment(value string) string {
	if index := strings.LastIndex(value, "("); index > 0 && strings.HasSuffix(strings.TrimSpace(value), ")") {
		return strings.TrimSpace(value[:index])
	}
	return value
}

func truncate(s string) string {
	if len(s) <= 60 {
		return s
	}
	return s[:57] + "..."
}

func sortedRefs(enquiry RFQ) []string {
	out := make([]string, 0, len(enquiry.Lines))
	for _, line := range enquiry.Lines {
		out = append(out, line.Ref)
	}
	return out
}
