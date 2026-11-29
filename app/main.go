package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

var version = "dev"

// Simple go server that displays hostname, app version, a message, and whether the API_STATUS token is set
func main() {
	// Start time of app, for use later
	startTime := time.Now()
	log.Printf("Started at %v", startTime)

	// Read settings
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	delayStr := os.Getenv("STARTUP_DELAY")
	startDelay, err := strconv.Atoi(delayStr)
	// If Atoi fails, startDelay would already be 0 anyways, but for clarity:
	if err != nil {
		startDelay = 0
	}
	startDelayDur := time.Duration(startDelay) * time.Second // Convert to Duration so that we can compare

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

	// Is the process alive? If not, container will be restarted
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "OK")
	})

	// Can the process handle traffic? If not, we will stop sending traffic
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		timeSinceStart := time.Since(startTime)
		if timeSinceStart < startDelayDur {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "OK")

	})

	// Start listening
	addr := ":" + port
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
