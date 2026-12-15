// Command quoteblast-multi-dealer-material-rfq builds a material enquiry, gets
// it out to the dealers a contractor already deals with, records what comes
// back whatever form it comes back in, and — the part that matters — puts every
// reply onto one stated basis before any of them is compared with any other.
//
// Quotes arrive on different footings. One dealer is inclusive of tax, the next
// is not. One is delivered to site, the next is ex-godown with the freight to
// follow. One quotes cement per fifty-kilogramme bag, the next per tonne, the
// third per bag of forty-three kilogrammes. Setting those figures side by side
// without normalising them does not produce a comparison: it produces a
// recommendation to the wrong dealer. This tool normalises explicitly, prints
// the basis on every figure, and refuses to compare two quotes whose bases
// cannot be reconciled rather than guessing at the difference.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, no gateway, and no
// message sent on anybody's behalf. Enquiries are PREPARED here and sent by the
// contractor from their own phone.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./quoteblast-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("quoteblast: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("QuoteBlast — multi-dealer material RFQ and quote comparison")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; enquiries are prepared for you to send. Stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
