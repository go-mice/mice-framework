package restbeego

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/logger"
)

func TestEngineModeIsIsolated(t *testing.T) {
	for _, tc := range []struct {
		mode       string
		wantHeader bool
	}{{"debug", true}, {"dev", true}, {"release", false}, {"prod", false}, {"test", false}} {
		engine, _, err := newEngine(&config.AppConfig{Name: "test"}, &ServerConfig{Mode: tc.mode}, logger.Nop(), nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/live", nil))
		if got := rec.Header().Get("Server") != ""; got != tc.wantHeader {
			t.Errorf("mode %s: Server header present=%v, want %v", tc.mode, got, tc.wantHeader)
		}
	}
}
