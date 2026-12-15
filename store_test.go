package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/quoteblast-multi-dealer-material-rfq/internal/rfq"
)

func TestStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "quoteblast-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("opening a register that does not exist must not create a file")
	}

	var dealerID string
	if err := store.Write(func(r *rfq.Register) error {
		dealer, err := r.PutDealer(rfq.Dealer{Name: "Anand Building Materials", Phone: "+91 90000 00001"})
		if err != nil {
			return err
		}
		dealerID = dealer.ID
		_, err = r.PutRFQ(rfq.RFQ{Title: "Slab stage", Currency: rfq.INR, Lines: []rfq.Line{
			{Ref: "1", Item: "Cement", Qty: 250000, Unit: "bag", Pack: &rfq.Pack{Qty: 50000, Unit: "kg"}},
		}})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the data file holds dealers' phone numbers; mode is %v, want 0600", mode)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(r *rfq.Register) {
		if len(r.Dealers) != 1 || r.Dealers[0].ID != dealerID {
			t.Errorf("dealers after reload: %+v", r.Dealers)
		}
		enquiry, ok := r.RFQ("RFQ-0001")
		if !ok {
			t.Fatal("the enquiry did not survive the round trip")
		}
		if enquiry.Lines[0].Qty != 250000 || enquiry.Lines[0].Pack.Qty != 50000 {
			t.Errorf("quantities after reload: %+v", enquiry.Lines[0])
		}
	})
}

func TestStoreRejectsRubbish(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte("this is not JSON"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a data file that cannot be read must stop the tool, not start it empty")
	}
}

func TestAFailedWriteChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(r *rfq.Register) error {
		_, err := r.PutDealer(rfq.Dealer{Name: "", Phone: ""}) // invalid
		return err
	}); err == nil {
		t.Fatal("an invalid dealer should have been refused")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("a refused edit must not write the file")
	}
	store.Read(func(r *rfq.Register) {
		if len(r.Dealers) != 0 {
			t.Error("a refused edit must leave memory untouched")
		}
	})
}
