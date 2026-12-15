package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/quoteblast-multi-dealer-material-rfq/internal/rfq"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui := os.DirFS("web")
	return NewServer(store, ui)
}

func do(t *testing.T, s *Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	request := httptest.NewRequest(method, path, reader)
	recorder := httptest.NewRecorder()
	s.ServeHTTP(recorder, request)
	out := map[string]any{}
	if recorder.Body.Len() > 0 {
		if err := json.Unmarshal(recorder.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s returned %s: %v", method, path, recorder.Body.String(), err)
		}
	}
	return recorder.Code, out
}

func TestTheWholeRoundTripOverTheAPI(t *testing.T) {
	s := testServer(t)

	code, state := do(t, s, "GET", "/api/state", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/state = %d", code)
	}
	if state["formatTag"] != rfq.FormatTag {
		t.Errorf("state does not carry the reply format tag: %v", state["formatTag"])
	}
	if len(state["units"].([]any)) < 20 {
		t.Error("the unit list should reach the interface")
	}

	code, dealer := do(t, s, "PUT", "/api/dealer", map[string]any{
		"id": "", "name": "Anand Building Materials", "phone": "+91 90000 00001",
		"email": "", "place": "Hubballi", "deals": "cement, steel", "notes": "",
	})
	if code != http.StatusOK {
		t.Fatalf("PUT /api/dealer = %d: %v", code, dealer)
	}
	dealerID := dealer["id"].(string)

	code, enquiry := do(t, s, "PUT", "/api/rfq", map[string]any{
		"id": "", "title": "Slab stage", "site": "Vidyanagar", "currency": "INR",
		"needBy": "2026-12-28", "createdOn": "", "notes": "", "invites": nil, "quotes": nil,
		"lines": []map[string]any{
			{"ref": "1", "item": "OPC 53 cement", "spec": "", "qty": "250", "unit": "bag", "pack": map[string]any{"qty": "50", "unit": "kg"}},
			{"ref": "2", "item": "TMT 12 mm", "spec": "", "qty": "2", "unit": "t"},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("PUT /api/rfq = %d: %v", code, enquiry)
	}
	rfqID := enquiry["id"].(string)

	if code, _ := do(t, s, "PUT", "/api/invite", map[string]any{
		"rfqId": rfqID, "dealerId": dealerID, "state": "prepared", "channel": "whatsapp", "sentOn": "", "note": "",
	}); code != http.StatusOK {
		t.Fatalf("PUT /api/invite = %d", code)
	}

	code, prepared := do(t, s, "GET", "/api/prepared?id="+rfqID, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/prepared = %d", code)
	}
	messages := prepared["messages"].([]any)
	if len(messages) != 1 {
		t.Fatalf("%d messages prepared", len(messages))
	}
	first := messages[0].(map[string]any)
	if first["state"] != "prepared" || !strings.Contains(first["stateNote"].(string), "NOT sent") {
		t.Errorf("a prepared message reads as %v", first["stateNote"])
	}
	if !strings.HasPrefix(first["whatsapp"].(string), "https://wa.me/") {
		t.Errorf("whatsapp link = %v", first["whatsapp"])
	}

	// Read a pasted reply. Nothing is stored by this call.
	code, read := do(t, s, "POST", "/api/read-reply", map[string]any{
		"rfqId": rfqID, "dealerId": dealerID, "receivedOn": "2026-12-10",
		"text": "QBQ1\nrfq: " + rfqID + "\ntax: 18% extra\ndelivery: extra 1500\nvalid: until 2026-12-20\n1: 380 per bag of 50 kg\n2: 62000 per MT\n",
	})
	if code != http.StatusOK {
		t.Fatalf("POST /api/read-reply = %d: %v", code, read)
	}
	quote := read["quote"].(map[string]any)
	items := quote["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("%d rates read", len(items))
	}
	// Money must reach the browser as a string, never as a JSON number.
	if price, ok := items[0].(map[string]any)["price"].(string); !ok || price != "380.00" {
		t.Errorf("the rate crossed as %#v, want the string \"380.00\"", items[0].(map[string]any)["price"])
	}
	code, _ = do(t, s, "GET", "/api/rfq?id="+rfqID, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/rfq = %d", code)
	}

	if code, saved := do(t, s, "PUT", "/api/quote", map[string]any{"rfqId": rfqID, "quote": quote}); code != http.StatusOK {
		t.Fatalf("PUT /api/quote = %d: %v", code, saved)
	}

	code, comparison := do(t, s, "GET", "/api/compare?id="+rfqID+"&asOf=2026-12-10", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/compare = %d: %v", code, comparison)
	}
	if basis, _ := comparison["basisText"].(string); !strings.Contains(basis, "before tax") {
		t.Errorf("the comparison must state its basis: %q", basis)
	}
	dealers := comparison["dealers"].([]any)
	if len(dealers) != 1 {
		t.Fatalf("%d columns", len(dealers))
	}
	column := dealers[0].(map[string]any)
	// 380 x 250 = 95,000 + 62,000 x 2 = 124,000 -> 219,000 + 1,500 freight
	if column["total"] != "220500.00" {
		t.Errorf("total = %v, want \"220500.00\"", column["total"])
	}
	if column["comparable"] != true {
		t.Errorf("the only quote is not comparable: %v", column["reasons"])
	}

	// A comparison the day after it expires must read as expired.
	_, late := do(t, s, "GET", "/api/compare?id="+rfqID+"&asOf=2026-12-21", nil)
	lateColumn := late["dealers"].([]any)[0].(map[string]any)
	if lateColumn["validity"] != "expired" || lateColumn["comparable"] == true {
		t.Errorf("as at 2026-12-21 the quote reads %v / comparable %v", lateColumn["validity"], lateColumn["comparable"])
	}
	if len(late["excluded"].([]any)) != 1 {
		t.Error("the expired quote must be listed as excluded with its reason")
	}

	code, board := do(t, s, "GET", "/api/board?asOf=2026-12-10", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/board = %d", code)
	}
	rows := board["rows"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["replied"].(float64) != 1 {
		t.Errorf("board row = %v", rows[0])
	}
}

func TestBadRequestsComeBackAsErrorsNotCrashes(t *testing.T) {
	s := testServer(t)
	cases := []struct {
		method, path string
		body         any
		want         int
	}{
		{method: "GET", path: "/api/rfq?id=RFQ-9999", want: http.StatusNotFound},
		{method: "GET", path: "/api/compare?id=RFQ-9999", want: http.StatusBadRequest},
		{method: "GET", path: "/api/board?asOf=2026-02-30", want: http.StatusBadRequest},
		{method: "GET", path: "/api/prepared?id=nope", want: http.StatusNotFound},
		{method: "PUT", path: "/api/dealer", body: map[string]any{"name": "", "phone": ""}, want: http.StatusBadRequest},
		{method: "PUT", path: "/api/rfq", body: map[string]any{"title": "no lines", "currency": "INR"}, want: http.StatusBadRequest},
		{method: "PUT", path: "/api/settings", body: map[string]any{"currency": "USD"}, want: http.StatusBadRequest},
		{method: "DELETE", path: "/api/quote?rfq=RFQ-9999&id=Q-1", want: http.StatusNotFound},
		{method: "POST", path: "/api/read-reply", body: map[string]any{"rfqId": "RFQ-9999", "text": "QBQ1"}, want: http.StatusNotFound},
	}
	for _, c := range cases {
		code, out := do(t, s, c.method, c.path, c.body)
		if code != c.want {
			t.Errorf("%s %s = %d, want %d (%v)", c.method, c.path, code, c.want, out)
		}
		if _, ok := out["error"]; !ok {
			t.Errorf("%s %s came back without an error message: %v", c.method, c.path, out)
		}
	}
}

func TestUnknownFieldsAreRefused(t *testing.T) {
	// A form that posts a field the server does not know is a bug somewhere;
	// taking it silently is how a typo becomes a stored value.
	s := testServer(t)
	code, _ := do(t, s, "PUT", "/api/dealer", map[string]any{"name": "X", "phone": "1234567890", "surname": "Y"})
	if code != http.StatusBadRequest {
		t.Errorf("an unknown field gave %d", code)
	}
}

func TestSettingsSurviveAndDriveTheBasis(t *testing.T) {
	s := testServer(t)
	code, state := do(t, s, "PUT", "/api/settings", map[string]any{
		"business": "Sadhu Constructions", "currency": "PHP", "dialCode": "63",
		"taxMode": "inclusive", "deliveryMode": "exworks", "financeBps": 1200, "creditRefDays": 30,
	})
	if code != http.StatusOK {
		t.Fatalf("PUT /api/settings = %d: %v", code, state)
	}
	settings := state["settings"].(map[string]any)
	if settings["currency"] != "PHP" || settings["taxMode"] != "inclusive" {
		t.Errorf("settings came back as %v", settings)
	}
}
