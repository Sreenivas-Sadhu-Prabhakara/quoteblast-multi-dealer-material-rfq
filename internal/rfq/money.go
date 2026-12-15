package rfq

import (
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
)

// Currency is the money a quote is written in. There is no exchange rate
// anywhere in this tool and there is not going to be one: two quotes in
// different currencies are not compared, they are refused.
type Currency string

const (
	// INR is the Indian rupee, whose minor unit is the paisa, 100 to a rupee.
	INR Currency = "INR"
	// PHP is the Philippine peso, whose minor unit is the centavo, 100 to a peso.
	PHP Currency = "PHP"
)

// Currencies is every currency this tool handles, in the order the interface
// offers them.
func Currencies() []Currency { return []Currency{INR, PHP} }

// Symbol is what the interface puts in front of an amount.
func (c Currency) Symbol() string {
	switch c {
	case INR:
		return "₹"
	case PHP:
		return "₱"
	}
	return ""
}

// MinorName is what a hundredth of this currency is called, printed in the
// interface so the unit of every figure is explicit rather than assumed.
func (c Currency) MinorName() string {
	switch c {
	case INR:
		return "paise"
	case PHP:
		return "centavos"
	}
	return "minor units"
}

// Valid reports whether the currency is one this tool knows.
func (c Currency) Valid() bool { return c == INR || c == PHP }

// ParseCurrency reads a currency code, defaulting an empty string to rupees
// only where a caller has explicitly asked for that by passing a fallback.
func ParseCurrency(raw string, fallback Currency) (Currency, error) {
	trimmed := strings.ToUpper(strings.TrimSpace(raw))
	switch trimmed {
	case "":
		if fallback.Valid() {
			return fallback, nil
		}
		return "", fmt.Errorf("no currency given")
	case "INR", "RS", "RS.", "INR.", "₹":
		return INR, nil
	case "PHP", "PHP.", "PESO", "₱":
		return PHP, nil
	}
	return "", fmt.Errorf("%q is not a currency this tool handles: use INR or PHP", raw)
}

// Minor is an amount of money as a whole number of the currency's minor unit —
// paise or centavos. Every amount in this tool is one of these. Nothing is ever
// held as a binary float, because a rate of 372.10 a bag over 250 bags has to
// come to the same figure every time it is worked out, and a float does not
// promise that.
//
// Minor travels in JSON as a decimal *string* ("372.10"), not as a number. A
// JSON number would be parsed by the browser into the float this type exists to
// avoid, and the string also carries the two decimal places the user typed.
type Minor int64

// MarshalJSON writes the amount as a plain decimal string with two places.
func (m Minor) MarshalJSON() ([]byte, error) { return json.Marshal(m.Decimal()) }

// UnmarshalJSON reads a decimal string, and also a bare JSON number so that a
// hand-edited data file still loads. A number with a fraction is refused
// rather than rounded silently.
func (m *Minor) UnmarshalJSON(raw []byte) error {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "null" {
		*m = 0
		return nil
	}
	if strings.HasPrefix(trimmed, "\"") {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
		parsed, err := ParseMinor(s)
		if err != nil {
			return err
		}
		*m = parsed
		return nil
	}
	parsed, err := ParseMinor(trimmed)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// Decimal renders the amount as a decimal with exactly two places, which is
// how money is written on a quotation. The minor unit is never hidden: 38250
// paise prints as 382.50.
func (m Minor) Decimal() string {
	sign := ""
	v := int64(m)
	if v < 0 {
		sign = "-"
		v = -v
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

// ParseMinor reads a decimal amount written the way it appears on a quotation
// — "372", "372.5", "372.50", "1,24,500.00" — and returns whole minor units.
// More than two decimal places is an error rather than a silent rounding,
// because a rate that needed three places was not a rate in this currency.
func ParseMinor(raw string) (Minor, error) {
	text := strings.TrimSpace(raw)
	text = strings.ReplaceAll(text, ",", "")
	text = strings.ReplaceAll(text, " ", "")
	text = strings.TrimPrefix(text, "₹")
	text = strings.TrimPrefix(text, "₱")
	text = strings.TrimPrefix(strings.TrimPrefix(text, "Rs."), "Rs")
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, fmt.Errorf("no amount given")
	}
	negative := false
	switch text[0] {
	case '-':
		negative, text = true, text[1:]
	case '+':
		text = text[1:]
	}
	whole, frac, hasFrac := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	if hasFrac && len(frac) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places; money here is whole paise or centavos", raw)
	}
	for _, part := range []string{whole, frac} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("%q is not an amount", raw)
			}
		}
	}
	var units int64
	for _, r := range whole {
		units = units*10 + int64(r-'0')
		if units > (1<<62)/100 {
			return 0, fmt.Errorf("%q is larger than this tool will hold", raw)
		}
	}
	cents := int64(0)
	switch len(frac) {
	case 0:
	case 1:
		cents = int64(frac[0]-'0') * 10
	default:
		cents = int64(frac[0]-'0')*10 + int64(frac[1]-'0')
	}
	total := units*100 + cents
	if negative {
		total = -total
	}
	return Minor(total), nil
}

// roundMinor turns an exact rational number of minor units into a whole one.
//
// The rule, stated once here and nowhere else: **half away from zero**. A
// result of 0.5 paise becomes 1, and -0.5 becomes -1. This is the rounding a
// shopkeeper does by hand and the one a supplier's own invoice will usually
// show. It is applied once per figure — each line amount, each tax conversion,
// each freight figure — and totals are the sum of the already-rounded figures,
// so a total always equals the column above it.
func roundMinor(r *big.Rat) Minor {
	if r.IsInt() {
		return Minor(r.Num().Int64())
	}
	negative := r.Sign() < 0
	abs := new(big.Rat).Abs(r)
	// floor(abs) + (1 if remainder >= 1/2)
	quotient := new(big.Int).Quo(abs.Num(), abs.Denom())
	remainder := new(big.Rat).Sub(abs, new(big.Rat).SetInt(quotient))
	if remainder.Cmp(big.NewRat(1, 2)) >= 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	out := quotient.Int64()
	if negative {
		out = -out
	}
	return Minor(out)
}

// Qty is a quantity of material as a whole number of thousandths of its unit,
// so 12.5 bags is 12500 and 0.125 cubic metres is 125. Three decimal places is
// enough for anything sold by the bag, the tonne, the cubic metre or the metre,
// and holding it as an integer means 0.1 + 0.2 is 0.3 here.
//
// Like Minor, Qty travels in JSON as a decimal string. The unit it counts is
// never part of the number: it is a separate field, always, in the data model
// and on the screen.
type Qty int64

// Milli is the quantity in thousandths, for arithmetic inside this package.
func (q Qty) Milli() int64 { return int64(q) }

// Rat is the quantity as an exact rational for conversion arithmetic.
func (q Qty) Rat() *big.Rat { return big.NewRat(int64(q), 1000) }

// MarshalJSON writes the quantity as a decimal string with no trailing zeros.
func (q Qty) MarshalJSON() ([]byte, error) { return json.Marshal(q.Decimal()) }

// UnmarshalJSON reads a decimal string or a bare number.
func (q *Qty) UnmarshalJSON(raw []byte) error {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "null" {
		*q = 0
		return nil
	}
	if strings.HasPrefix(trimmed, "\"") {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
		parsed, err := ParseQty(s)
		if err != nil {
			return err
		}
		*q = parsed
		return nil
	}
	parsed, err := ParseQty(trimmed)
	if err != nil {
		return err
	}
	*q = parsed
	return nil
}

// Decimal renders the quantity without trailing zeros: 250, 12.5, 0.125.
func (q Qty) Decimal() string {
	sign := ""
	v := int64(q)
	if v < 0 {
		sign = "-"
		v = -v
	}
	whole, thou := v/1000, v%1000
	if thou == 0 {
		return fmt.Sprintf("%s%d", sign, whole)
	}
	out := fmt.Sprintf("%s%d.%03d", sign, whole, thou)
	return strings.TrimRight(out, "0")
}

// ParseQty reads a quantity with up to three decimal places. A fourth place is
// an error: a quantity that needed one was not measured in this unit.
func ParseQty(raw string) (Qty, error) {
	text := strings.ReplaceAll(strings.TrimSpace(raw), ",", "")
	text = strings.ReplaceAll(text, " ", "")
	if text == "" {
		return 0, fmt.Errorf("no quantity given")
	}
	negative := false
	switch text[0] {
	case '-':
		negative, text = true, text[1:]
	case '+':
		text = text[1:]
	}
	whole, frac, hasFrac := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	if hasFrac && len(frac) > 3 {
		return 0, fmt.Errorf("%q has more than three decimal places", raw)
	}
	for _, part := range []string{whole, frac} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("%q is not a quantity", raw)
			}
		}
	}
	var units int64
	for _, r := range whole {
		units = units*10 + int64(r-'0')
		if units > (1<<62)/1000 {
			return 0, fmt.Errorf("%q is larger than this tool will hold", raw)
		}
	}
	for len(frac) < 3 {
		frac += "0"
	}
	thousandths := int64(0)
	for _, r := range frac {
		thousandths = thousandths*10 + int64(r-'0')
	}
	total := units*1000 + thousandths
	if negative {
		total = -total
	}
	return Qty(total), nil
}
