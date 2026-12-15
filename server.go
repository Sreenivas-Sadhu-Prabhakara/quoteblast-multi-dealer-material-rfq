package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/quoteblast-multi-dealer-material-rfq/internal/rfq"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large; a pasted reply from the longest enquiry is a few kilobytes.
const maxBodyBytes = 2 << 20 // 2 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another tab
	// from reading somebody's dealer list.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/board", s.handleBoard)
	s.mux.HandleFunc("GET /api/rfq", s.handleGetRFQ)
	s.mux.HandleFunc("GET /api/compare", s.handleCompare)
	s.mux.HandleFunc("GET /api/prepared", s.handlePrepared)

	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("PUT /api/dealer", s.handlePutDealer)
	s.mux.HandleFunc("DELETE /api/dealer", s.handleDeleteDealer)
	s.mux.HandleFunc("PUT /api/rfq", s.handlePutRFQ)
	s.mux.HandleFunc("DELETE /api/rfq", s.handleDeleteRFQ)
	s.mux.HandleFunc("PUT /api/invite", s.handlePutInvite)
	s.mux.HandleFunc("DELETE /api/invite", s.handleDeleteInvite)
	s.mux.HandleFunc("PUT /api/quote", s.handlePutQuote)
	s.mux.HandleFunc("DELETE /api/quote", s.handleDeleteQuote)
	s.mux.HandleFunc("POST /api/read-reply", s.handleReadReply)
}

// ---------- reads ----------

type unitInfo struct {
	Code  string  `json:"code"`
	Label string  `json:"label"`
	Dim   rfq.Dim `json:"dim"`
	Pack  bool    `json:"pack"`
	Note  string  `json:"note,omitempty"`
}

type stateResponse struct {
	Today      rfq.Date       `json:"today"`
	DataFile   string         `json:"dataFile"`
	Settings   rfq.Settings   `json:"settings"`
	Dealers    []rfq.Dealer   `json:"dealers"`
	Units      []unitInfo     `json:"units"`
	Currencies []rfq.Currency `json:"currencies"`
	Channels   []string       `json:"channels"`
	Sources    []string       `json:"sources"`
	FormatTag  string         `json:"formatTag"`
	FormatName string         `json:"formatName"`
	SoonDays   int            `json:"soonDays"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:      rfq.Today(),
		DataFile:   s.store.Path(),
		Dealers:    []rfq.Dealer{},
		Units:      []unitInfo{},
		Currencies: rfq.Currencies(),
		Channels:   rfq.Channels,
		Sources:    rfq.Sources,
		FormatTag:  rfq.FormatTag,
		FormatName: rfq.FormatName,
		SoonDays:   rfq.ExpirySoonDays,
	}
	for _, unit := range rfq.AllUnits() {
		out.Units = append(out.Units, unitInfo{Code: unit.Code, Label: unit.Label, Dim: unit.Dim, Pack: unit.Pack, Note: unit.Note})
	}
	s.store.Read(func(register *rfq.Register) {
		out.Settings = register.Settings
		out.Dealers = append(out.Dealers, register.Dealers...)
	})
	writeJSON(w, http.StatusOK, out)
}

type boardResponse struct {
	AsOf rfq.Date       `json:"asOf"`
	Rows []rfq.BoardRow `json:"rows"`
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := boardResponse{AsOf: asOf, Rows: []rfq.BoardRow{}}
	s.store.Read(func(register *rfq.Register) { out.Rows = append(out.Rows, register.Board(asOf)...) })
	writeJSON(w, http.StatusOK, out)
}

// inviteView is an invite with the dealer's name resolved and the state note
// spelled out, so the interface never has to decide what a state means.
type inviteView struct {
	rfq.Invite
	DealerName string `json:"dealerName"`
	Place      string `json:"place"`
	Phone      string `json:"phone"`
	Shown      string `json:"shown"`
	StateNote  string `json:"stateNote"`
}

type quoteView struct {
	rfq.Quote
	DealerName   string `json:"dealerName"`
	TaxText      string `json:"taxText"`
	DeliveryText string `json:"deliveryText"`
	TermsText    string `json:"termsText"`
}

type rfqResponse struct {
	RFQ      rfq.RFQ      `json:"rfq"`
	Invites  []inviteView `json:"invites"`
	Quotes   []quoteView  `json:"quotes"`
	Template string       `json:"template"`
}

func (s *Server) handleGetRFQ(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	var out rfqResponse
	var found bool
	s.store.Read(func(register *rfq.Register) {
		enquiry, ok := register.RFQ(id)
		if !ok {
			return
		}
		found = true
		out.RFQ = enquiry
		out.Template = rfq.ReplyTemplate(enquiry)
		out.Invites, out.Quotes = []inviteView{}, []quoteView{}
		for _, invite := range enquiry.Invites {
			dealer, _ := register.Dealer(invite.DealerID)
			shown := enquiry.InviteState(invite)
			out.Invites = append(out.Invites, inviteView{
				Invite: invite, DealerName: dealer.Name, Place: dealer.Place, Phone: dealer.Phone,
				Shown: shown, StateNote: rfq.StateNote(shown),
			})
		}
		for _, quote := range enquiry.Quotes {
			dealer, _ := register.Dealer(quote.DealerID)
			out.Quotes = append(out.Quotes, quoteView{
				Quote: quote, DealerName: dealer.Name,
				TaxText: quote.TaxText(), DeliveryText: quote.DeliveryText(), TermsText: quote.TermsText(),
			})
		}
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no enquiry %q", id))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	var basis rfq.Basis
	s.store.Read(func(register *rfq.Register) { basis = register.Settings.Basis() })
	basis.AsOf = asOf

	query := r.URL.Query()
	if raw := strings.TrimSpace(query.Get("tax")); raw != "" {
		basis.TaxMode = raw
	}
	if raw := strings.TrimSpace(query.Get("delivery")); raw != "" {
		basis.DeliveryMode = raw
	}
	if raw := strings.TrimSpace(query.Get("currency")); raw != "" {
		currency, err := rfq.ParseCurrency(raw, "")
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		basis.Currency = currency
	}
	for _, field := range []struct {
		name   string
		target *int
	}{{"financeBps", &basis.FinanceBps}, {"creditRefDays", &basis.CreditRefDays}} {
		if raw := strings.TrimSpace(query.Get(field.name)); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a whole number", raw))
				return
			}
			*field.target = value
		}
	}

	var out rfq.Comparison
	var compareErr error
	s.store.Read(func(register *rfq.Register) { out, compareErr = register.Compare(id, basis) })
	if compareErr != nil {
		writeError(w, http.StatusBadRequest, compareErr)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type preparedResponse struct {
	RFQID    string         `json:"rfqId"`
	Messages []rfq.Prepared `json:"messages"`
}

func (s *Server) handlePrepared(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	out := preparedResponse{RFQID: id, Messages: []rfq.Prepared{}}
	var err error
	s.store.Read(func(register *rfq.Register) {
		var messages []rfq.Prepared
		messages, err = register.Prepared(id)
		out.Messages = append(out.Messages, messages...)
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in rfq.Settings
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *rfq.Register) error {
		if err := in.Validate(); err != nil {
			return err
		}
		register.Settings = in
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutDealer(w http.ResponseWriter, r *http.Request) {
	var in rfq.Dealer
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved rfq.Dealer
	if err := s.store.Write(func(register *rfq.Register) error {
		var err error
		saved, err = register.PutDealer(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteDealer(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(register *rfq.Register) error { return register.RemoveDealer(id) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

func (s *Server) handlePutRFQ(w http.ResponseWriter, r *http.Request) {
	var in rfq.RFQ
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved rfq.RFQ
	if err := s.store.Write(func(register *rfq.Register) error {
		var err error
		saved, err = register.PutRFQ(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteRFQ(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(register *rfq.Register) error { return register.RemoveRFQ(id) }); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

type inviteRequest struct {
	RFQID    string   `json:"rfqId"`
	DealerID string   `json:"dealerId"`
	State    string   `json:"state"`
	Channel  string   `json:"channel"`
	SentOn   rfq.Date `json:"sentOn"`
	Note     string   `json:"note"`
}

func (s *Server) handlePutInvite(w http.ResponseWriter, r *http.Request) {
	var in inviteRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved rfq.Invite
	if err := s.store.Write(func(register *rfq.Register) error {
		var err error
		saved, err = register.SetInvite(in.RFQID, in.DealerID, in.State, in.Channel, in.SentOn, in.Note)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteInvite(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	rfqID := strings.TrimSpace(query.Get("rfq"))
	dealerID := strings.TrimSpace(query.Get("dealer"))
	if err := s.store.Write(func(register *rfq.Register) error { return register.RemoveInvite(rfqID, dealerID) }); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": dealerID})
}

type quoteRequest struct {
	RFQID string    `json:"rfqId"`
	Quote rfq.Quote `json:"quote"`
}

func (s *Server) handlePutQuote(w http.ResponseWriter, r *http.Request) {
	var in quoteRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved rfq.Quote
	if err := s.store.Write(func(register *rfq.Register) error {
		var err error
		saved, err = register.PutQuote(in.RFQID, in.Quote)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteQuote(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	rfqID := strings.TrimSpace(query.Get("rfq"))
	quoteID := strings.TrimSpace(query.Get("id"))
	if err := s.store.Write(func(register *rfq.Register) error { return register.RemoveQuote(rfqID, quoteID) }); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": quoteID})
}

type readReplyRequest struct {
	RFQID      string   `json:"rfqId"`
	DealerID   string   `json:"dealerId"`
	ReceivedOn rfq.Date `json:"receivedOn"`
	Text       string   `json:"text"`
}

type readReplyResponse struct {
	Quote     rfq.Quote `json:"quote"`
	Warnings  []string  `json:"warnings"`
	Dealer    string    `json:"dealerInReply"`
	HadFormat bool      `json:"hadFormat"`
}

// handleReadReply reads a pasted reply and hands back what it made of it —
// without saving anything. The operator sees the figures and the warnings and
// then decides to record it. A parse that goes wrong must never become a stored
// quote nobody checked.
func (s *Server) handleReadReply(w http.ResponseWriter, r *http.Request) {
	var in readReplyRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var enquiry rfq.RFQ
	var found bool
	s.store.Read(func(register *rfq.Register) { enquiry, found = register.RFQ(in.RFQID) })
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no enquiry %q", in.RFQID))
		return
	}

	parsed, err := rfq.ParseReply(enquiry, in.Text)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	parsed.Quote.DealerID = in.DealerID
	if !in.ReceivedOn.Zero() {
		parsed.Quote.ReceivedOn = in.ReceivedOn
	} else {
		parsed.Quote.ReceivedOn = rfq.Today()
	}
	writeJSON(w, http.StatusOK, readReplyResponse{
		Quote: parsed.Quote, Warnings: parsed.Warnings, Dealer: parsed.Dealer, HadFormat: parsed.HadFormat,
	})
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about. The interface normally leaves it
// off and gets today, but it can be set to ask what a comparison looked like on
// a day that has gone, or will look like on one that has not come.
func asOfParam(r *http.Request) (rfq.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return rfq.Today(), nil
	}
	parsed, err := rfq.ParseDate(raw)
	if err != nil {
		return rfq.Date{}, err
	}
	if parsed.Zero() {
		return rfq.Today(), nil
	}
	return parsed, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
