package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

var version = "dev"

// Simple go server that displays hostname, app version, a message, and whether the API_STATUS token is set
func main() {
	// Read settings
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	msg := os.Getenv("MESSAGE")
	if msg == "" {
		msg = "Hello from infra-lab"
	}

	tokenStatus := "not set"
	if os.Getenv("API_TOKEN") != "" {
		tokenStatus = "set"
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
		fmt.Fprintf(w, "hostname: %s\nversion: %s\nmessage: %s\ntoken: %s\n", hostname, version, msg, tokenStatus)
	})

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "OK")
	})

	// Start listening
	addr := ":" + port
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
