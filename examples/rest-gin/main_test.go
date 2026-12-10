package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/examples/rest-gin/internal/echo"
	"github.com/go-mice/mice-framework/examples/rest-gin/internal/ping"
	"github.com/go-mice/mice-framework/examples/rest-gin/internal/runtime"
	restgin "github.com/go-mice/mice-framework/rest/gin"
)

func TestFeatureModules(t *testing.T) {
	for _, tc := range []struct {
		name                string
		ping, echo, runtime bool
	}{
		{"all", true, true, true},
		{"ping only", true, false, false},
		{"echo only", false, true, false},
		{"runtime only", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			data := "app:\n  name: modules-test\n  banner:\n    enabled: false\nserver:\n  mode: test\n"
			if tc.ping {
				data += "greeting:\n  message: hello\n"
			}
			if err := os.WriteFile(filepath.Join(dir, "application.yaml"), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			var server *restgin.Server
			opts := []core.Option{core.WithConfigOptions(config.Options{ConfigDir: dir}), restgin.Module()}
			if tc.ping {
				opts = append(opts, ping.Module())
			}
			if tc.echo {
				opts = append(opts, echo.Module())
			}
			if tc.runtime {
				opts = append(opts, runtime.Module())
			}
			opts = append(opts, core.Populate(&server))
			app := core.New(opts...)
			if err := app.Err(); err != nil {
				t.Fatal(err)
			}
			for _, route := range []struct {
				method, path, body string
				enabled            bool
				key, value         string
			}{
				{"GET", "/api/v1/modules-test/ping", "", tc.ping, "message", "hello"},
				{"POST", "/api/v1/modules-test/echo", `{"text":"hello"}`, tc.echo, "echo", "hello"},
			} {
				rec := httptest.NewRecorder()
				server.Handler().ServeHTTP(rec, httptest.NewRequest(route.method, route.path, strings.NewReader(route.body)))
				want := http.StatusNotFound
				if route.enabled {
					want = http.StatusOK
				}
				if rec.Code != want {
					t.Errorf("%s: status = %d, want %d", route.path, rec.Code, want)
				}
				if route.enabled && rec.Code == http.StatusOK {
					var body map[string]any
					if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
						t.Fatal(err)
					}
					if body[route.key] != route.value {
						t.Errorf("%s: response = %v", route.path, body)
					}
				}
			}
			rec := httptest.NewRecorder()
			server.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/health/ready", nil))
			var response struct {
				Checks map[string]struct {
					Status string `json:"status"`
				} `json:"checks"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			runtimeCheck, hasRuntime := response.Checks["runtime"]
			if rec.Code != http.StatusOK || hasRuntime != tc.runtime || (hasRuntime && runtimeCheck.Status != "UP") {
				t.Errorf("readiness = %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestExampleClientIPMasking(t *testing.T) {
	if os.Getenv("MICE_GIN_MASK_TEST") != "" {
		var server *restgin.Server
		app := core.New(
			core.WithConfigOptions(config.Options{ConfigDir: os.Getenv("MICE_GIN_CONFIG_DIR")}),
			restgin.Module(),
			core.Populate(&server),
		)
		if err := app.Err(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, "/health/live", nil)
		req.RemoteAddr = "203.0.113.42:1234"
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("health status = %d", rec.Code)
		}
		return
	}

	data, err := os.ReadFile(filepath.Join("configs", "application.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "application.yaml"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	loader, err := config.NewLoader(context.Background(), config.Options{ConfigDir: dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.NewAppConfig(loader)
	if err != nil {
		t.Fatal(err)
	}
	maskedIP := ""
	for _, entry := range cfg.Log.Blacklist {
		if entry.ID == "client_ip" {
			maskedIP = "********3.42"
			if entry.Strict {
				maskedIP = "[REDACTED]"
			}
		}
	}
	if maskedIP == "" || cfg.Log.Masking.Enabled == nil || !*cfg.Log.Masking.Enabled {
		t.Fatal("example must enable masking and blacklist client_ip")
	}

	for _, tc := range []struct {
		name, format, enabled, want, forbidden string
	}{
		{"example-console", "", "", maskedIP, "203.0.113.42"},
		{"disabled-console", "", "false", "203.0.113.42", maskedIP},
		{"enabled-json", "json", "true", maskedIP, "203.0.113.42"},
		{"disabled-json", "json", "false", "203.0.113.42", maskedIP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestExampleClientIPMasking$")
			for _, env := range os.Environ() {
				if !strings.HasPrefix(env, "APP_LOG_MASKING_ENABLED=") &&
					!strings.HasPrefix(env, "APP_LOG_FORMAT=") &&
					!strings.HasPrefix(env, "APP_PROFILE=") {
					cmd.Env = append(cmd.Env, env)
				}
			}
			cmd.Env = append(cmd.Env, "MICE_GIN_MASK_TEST=1", "MICE_GIN_CONFIG_DIR="+dir, "APP_PROFILE=")
			if tc.enabled != "" {
				cmd.Env = append(cmd.Env, "APP_LOG_MASKING_ENABLED="+tc.enabled)
			}
			if tc.format != "" {
				cmd.Env = append(cmd.Env, "APP_LOG_FORMAT="+tc.format)
			}
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("child failed: %v: %s", err, output)
			}
			for _, line := range strings.Split(string(output), "\n") {
				if strings.Contains(line, "http request completed") {
					if !strings.Contains(line, `"client_ip"`) || !strings.Contains(line, tc.want) || strings.Contains(line, tc.forbidden) {
						t.Fatalf("unexpected access log: %s", line)
					}
					return
				}
			}
			t.Fatalf("access log missing: %s", output)
		})
	}
}
