package api

import (
	"net/http"
	"time"
)

// newServer replaces gin's Run, which builds an http.Server with every timeout
// at zero: a client can open a connection, dribble its headers or body, and
// hold a goroutine and a file descriptor for as long as it likes, without ever
// completing a request.
//
// ReadHeaderTimeout is what stops that; it is short because headers are small.
//
// ReadTimeout covers the whole request, body included. Thirty seconds: requests
// here are small JSON bodies.
//
// WriteTimeout covers handler execution plus writing the response. Two
// minutes, well above any normal request: handlers call the database, Keycloak
// and vh-srv-orders. The orders client (pkg/orders, resty) sets no timeout of
// its own, so this is also what bounds a request stuck waiting on orders.
//
// IdleTimeout closes keep-alive connections nobody is using.
func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}
