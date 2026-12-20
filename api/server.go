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
// minutes, well above any normal request. It doesn't stop a slow handler: the
// response is just dropped when it finally comes. net/http sets a write
// deadline on the connection, it does not cancel the request context. What
// bounds a call to vh-srv-orders is that client's own timeout (pkg/orders).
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
