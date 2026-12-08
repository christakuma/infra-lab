package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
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
		// Like a real app that's still warming up: refuse real traffic until ready
		if time.Since(startTime) < startDelayDur {
			http.Error(w, "starting up", http.StatusServiceUnavailable)
			return
		}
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

	mux.HandleFunc("GET /slow", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Second)
		fmt.Fprintln(w, "")
	})

	// Burn CPU for N milliseconds. Used later to see CPU limits and throttling
	mux.HandleFunc("GET /work", func(w http.ResponseWriter, r *http.Request) {
		const maxMS = 5000

		msStr := r.URL.Query().Get("ms")
		ms, err := strconv.Atoi(msStr)
		if err != nil || ms <= 0 || ms > maxMS {
			http.Error(w, fmt.Sprintf("ms must be an integer from 1 to %d", maxMS), http.StatusBadRequest)
			return
		}

		start := time.Now()
		deadline := start.Add(time.Duration(ms) * time.Millisecond)

		// Busy loop, keeps CPU running the whole time, unlike time.Sleep
		x := 0
		for time.Now().Before(deadline) {
			x++
		}

		fmt.Fprintf(w, "requested: %dms\nelapsed: %v\niterations: %d\n", ms, time.Since(start), x)
	})

	// Grab N megabytes, hold them for 10 seconds, then release
	// Will use later to trigger OOMKilled
	mux.HandleFunc("GET /alloc", func(w http.ResponseWriter, r *http.Request) {
		mb, err := strconv.Atoi(r.URL.Query().Get("mb"))
		if err != nil || mb <= 0 || mb > 512 {
			http.Error(w, "mb must be an integer from 1 to 512", http.StatusBadRequest)
			return
		}

		buf := make([]byte, mb*1024*1024)
		for i := 0; i < len(buf); i += 4096 {
			buf[i] = 1 // Writing makes Linux actually give real RAM
		}

		time.Sleep(10 * time.Second) // Hold so we can observe
		runtime.KeepAlive(buf)       // Stop garbage collector from freeing buf during the sleep

		fmt.Fprintf(w, "held %dMB for 10 seconds", mb)
	})

	// Listen for SIGTERM (Kubernetes, Docker stop) and Ctrl + C
	// Set up before starting server, so no signal slips through
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop() // defer means to run this when main returns

	// Start listening
	addr := ":" + port
	srv := &http.Server{Addr: addr, Handler: mux}

	// goroutine, runs concurrently with rest of program
	go func() {
		log.Printf("listening on %s", addr)
		err := srv.ListenAndServe()
		// Shutdown() makes ListenAndServe return ErrServerClosed, which we expect
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	// Block here until signal comes
	<-ctx.Done()
	log.Println("Shutting down...")

	// Stop accepting new connections, give current connections 10 seconds at most to complete
	shutdownctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownctx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
	log.Println("Shutdown complete!")
}
