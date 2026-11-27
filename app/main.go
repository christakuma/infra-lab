package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

// Simple go server that displays user's hostname on a given port
// Intent, at least as of now: once running, run 'curl localhost:8080/' and it should display hostname
func main() {
	// Read settings
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Register handlers
	mux := http.NewServeMux()
	// GET /{$} specifies the path that ends at /, without "{$}" all paths matching up to that point would be displayed
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		hostname, err := os.Hostname()
		if err != nil {
			http.Error(w, "could not get hostname", http.StatusInternalServerError)
			return
		}
		fmt.Fprintln(w, hostname)
		})

	// Start listening
	addr := ":" + port
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}