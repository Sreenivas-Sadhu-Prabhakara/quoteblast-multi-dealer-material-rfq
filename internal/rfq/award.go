package rfq

import (
	"fmt"
	"sort"
	"strings"
)

// The two shapes an award can take. They are different questions with different
// answers and this tool answers both, because the cheaper one depends entirely
// on things the arithmetic cannot see — whether three deliveries on three days
// suit the site, whether the cheapest dealer on one line is worth a second
// account, whether a part-load attracts a part-load freight rate.
const (
	ShapeSplit  = "split"
	ShapeSingle = "single"
)

// Pick is one line awarded to one dealer.
type Pick struct {
	Ref        string   `json:"ref"`
	Item       string   `json:"item"`
	DealerName string   `json:"dealerName"`
	QuoteID    string   `json:"quoteId"`
	Amount     Minor    `json:"amount"`
	Tied       []string `json:"tied"`
}

// Award is one way of placing the order, with everything it assumes.
type Award struct {
	Shape       string   `json:"shape"`
	Title       string   `json:"title"`
	Possible    bool     `json:"possible"`
	Why         string   `json:"why"`
	Picks       []Pick   `json:"picks"`
	Dealers     []string `json:"dealers"`
	Goods       Minor    `json:"goods"`
	Delivery    Minor    `json:"delivery"`
	Total       Minor    `json:"total"`
	CreditAdj   Minor    `json:"creditAdj"`
	Ranked      Minor    `json:"ranked"`
	Assumptions []string `json:"assumptions"`
	Ties        []string `json:"ties"`
	RunnerUp    string   `json:"runnerUp"`
	RunnerUpGap Minor    `json:"runnerUpGap"`
	HaveRunnerU bool     `json:"haveRunnerUp"`
}

// splitAward takes the cheapest comparable price on every line, whoever it came
// from, and then counts the freight each of those dealers charges — once each,
// which is the whole reason a split award can lose to a single dealer.
func splitAward(out Comparison, basis Basis) Award {
	money := basis.Currency.Symbol()
	award := Award{
		Shape:       ShapeSplit,
		Title:       "Best price on every line, split between dealers",
		Picks:       []Pick{},
		Dealers:     []string{},
		Assumptions: []string{},
		Ties:        []string{},
	}

	byQuote := map[string]DealerColumn{}
	for _, column := range out.Dealers {
		byQuote[column.QuoteID] = column
	}

	missing := []string{}
	perDealerGoods := map[string]Minor{}
	for _, row := range out.Lines {
		if !row.HaveBest {
			missing = append(missing, row.Ref)
			continue
		}
		pick := Pick{Ref: row.Ref, Item: row.Item, Amount: row.BestAmount, Tied: []string{}}
		for _, cell := range row.Cells {
			if !cell.Best {
				continue
			}
			column := byQuote[cell.QuoteID]
			if pick.QuoteID == "" {
				pick.QuoteID, pick.DealerName = cell.QuoteID, column.DealerName
			} else {
				pick.Tied = append(pick.Tied, column.DealerName)
			}
		}
		if len(pick.Tied) > 0 {
			award.Ties = append(award.Ties, fmt.Sprintf("line %s is a dead heat between %s and %s at %s%s each",
				pick.Ref, pick.DealerName, strings.Join(pick.Tied, " and "), money, pick.Amount.Decimal()))
		}
		award.Picks = append(award.Picks, pick)
		award.Goods += pick.Amount
		perDealerGoods[pick.QuoteID] += pick.Amount
	}

	if len(missing) > 0 {
		award.Possible = false
		award.Why = fmt.Sprintf("No split award covers the whole list: nobody has a comparable price for %s %s. The lines below are the best of what you do have, and they are not a complete order.",
			plural(len(missing), "line", "lines"), strings.Join(missing, ", "))
	} else {
		award.Possible = true
	}

	// Freight, once per dealer who wins anything. This is where a split award
	// quietly becomes the dearer one.
	winners := make([]string, 0, len(perDealerGoods))
	for quoteID := range perDealerGoods {
		winners = append(winners, quoteID)
	}
	sort.Slice(winners, func(i, j int) bool {
		return byQuote[winners[i]].DealerName < byQuote[winners[j]].DealerName
	})
	freightCharged := 0
	for _, quoteID := range winners {
		column := byQuote[quoteID]
		award.Dealers = append(award.Dealers, column.DealerName)
		award.Delivery += column.Delivery
		if column.Delivery > 0 {
			freightCharged++
		}
		award.CreditAdj += creditAdjustment(perDealerGoods[quoteID]+column.Delivery, column.CreditDays, basis)
	}
	award.Total = award.Goods + award.Delivery
	award.Ranked = award.Total + award.CreditAdj

	if len(award.Dealers) > 1 {
		award.Assumptions = append(award.Assumptions, fmt.Sprintf(
			"%d separate orders, %d separate deliveries, %d separate payments to chase.",
			len(award.Dealers), len(award.Dealers), len(award.Dealers)))
	}
	if freightCharged > 1 {
		award.Assumptions = append(award.Assumptions, fmt.Sprintf(
			"Each of the %d dealers charging freight charges it once, in full, for their part of the load. A dealer who quoted freight for the whole basket may charge the same amount for a quarter of it — confirm the freight on a part load before you split.",
			freightCharged))
	}
	if basis.DeliveryMode == ExWorks {
		award.Assumptions = append(award.Assumptions, "Ex-godown basis: collecting from several godowns instead of one is not in this figure either.")
	}
	if len(award.Picks) > 0 {
		award.Assumptions = append(award.Assumptions, "Every dealer here can actually supply what they quoted, on the day you need it. This tool knows nothing about anybody's stock.")
	}
	return award
}

// singleAward ranks the dealers who priced the whole list on a basis that can be
// compared, and names the cheapest of them.
func singleAward(out Comparison, enquiry RFQ, basis Basis) Award {
	money := basis.Currency.Symbol()
	award := Award{
		Shape:       ShapeSingle,
		Title:       "Cheapest whole basket from one dealer",
		Picks:       []Pick{},
		Dealers:     []string{},
		Assumptions: []string{},
		Ties:        []string{},
	}

	candidates := []DealerColumn{}
	for _, column := range out.Dealers {
		if column.Comparable && column.Complete {
			candidates = append(candidates, column)
		}
	}
	if len(candidates) == 0 {
		award.Possible = false
		award.Why = whyNoSingleDealer(out, enquiry)
		return award
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Ranked != candidates[j].Ranked {
			return candidates[i].Ranked < candidates[j].Ranked
		}
		return candidates[i].DealerName < candidates[j].DealerName
	})

	winner := candidates[0]
	award.Possible = true
	award.Dealers = []string{winner.DealerName}
	award.Goods = winner.Goods
	award.Delivery = winner.Delivery
	award.Total = winner.Total
	award.CreditAdj = winner.CreditAdj
	award.Ranked = winner.Ranked

	for _, row := range out.Lines {
		for _, cell := range row.Cells {
			if cell.QuoteID == winner.QuoteID && cell.Status == CellQuoted {
				award.Picks = append(award.Picks, Pick{
					Ref: row.Ref, Item: row.Item, DealerName: winner.DealerName,
					QuoteID: winner.QuoteID, Amount: cell.Amount, Tied: []string{},
				})
			}
		}
	}

	for _, other := range candidates[1:] {
		if other.Ranked == winner.Ranked {
			award.Ties = append(award.Ties, other.DealerName)
			continue
		}
		if !award.HaveRunnerU {
			award.RunnerUp, award.RunnerUpGap, award.HaveRunnerU = other.DealerName, other.Ranked-winner.Ranked, true
		}
	}
	if len(award.Ties) > 0 {
		award.Assumptions = append(award.Assumptions, fmt.Sprintf(
			"A dead heat on the total: %s come to exactly the same figure on this basis. Decide it on something this tool cannot see — stock, delivery date, how the last load was.",
			strings.Join(append([]string{winner.DealerName}, award.Ties...), " and ")))
	}
	if award.HaveRunnerU && award.RunnerUpGap*1000 < winner.Ranked*5 {
		award.Assumptions = append(award.Assumptions, fmt.Sprintf(
			"%s is only %s%s behind, under half a per cent of the basket. That is inside the error of anybody's quantity take-off.",
			award.RunnerUp, money, award.RunnerUpGap.Decimal()))
	}
	award.Assumptions = append(award.Assumptions,
		"One order, one delivery, one account, one person to chase.")
	if basis.DeliveryMode == ExWorks {
		award.Assumptions = append(award.Assumptions, "Ex-godown basis: what it costs you to collect is not in this figure.")
	}
	return award
}

// whyNoSingleDealer explains an empty single-dealer award, dealer by dealer,
// rather than leaving the reader with a blank panel to misread.
func whyNoSingleDealer(out Comparison, enquiry RFQ) string {
	if len(out.Dealers) == 0 {
		return "No quotes have been recorded on this enquiry yet."
	}
	parts := []string{}
	for _, column := range out.Dealers {
		switch {
		case !column.Comparable:
			reason := "it cannot be put on this basis"
			if len(column.Reasons) > 0 {
				reason = column.Reasons[0]
			}
			parts = append(parts, fmt.Sprintf("%s — %s", column.DealerName, reason))
		case !column.Complete:
			parts = append(parts, fmt.Sprintf("%s priced %d of the %d lines and left %s out",
				column.DealerName, column.LinesQuoted, len(enquiry.Lines), strings.Join(column.MissingRefs, ", ")))
		}
	}
	return "No single dealer has priced the whole list on a basis that can be compared: " + strings.Join(parts, "; ") + "."
}

// Contrast sets the two award shapes side by side. It is not a verdict: both
// shapes are legitimate orders and the difference between them is usually
// smaller than the things this tool cannot weigh.
type Contrast struct {
	Have        bool   `json:"have"`
	Cheaper     string `json:"cheaper"` // split | single | level
	Difference  Minor  `json:"difference"`
	GoodsGap    Minor  `json:"goodsGap"`
	FreightGap  Minor  `json:"freightGap"`
	Text        string `json:"text"`
	FreightNote string `json:"freightNote"`
}

// contrastAwards compares the two shapes in words, naming where the difference
// comes from — the goods or the freight.
func contrastAwards(split, single Award, currency Currency) Contrast {
	money := currency.Symbol()
	if !split.Possible || !single.Possible {
		return Contrast{}
	}
	out := Contrast{
		Have:       true,
		GoodsGap:   single.Goods - split.Goods,
		FreightGap: split.Delivery - single.Delivery,
	}
	switch {
	case split.Ranked < single.Ranked:
		out.Cheaper, out.Difference = ShapeSplit, single.Ranked-split.Ranked
		out.Text = fmt.Sprintf("Splitting the order across %d dealers comes to %s%s less than the cheapest single dealer, %s.",
			len(split.Dealers), money, out.Difference.Decimal(), single.Dealers[0])
	case single.Ranked < split.Ranked:
		out.Cheaper, out.Difference = ShapeSingle, split.Ranked-single.Ranked
		out.Text = fmt.Sprintf("Taking the whole basket from %s comes to %s%s LESS than splitting it line by line, even though %s does not have the cheapest price on every line.",
			single.Dealers[0], money, out.Difference.Decimal(), single.Dealers[0])
	default:
		out.Cheaper = "level"
		out.Text = fmt.Sprintf("Splitting the order and taking it all from %s come to exactly the same figure on this basis.",
			single.Dealers[0])
	}
	if out.FreightGap > 0 {
		out.FreightNote = fmt.Sprintf("The split wins %s%s on the goods and gives back %s%s in freight, because %d dealers each charge their own.",
			money, out.GoodsGap.Decimal(), money, out.FreightGap.Decimal(), len(split.Dealers))
	} else if out.FreightGap < 0 {
		out.FreightNote = fmt.Sprintf("The split carries %s%s less freight than the single dealer does.", money, (-out.FreightGap).Decimal())
	}
	return out
}
