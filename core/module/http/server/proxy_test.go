package server_test

import (
	"net/http/httptest"
	"testing"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
)

func TestTrustedProxies(t *testing.T) {
	proxies, err := httpserver.ParseTrustedProxies([]string{"10.0.0.0/8", "192.0.2.1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		remote, forwarded, want string
	}{
		{"203.0.113.8:1234", "198.51.100.1", "203.0.113.8"},
		{"10.0.0.1:1234", "198.51.100.1, 192.0.2.1", "198.51.100.1"},
		{"10.0.0.1:1234", "198.51.100.2, 198.51.100.1", "198.51.100.1"},
		{"10.0.0.1:1234", "not-an-ip", "10.0.0.1"},
		{"10.0.0.1:1234", "", "10.0.0.1"},
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = tc.remote
		req.Header.Set("X-Forwarded-For", tc.forwarded)
		if got := proxies.ClientIP(req); got != tc.want {
			t.Errorf("remote=%s forwarded=%q: got %q, want %q", tc.remote, tc.forwarded, got, tc.want)
		}
	}
	if _, err := httpserver.ParseTrustedProxies([]string{"invalid"}); err == nil {
		t.Fatal("expected invalid proxy to fail")
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.1:1234"
	req.Header.Add("X-Forwarded-For", "198.51.100.1")
	req.Header.Add("X-Forwarded-For", "203.0.113.1")
	if got := proxies.ClientIP(req); got != "203.0.113.1" {
		t.Fatalf("multiple forwarded headers: got %q", got)
	}
}
