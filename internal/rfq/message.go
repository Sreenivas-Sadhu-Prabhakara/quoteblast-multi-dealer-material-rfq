package rfq

import (
	"fmt"
	"net/url"
	"strings"
)

// This tool sends nothing.
//
// It has no account with WhatsApp, no SMS gateway, no mail server and no
// outbound network connection of any kind. What it does is write the message
// and hand it to the contractor: a block of text to copy, and a link that opens
// WhatsApp or the messaging app ON THEIR OWN PHONE OR COMPUTER with the message
// already typed, for them to read and press send on themselves.
//
// Nothing in this tool is ever recorded as sent because the tool prepared it.
// An enquiry is "prepared" until the contractor says, in the interface, that
// they sent it — and even then "sent" means only that they said so.

// Prepared is the message for one dealer, in every form the contractor can use
// it: text to read, text to copy, and links that open their own apps.
type Prepared struct {
	DealerID   string `json:"dealerId"`
	DealerName string `json:"dealerName"`
	Phone      string `json:"phone"`
	Message    string `json:"message"`
	Template   string `json:"template"`
	WhatsApp   string `json:"whatsapp"`
	SMS        string `json:"sms"`
	Mail       string `json:"mail"`
	PhoneNote  string `json:"phoneNote"`
	State      string `json:"state"`
	StateNote  string `json:"stateNote"`
	SentOn     Date   `json:"sentOn"`
	Channel    string `json:"channel"`
}

// RFQMessage is the enquiry written out as a message a dealer can read in a
// chat window, with the reply block at the end for them to fill in.
func RFQMessage(enquiry RFQ, business string, dealerName string) string {
	var b strings.Builder
	if dealerName != "" {
		fmt.Fprintf(&b, "To %s\n", dealerName)
	}
	fmt.Fprintf(&b, "ENQUIRY %s", enquiry.ID)
	if enquiry.Title != "" {
		fmt.Fprintf(&b, " — %s", enquiry.Title)
	}
	b.WriteString("\n")
	if enquiry.Site != "" {
		fmt.Fprintf(&b, "Delivery to: %s\n", enquiry.Site)
	}
	if !enquiry.NeedBy.Zero() {
		fmt.Fprintf(&b, "Required by: %s\n", enquiry.NeedBy)
	}
	fmt.Fprintf(&b, "Rates wanted in: %s\n", enquiry.Currency)
	b.WriteString("\nMATERIALS\n")
	for _, line := range enquiry.Lines {
		fmt.Fprintf(&b, "%s. %s", line.Ref, line.Item)
		if line.Spec != "" {
			fmt.Fprintf(&b, " (%s)", line.Spec)
		}
		fmt.Fprintf(&b, " — %s\n", line.Describe())
	}
	if enquiry.Notes != "" {
		fmt.Fprintf(&b, "\n%s\n", enquiry.Notes)
	}
	b.WriteString("\nPlease state for every rate: whether tax is included and at what rate, whether delivery to site is included or what it costs, your payment terms, and how long the rates hold good. Rates on different bases cannot be compared.\n")
	b.WriteString("\nReply by copying the block below and filling in the figures:\n\n")
	b.WriteString(ReplyTemplate(enquiry))
	if business != "" {
		fmt.Fprintf(&b, "\n— %s\n", business)
	}
	return b.String()
}

// WhatsAppLink is a wa.me link that opens WhatsApp on the contractor's own
// device with the message already typed. Opening it is something they do; this
// tool never calls wa.me and never could.
//
// It returns an empty link and a note when the number cannot be put into the
// international form wa.me needs, rather than producing a link that would open
// a chat with the wrong person.
func WhatsAppLink(phone, dialCode, message string) (string, string) {
	digits, note := internationalNumber(phone, dialCode)
	if digits == "" {
		return "", note
	}
	return "https://wa.me/" + digits + "?text=" + url.QueryEscape(message), note
}

// SMSLink opens the messaging app with the message typed. Long enquiries will
// be split into several texts by the phone, which is the phone's business.
func SMSLink(phone, message string) string {
	trimmed := strings.TrimSpace(phone)
	if trimmed == "" {
		return ""
	}
	return "sms:" + url.PathEscape(compactNumber(trimmed)) + "?&body=" + url.QueryEscape(message)
}

// MailLink opens the mail client with the enquiry in the body.
func MailLink(email, subject, message string) string {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" || !strings.Contains(trimmed, "@") {
		return ""
	}
	return "mailto:" + url.PathEscape(trimmed) + "?subject=" + url.QueryEscape(subject) + "&body=" + url.QueryEscape(message)
}

// internationalNumber turns the number as the contractor typed it into the
// digits-only international form, using the dialling code they set for their
// market where the number is plainly a local one.
//
// It guesses nothing it cannot explain: where the result had a dialling code
// added, the note says so, and the interface shows that note beside the link.
func internationalNumber(phone, dialCode string) (string, string) {
	compact := compactNumber(phone)
	if compact == "" {
		return "", "This dealer has no phone number on file, so there is no WhatsApp link to open. Add one, or send the enquiry another way."
	}
	code := onlyDigits(dialCode)
	if strings.HasPrefix(compact, "+") {
		digits := onlyDigits(compact)
		if len(digits) < 8 {
			return "", fmt.Sprintf("%q is too short to be an international number. Correct it on the dealer, or copy the message and send it by hand.", phone)
		}
		return digits, ""
	}
	digits := onlyDigits(compact)
	if strings.HasPrefix(digits, "0") {
		digits = strings.TrimLeft(digits, "0")
	}
	if len(digits) < 7 {
		return "", fmt.Sprintf("%q does not look like a phone number. Correct it on the dealer, or copy the message and send it by hand.", phone)
	}
	if code == "" {
		return "", fmt.Sprintf("%q has no country code and no dialling code is set, so a WhatsApp link cannot be built. Set your dialling code under settings, or write the number as +91... / +63...", phone)
	}
	if strings.HasPrefix(digits, code) && len(digits) > len(code)+7 {
		return digits, ""
	}
	return code + digits, fmt.Sprintf("The number was written without a country code, so %s was put in front of it: the link opens a chat with +%s%s. Check that is right before you send.",
		code, code, digits)
}

func compactNumber(phone string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r == '+':
			return r
		}
		return -1
	}, strings.TrimSpace(phone))
}

func onlyDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// StateNote says in plain words what an invite state means, so nothing on the
// screen can be read as "the tool sent it".
func StateNote(state string) string {
	switch state {
	case StateReplied:
		return "A reply has been recorded against this dealer. Nothing was received automatically — somebody entered it."
	case StateSent:
		return "You marked this as sent. This tool did not send it and has no way of knowing whether it arrived."
	case StateDeclined:
		return "You recorded that this dealer is not quoting."
	default:
		return "Prepared, NOT sent. The message is ready for you to send from your own phone or computer."
	}
}
