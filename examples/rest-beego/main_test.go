package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	appconfig "github.com/go-mice/mice-framework/examples/rest-beego/internal/config"
	"github.com/go-mice/mice-framework/examples/rest-beego/internal/greeting"
	"github.com/go-mice/mice-framework/examples/rest-beego/internal/ping"
	restbeego "github.com/go-mice/mice-framework/rest/beego"
)

func TestExampleRoutes(t *testing.T) {
	dir := t.TempDir()
	data := "app:\n  name: rest-beego\n  banner:\n    enabled: false\nserver:\n  mode: test\ngreeting:\n  message: Hello\n"
	if err := os.WriteFile(filepath.Join(dir, "application.yaml"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	var server *restbeego.Server
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: dir}),
		core.ProvideRootConfig[appconfig.Config](),
		restbeego.Module(),
		ping.Module(),
		greeting.Module(),
		core.Populate(&server),
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, method, path, body string
		status                   int
		key, value               string
	}{
		{"liveness", http.MethodGet, "/health/live", "", http.StatusOK, "status", "UP"},
		{"readiness", http.MethodGet, "/health/ready", "", http.StatusOK, "status", "UP"},
		{"ping", http.MethodGet, "/api/v1/rest-beego/ping", "", http.StatusOK, "status", "pong"},
		{"greeting", http.MethodPost, "/api/v1/rest-beego/greet", `{"name":"Ada"}`, http.StatusOK, "message", "Hello, Ada"},
		{"missing name", http.MethodPost, "/api/v1/rest-beego/greet", `{}`, http.StatusBadRequest, "error", "name is required"},
		{"blank name", http.MethodPost, "/api/v1/rest-beego/greet", `{"name":" "}`, http.StatusBadRequest, "error", "name is required"},
		{"invalid JSON", http.MethodPost, "/api/v1/rest-beego/greet", `{`, http.StatusBadRequest, "error", "name is required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("X-Request-Id", "example-request")
			rec := httptest.NewRecorder()
			server.Handler().ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d; body: %s", rec.Code, tc.status, rec.Body.String())
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body[tc.key] != tc.value || rec.Header().Get("X-Request-Id") != "example-request" {
				t.Fatalf("unexpected response: headers=%v body=%v", rec.Header(), body)
			}
		})
	}
}
