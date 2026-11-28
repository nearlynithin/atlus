package health

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"
)

// Live reports that the process is running.
func Live(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

// Ready reports 200 when check passes and 503 when a dependency is down.
func Ready(check func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := check(ctx); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}

// Serve starts /healthz and /readyz on HEALTH_PORT (default 8081).
func Serve(check func(context.Context) error) {
	port := os.Getenv("HEALTH_PORT")
	if port == "" {
		port = "8081"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", Live)
	mux.HandleFunc("/readyz", Ready(check))
	log.Printf("health server listening on :%s", port)
	log.Println(http.ListenAndServe(":"+port, mux))
}
