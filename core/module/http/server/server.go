package server

import (
	"net/http"
	"time"
)

func NewServer(addr string, handler http.Handler, read, write, idle time.Duration) *http.Server {
	headerTimeout := 5 * time.Second
	if read > 0 && read < headerTimeout {
		headerTimeout = read
	}
	return &http.Server{
		Addr: addr, Handler: handler, ReadTimeout: read, WriteTimeout: write,
		IdleTimeout: idle, ReadHeaderTimeout: headerTimeout,
	}
}
