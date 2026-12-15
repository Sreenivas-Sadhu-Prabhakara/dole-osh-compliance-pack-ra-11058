// Command dole-osh-compliance-pack-ra-11058 is a working pack for a small
// Philippine manufacturer or fabrication shop that has to meet DOLE
// occupational safety and health standards.
//
// It does four things. It works out what is required of the shop from the
// worker count and risk classification — using thresholds the OPERATOR records
// from their own copy of the standard, never figures this tool remembers. It
// tracks safety-officer and worker training with certificate expiry. It keeps
// the hazard and risk register, and an append-only ledger of accidents and
// committee meetings. And it carries a structured OSH programme template the
// shop completes, section by section, marking each one sourced as they check it
// against the standard.
//
// Republic Act No. 11058 and DOLE Department Order No. 198, Series of 2018 are
// real instruments and this tool names them. It does NOT state their numbers.
// Every threshold, training-hour figure and reporting window is an editable
// parameter that ships unset and unconfirmed, and anything derived from an
// unconfirmed figure is stamped DRAFT until the operator confirms it against
// their own copy. That is deliberate: a requirement list built from a number
// nobody checked is exactly what makes a shop believe it is compliant when it
// is not.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, no link to any
// government portal. Worker medical and accident records never leave the
// machine.
//
// This tool decides nothing and certifies nobody. It counts days, compares
// counts, and says which figure each answer rests on.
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
	addr := flag.String("addr", "127.0.0.1:20606", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./dole-osh-compliance-pack-ra-11058-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("dole-osh-compliance-pack-ra-11058: %v", err)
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
	out.Printf("DOLE OSH Compliance Pack (RA 11058 / DO 198-18)")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  private   worker medical and accident records stay in that file; nothing is sent anywhere")
	out.Printf("  unset     every statutory figure ships unconfirmed; derived answers are stamped DRAFT until you confirm them")
	out.Printf("            stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
