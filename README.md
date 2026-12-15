# QuoteBlast — Multi-Dealer Material RFQ

Send one material list to every dealer you deal with, record what comes back **however it comes back**, and put all of it onto **one stated basis** before you compare any of it.

A contractor pricing a slab rings five dealers. One quotes cement at ₹380 a bag inclusive of tax, delivered. The next quotes ₹300 a bag before tax, ex-godown, freight to follow. The third quotes ₹7.40 a kilogramme. The fourth quotes per bag — of forty-three kilogrammes, not fifty. Setting those four numbers side by side does not produce a comparison. It produces a recommendation to the wrong dealer.

This tool normalises them explicitly, prints the basis on every figure, and **refuses to compare two quotes whose basis cannot be reconciled** rather than guessing at the difference.

It runs on your own machine, serves a small web interface from the binary itself, and stores everything in one local JSON file. **It sends nothing.**

## What it does

- **A material list you send once.** Lines with a quantity, a unit and — where you buy by the bag, box, bundle or trip — what one of those holds. The tool writes the enquiry as a message, with a reply block the dealer fills in.
- **No dealer login, and no fake one either.** There is no server here. The enquiry goes out on *your* WhatsApp, *your* messaging app or *your* email, from a link this tool prepares and you press. A dealer replies in the same chat, you paste what they sent, and the tool reads it and says loudly what it could not read. A rate read out over the phone is typed in the same form and marked as a phone quote.
- **Prepared, sent and replied are three different states.** A message this tool wrote is *prepared* and nothing more. *Sent* means you said you sent it. *Replied* is not something you can set at all: it appears when a quote actually exists, so nothing can read as replied with no reply behind it.
- **The comparison, on one basis.** Every quote is put onto the same footing — before tax or inclusive of it, delivered to site or ex-godown, in one currency, as at one date — and that basis is printed above every figure it produced.
- **Both award shapes.** The cheapest price on every line (split between dealers) and the cheapest whole basket from one dealer are different answers, and both are legitimate. The tool shows both with their assumptions. A split award frequently loses once each dealer's freight is counted once.
- **Validity, tracked.** Every quote carries the days it holds good for. A quote is live through the whole of its last day and expired the day after. An expired quote reads **EXPIRED** and is kept out of the ranking; it is never quietly included.

### What a comparison looks like

```
Compared before tax, delivered to site with freight counted, in INR,
payment terms listed but not priced, as at 2026-12-15.

                     Anand Building Materials   Bharath Traders    Chetan Steel
                     live, 7 days               live, LAST DAY     live, 4 days
                     18% tax extra              18% tax extra      28% INCLUSIVE
                     ex-godown, freight 1500    ex-godown, 4500    ex-godown, NO FIGURE

1 cement 250 bags     ₹95,000.00                ₹92,441.86         QUOTE EXCLUDED
    of 50 kg          ₹380.00 per bag of 50 kg  ₹318.00 per 43 kg bag
                                                assumed: their bag holds 43 kg,
                                                converted through kg
2 TMT 12 mm, 2 t      ₹124,000.00               ₹128,000.00        QUOTE EXCLUDED
3 tile, 100 sq m      ₹45,000.00                ₹47,000.00         NOT QUOTED

Goods                 ₹264,000.00               ₹267,441.86        no total
Freight               ₹1,500.00                 ₹4,500.00          no total
TOTAL                 ₹265,500.00               ₹271,941.86        no total

Split award   ₹267,441.86   cement from Bharath, the rest from Anand
Single dealer ₹265,500.00   everything from Anand  ← ₹1,941.86 cheaper

The split wins ₹2,558.14 on the goods and gives back ₹4,500.00 in freight,
because 2 dealers each charge their own.

Chetan Steel is NOT in the comparison: the quote is ex-godown and gives no
freight figure, so it cannot be set against delivered prices.
```

Nobody reading that sheet can mistake a missing figure for a cheap one.

## Who it's for

Contractors, builders, estimators and site engineers in **India** and the **Philippines** who buy cement, steel, sand, aggregate, tile, pipe, paint and timber from the same handful of dealers, and who lose money two ways: by comparing quotes that were never on the same basis, and by letting a good rate run out while the file sat on somebody's desk.

Companion tools, which this one deliberately does not duplicate:

| For | Use |
| --- | --- |
| Quoting your **own client** for a job | [QuickQuote — contractor quotation builder](https://sreenivas-sadhu-prabhakara.github.io/quickquote-contractor-quotation-builder/) |
| Checking what **actually turned up** against the challan | [GateReco — delivery challan reconciliation](https://sreenivas-sadhu-prabhakara.github.io/gatereco-delivery-challan-reconciliation/) |

QuoteBlast is the step in between: getting the prices in and choosing who to buy from.

## The rules it implements

There is no statute behind a material enquiry, and this tool therefore **asserts no tax rate, no freight rate, no validity period and no payment term**. Every one of those comes off a quote somebody sent you. What it does implement is arithmetic, and the arithmetic is stated:

| Rule the tool implements | Where it comes from | Where it lives |
| --- | --- | --- |
| Money is held as whole paise or centavos, never as a binary fraction | Arithmetic: 0.1 + 0.2 must be 0.3 on an invoice | `internal/rfq/money.go` |
| Rounding is **half away from zero**, applied once per figure; a total is the sum of the rounded figures above it | Stated here, in the interface and in the docs | `roundMinor` in `money.go` |
| Quantities are held as whole thousandths of their unit | Same reason as money | `Qty` in `money.go` |
| A tonne is 1,000 kg · a quintal is 100 kg · a foot is 0.3048 m exactly · a square foot is 0.3048² m² · a cubic foot is 0.3048³ m³ · **a brass is 100 cubic feet** | Exact arithmetic identities, each held as a whole-number ratio | `internal/rfq/units.go` |
| Tax is stripped as `inclusive × 10000 ÷ (10000 + rate in basis points)` and added as the inverse | Arithmetic | `onTaxBasis` in `compare.go` |
| A quote is live **through the whole of its last day** | This tool's own convention, stated everywhere it matters | `validityAt` in `compare.go` |
| A quote with no last day is **not** treated as live | Silence is not a promise | `validityAt` |
| Credit, when you choose to price it, is simple interest on the delivered total over the days beyond par, on a 365-day year | Stated in the basis line on every comparison that uses it; **off by default** | `creditAdjustment` in `compare.go` |
| A quote's validity is flagged urgent 3 days out | This tool's own convention, one named constant | `ExpirySoonDays` in `register.go` |

**The reply format is this tool's own.** The `QBQ1` block a dealer fills in is not a standard, is not published by anybody, and no trade body has agreed to it. It exists because a reply typed into a chat window has to be read back by something. It lives in exactly one file — `internal/rfq/quoteformat.go` — and carries a version tag on its first line. The interface says so where you paste it.

### What it refuses to do

Each of these is reported with the reason, against the dealer's own column, and the quote is kept out of the ranking:

- **A quote in another currency.** This tool holds no exchange rate and will not invent one.
- **A tax-inclusive quote with no stated rate**, on a before-tax comparison. You cannot take out a tax nobody named.
- **An ex-godown quote with no freight figure**, on a delivered comparison. This is the one that matters most: such a quote looks cheapest *precisely because the freight is missing*, so treating the gap as nought picks the wrong dealer every time.
- **A delivered quote with the freight buried in the rate**, on an ex-godown comparison. It cannot be taken back out.
- **A rate per metre against a line in kilogrammes**, or any other pair of units measuring different things.
- **A rate per bag, box or trip where nobody said what one holds**, against a line measured by weight, volume, area or length.

And two things it will not call nought:

- **A line the dealer said nothing about** reads *not quoted*.
- **A line the dealer declined** reads *cannot supply*. They are different facts and are shown differently.

Where the tool does take something as read — a dealer who quoted "per bag" without saying the size, against an RFQ that stated one — it says so on the figure, in words, every time.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o quoteblast-multi-dealer-material-rfq .
./quoteblast-multi-dealer-material-rfq

# or run it straight from the source directory
go run .

# choose a different port or data file
./quoteblast-multi-dealer-material-rfq -addr 127.0.0.1:8137 -data ~/quotes.json
```

Then open <http://127.0.0.1:8080/>. It binds to the loopback address, so it is not reachable from your network unless you deliberately change `-addr`.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Address to listen on. Loopback only. |
| `-data` | `./quoteblast-data.json` | Path to the local data file. |

Run the tests with `go test ./...`. They are where the comparison engine is proved: a dealer quoting a different pack size, a line nobody quoted, tax inclusive against exclusive, two dealers dead level, a unit that cannot be reconciled, and a quote asked about on the exact day it expires.

### Getting started

1. **Dealers** — add the firms you buy from, with a phone number.
2. **Material list** — the lines you want priced. Say what one bag holds.
3. **Prepare & send** — copy the message, or open WhatsApp with it already typed, and send it yourself. Mark it sent when you have.
4. **Record a reply** — paste what came back, or type a phone quote. Check what the tool made of it before you record it.
5. **Compare quotes** — choose the basis and read both awards.

## Where your data is stored

In the single JSON file named by `-data`, holding your enquiries, your dealer list, the quotes you recorded and your settings. The path is printed when the tool starts and shown in the interface. Back it up by copying that one file.

It is written with **owner-only permissions (0600)**, and written atomically — to a temporary file in the same directory, then renamed into place — so an interrupted write cannot corrupt what you already had.

**A dealer's name, phone number and address are personal data about the people who work there.** They are held in that file and nowhere else. **Whoever can read that file can read your whole dealer list and every price they quoted you** — so that is: the owner of the account the tool runs under, anybody with administrator access to the machine, and anybody holding a backup of it. There is no account, no directory and no sharing. No identifier appears in a log line or in any file name the tool writes.

Nothing leaves your machine. The interface is embedded in the binary, the tool binds to loopback, and it makes **no outbound network call of any kind** — no telemetry, no analytics, no update check, no third-party script or font, no SMS gateway, no mail server, and no WhatsApp account. The `wa.me`, `sms:` and `mailto:` links are addresses handed to *your* browser, which opens *your* apps; this tool never follows one.

## Scope and accuracy

- **It knows only what you typed in.** A dealer you did not add cannot appear; a rate typed wrongly stays wrong; a validity date nobody entered means the quote stays out of the comparison.
- **It is not a procurement system.** It places no orders, sends nothing, signs nothing and is connected to no portal, marketplace or payment system.
- **It asserts no rate of tax.** GST in India and VAT in the Philippines vary by material and change. You enter the rate the dealer's own quote states, and the comparison uses that and says so.
- **The unit table is this tool's own**, and every conversion in it is an exact arithmetic identity, not a figure taken from anywhere. A unit it does not know is an error naming the unit — never a silent fall back to "pieces", which would price a tonne of steel as though it were one item.
- **Neither award is advice.** A split award assumes each dealer will honour their rate on a part load and deliver separately; a single-dealer award assumes one dealer can supply the lot on the day. This tool knows nothing about anybody's stock, their last delivery, or whether the site can take three lorries. Both figures are arithmetic, on the stated basis, and nothing more.
- **Comparing is not ordering.** Confirm the rate, the tax, the freight and the delivery date with the dealer before you place anything.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free, offline-first tools for small businesses. MIT licensed.
