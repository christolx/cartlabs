// Package httpserver builds http.Servers with the timeouts each kind of
// listener in this repo uses.
package httpserver

import (
	"net/http"
	"time"
)

// StartupTimeout bounds how long a command waits for its dependencies at
// startup.
const StartupTimeout = 15 * time.Second

// Public returns a server for public request/response traffic.
func Public(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}

// Internal returns a server for metrics and health endpoints.
func Internal(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}
}
