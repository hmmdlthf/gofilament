// Command present previews a folder of presentation JSON files while you
// write them. It reads the folder again on every request, so saving a file
// and reloading the browser shows the change, and a mistake shows as a page
// naming the file, slide and field instead of a deck.
//
//	go run github.com/golaravel/gofilament/cmd/present -dir presentations
//	go run github.com/golaravel/gofilament/cmd/present -dir presentations -check   # validate and exit (for CI)
package main

import (
	"flag"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/golaravel/gofilament/pkg/presentations"
)

func main() {
	dir := flag.String("dir", "presentations", "folder of *.json decks (pictures in its assets/ folder)")
	addr := flag.String("addr", "127.0.0.1:8090", "address to listen on")
	prefix := flag.String("prefix", "/p", "path the decks are served under")
	check := flag.Bool("check", false, "validate every deck and exit")
	flag.Parse()

	lib, err := presentations.Load(os.DirFS(*dir))
	if *check {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		for _, d := range lib.Decks() {
			fmt.Printf("ok  %s  (%d slides)\n", d.Slug, len(d.Slides))
		}
		return
	}
	if err != nil {
		log.Printf("the decks have problems (fix them and reload):\n%v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, *prefix, http.StatusFound)
			return
		}
		lib, err := presentations.Load(os.DirFS(*dir))
		if err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusUnprocessableEntity)
			fmt.Fprintf(w, `<!DOCTYPE html><meta charset="utf-8"><title>Deck problems</title><body style="font:15px/1.6 system-ui;background:#1a0b0b;color:#fde2e2;padding:40px"><h1 style="color:#f87171">The decks have problems</h1><pre style="white-space:pre-wrap">%s</pre>`,
				html.EscapeString(strings.ReplaceAll(err.Error(), "; ", ";\n  ")))
			return
		}
		presentations.Handler(lib, *prefix, presentations.Options{Index: true, IndexTitle: "Presentations (preview)"}).ServeHTTP(w, r)
	})
	log.Printf("previewing %s at http://%s%s", *dir, *addr, *prefix)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
