// Package main serves the static learn/dist/ WebAssembly bundle locally.
package main

import (
	"flag"
	"fmt"
	"log"
	"mime"
	"net/http"
)

func main() {
	dir := flag.String("dir", "dist", "static directory to serve")
	port := flag.Int("port", 8080, "HTTP port to listen on")
	flag.Parse()

	_ = mime.AddExtensionType(".wasm", "application/wasm")
	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	fmt.Printf("\n  Graph Fold Interactive Learning App\n  Open: http://localhost:%d\n  Serving: %s\n\n", *port, *dir)

	if err := http.ListenAndServe(addr, http.FileServer(http.Dir(*dir))); err != nil {
		log.Fatal(err)
	}
}
