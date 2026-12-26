package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/go-mice/mice-framework/core/config"
	frameworkversion "github.com/go-mice/mice-framework/core/version"
)

func boolPtr(v bool) *bool { return &v }

func noEnv(string) (string, bool) { return "", false }

func routeRegisteredMessage(method string) string {
	return fmt.Sprintf("%-7s route registered", strings.ToLower(method))
}

func TestBuildAddsStacktraceOnlyOnErrorAndAbove(t *testing.T) {
	cfg := &config.AppConfig{
		Name: "logger-test",
		Log: config.LogSettings{
			Level:  "info",
			Format: "console",
		},
	}

	built, err := Build(cfg)
	if err != nil {
		t.Fatalf("logger.Build failed: %v", err)
	}

	var buf bytes.Buffer
	enc := zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig())
	core := zapcore.NewCore(enc, zapcore.AddSync(&buf), zapcore.InfoLevel)
	wrapped := unwrapZap(built).WithOptions(zap.WrapCore(func(zapcore.Core) zapcore.Core {
		return core
	}))

	wrapped.Warn("not found")
	var warnEntry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &warnEntry); err != nil {
		t.Fatalf("decode warn log: %v", err)
	}
	if _, hasStack := warnEntry["stacktrace"]; hasStack {
		t.Fatalf("expected no stacktrace on WARN log, got %v", warnEntry["stacktrace"])
	}

	buf.Reset()
	wrapped.Error("internal failure")
	var errEntry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &errEntry); err != nil {
		t.Fatalf("decode error log: %v", err)
	}
	stack, hasStack := errEntry["stacktrace"].(string)
	if !hasStack || strings.TrimSpace(stack) == "" {
		t.Fatalf("expected stacktrace on ERROR log, got %+v", errEntry)
	}
}

func TestShouldColorizeRules(t *testing.T) {
	noColorEnv := func(k string) (string, bool) {
		if k == "NO_COLOR" {
			return "1", true
		}
		return "", false
	}

	cases := []struct {
		name      string
		format    string
		colorCfg  *bool
		tty       bool
		lookupEnv func(string) (string, bool)
		want      bool
	}{
		{"console auto with tty", "console", nil, true, noEnv, true},
		{"console auto without tty", "console", nil, false, noEnv, false},
		{"console explicit true without tty", "console", boolPtr(true), false, noEnv, true},
		{"console explicit false with tty", "console", boolPtr(false), true, noEnv, false},
		{"console NO_COLOR disables auto", "console", nil, true, noColorEnv, false},
		{"console NO_COLOR disables explicit true", "console", boolPtr(true), true, noColorEnv, false},
		{"json never colorizes", "json", boolPtr(true), true, noEnv, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := shouldColorize(tc.format, tc.colorCfg, func() bool { return tc.tty }, tc.lookupEnv)
			if got != tc.want {
				t.Fatalf("shouldColorize() = %v, want %v", got, tc.want)
			}
		})
	}
}

func writeLogsToFile(t *testing.T, cfg *config.AppConfig, tty bool, env func(string) (string, bool), fn func(Logger)) string {
	t.Helper()
	outPath := filepath.Join(t.TempDir(), "app.log")
	zapCfg, timeLayout, colorize, err := newZapConfig(cfg, func() bool { return tty }, env)
	if err != nil {
		t.Fatalf("newZapConfig failed: %v", err)
	}
	zapCfg.OutputPaths = []string{outPath}

	log, err := buildFromZapConfig(zapCfg, timeLayout, colorize)
	if err != nil {
		t.Fatalf("buildFromZapConfig failed: %v", err)
	}
	fn(wrapZap(log))
	_ = log.Sync()

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read log file: %v", err)
	}
	return string(raw)
}

func TestConsoleColorOutputAndBannerStyling(t *testing.T) {
	t.Run("console with tty emits ANSI color codes on levels and selective Matrix green on banner", func(t *testing.T) {
		cfg := &config.AppConfig{
			Name:    "color-test",
			Env:     "dev",
			Version: "1.0.0",
			Log:     config.LogSettings{Level: "debug", Format: "console"},
			Banner:  config.BannerSettings{Enabled: true},
		}

		var coloredBanner bytes.Buffer
		printBannerWithEnv(&coloredBanner, cfg, "", func() bool { return true }, noEnv)
		colored := coloredBanner.String()

		var plainBanner bytes.Buffer
		printBannerWithEnv(&plainBanner, cfg, "", func() bool { return false }, noEnv)
		plain := plainBanner.String()

		if strings.Contains(plain, "\x1b[") {
			t.Fatalf("non-tty banner must not contain ANSI codes, got:\n%q", plain)
		}
		info, ok := debug.ReadBuildInfo()
		if !ok {
			info = nil
		}
		version := runtime.Version()
		if info != nil && info.GoVersion != "" {
			version = info.GoVersion
		}
		version = strings.TrimPrefix(version, "go")
		wantTitle := ":: go " + version + " :-: go-mice " + frameworkversion.Version + " ::"
		if !strings.Contains(colored, ansiMatrixGreen+wantTitle+ansiReset) {
			t.Fatalf("expected Matrix green version footer in colored banner, got:\n%q", colored)
		}
		wantFooter := " " + wantTitle + "  (app: color-test | env: dev | version: 1.0.0)"
		if !strings.Contains(plain, wantFooter+"\n") {
			t.Fatalf("expected full version footer %q, got:\n%q", wantFooter, plain)
		}

		coloredLines := strings.Split(strings.TrimSuffix(colored, "\n\n"), "\n")
		plainLines := strings.Split(strings.TrimSuffix(plain, "\n\n"), "\n")
		if len(coloredLines) != len(plainLines) {
			t.Fatalf("banner line count mismatch: colored=%d plain=%d", len(coloredLines), len(plainLines))
		}

		for i, line := range coloredLines {
			stripped := stripANSI(line)
			if stripped != plainLines[i] {
				t.Errorf("line %d alignment changed:\n got: %q\nwant: %q", i+1, stripped, plainLines[i])
			}
			if i < len(bannerLines) && bannerLines[i].logo == "" && strings.Contains(line, "\x1b[") {
				t.Errorf("rat-only line %d must remain monochrome: %q", i+1, line)
			}
			if i < len(bannerLines) && bannerLines[i].logo != "" {
				if !strings.HasPrefix(line, bannerLines[i].rat+ansiMatrixGreen) {
					t.Errorf("line %d must keep rat monochrome and colorize only GO-MICE logo: %q", i+1, line)
				}
			}
		}

		out := writeLogsToFile(t, cfg, true, noEnv, func(log Logger) {
			log.Debug(context.Background(), "d")
			log.Info(context.Background(), "i")
			log.Warn(context.Background(), "w")
			log.Error(context.Background(), "e")
		})
		if !strings.Contains(out, "\x1b[") {
			t.Fatalf("expected ANSI color codes in TTY console output, got:\n%s", out)
		}
		for _, want := range []string{
			"\x1b[35mDEBUG\x1b[0m", "\x1b[35m|\x1b[0m",
			"\x1b[32mINFO \x1b[0m", "\x1b[32m|\x1b[0m",
			"\x1b[33mWARN \x1b[0m", "\x1b[33m|\x1b[0m",
			"\x1b[31mERROR\x1b[0m", "\x1b[31m|\x1b[0m",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("expected colored token %q in output:\n%s", want, out)
			}
		}
	})

	t.Run("console without tty omits ANSI codes", func(t *testing.T) {
		cfg := &config.AppConfig{
			Name: "plain-test",
			Log:  config.LogSettings{Level: "debug", Format: "console"},
		}
		out := writeLogsToFile(t, cfg, false, noEnv, func(log Logger) {
			log.Info(context.Background(), "i")
		})
		if strings.Contains(out, "\x1b[") {
			t.Fatalf("expected no ANSI codes without TTY, got:\n%s", out)
		}
	})

	t.Run("NO_COLOR omits ANSI codes even with explicit app.log.color=true", func(t *testing.T) {
		cfg := &config.AppConfig{
			Name: "nocolor-test",
			Log:  config.LogSettings{Level: "info", Format: "console", Color: boolPtr(true)},
		}
		noColor := func(k string) (string, bool) {
			if k == "NO_COLOR" {
				return "1", true
			}
			return "", false
		}
		out := writeLogsToFile(t, cfg, true, noColor, func(log Logger) {
			log.Info(context.Background(), "i")
		})
		if strings.Contains(out, "\x1b[") {
			t.Fatalf("expected no ANSI codes when NO_COLOR is set, got:\n%s", out)
		}
	})
}

func TestBannerUsesFrameworkVersion(t *testing.T) {
	previous := frameworkversion.Version
	frameworkversion.Version = "2.3.4-rc.1"
	t.Cleanup(func() { frameworkversion.Version = previous })

	cfg := &config.AppConfig{
		Name:   "banner-test",
		Log:    config.LogSettings{Format: "console"},
		Banner: config.BannerSettings{Enabled: true},
	}
	var out bytes.Buffer
	printBannerWithEnv(&out, cfg, "", func() bool { return false }, noEnv)
	if !strings.Contains(out.String(), " :-: go-mice 2.3.4-rc.1 ::") {
		t.Fatalf("framework version missing from banner: %s", out.String())
	}
}

func TestBuildGoVersion(t *testing.T) {
	for _, tc := range []struct {
		name string
		info *debug.BuildInfo
		want string
	}{
		{"build info", &debug.BuildInfo{GoVersion: "go1.26.12"}, "1.26.12"},
		{"without prefix", &debug.BuildInfo{GoVersion: "1.26.12"}, "1.26.12"},
		{"missing build info", nil, strings.TrimPrefix(runtime.Version(), "go")},
		{"empty build version", &debug.BuildInfo{}, strings.TrimPrefix(runtime.Version(), "go")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := buildGoVersion(tc.info); got != tc.want {
				t.Errorf("buildGoVersion = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestConsoleColumnAlignmentWithAndWithoutColor(t *testing.T) {
	for _, colored := range []bool{false, true} {
		name := "plain"
		if colored {
			name = "colored"
		}
		t.Run(name, func(t *testing.T) {
			cfg := &config.AppConfig{
				Name: "align-test",
				Log:  config.LogSettings{Level: "debug", Format: "console", Color: boolPtr(colored)},
			}

			out := writeLogsToFile(t, cfg, colored, noEnv, func(base Logger) {
				coreLog := base.Named("mice-core").WithoutCaller()
				regLog := base.Named("auto-registry").WithoutCaller()
				handlerLog := base.Named("PingHandler").WithoutCaller().With(String("version", "v1"))
				httpLog := base.Named("http-server").WithoutCaller()
				rtLog := base.Named("runtime").WithoutCaller()

				coreLog.Info(context.Background(), "core runtime initialized", String("app", "hello-api"))
				regLog.Info(context.Background(), "get     route registered", String("handler", "HealthLiveHandler"), String("path", "/health/live"))
				handlerLog.Info(context.Background(), "post    route registered", String("path", "/api/v1/ping"))
				httpLog.With(String("request_id", "2fe5310063de211a90eba181b07cbebc")).Warn(context.Background(), "http request completed", Int("status", 404))
				rtLog.Info(context.Background(), "context started", String("total_time", "2ms"))
				httpLog.With(String("request_id", "req-short")).Info(context.Background(), "plain message without json")
			})

			lines := strings.Split(strings.TrimSpace(out), "\n")
			if len(lines) != 6 {
				t.Fatalf("expected 6 lines, got %d:\n%s", len(lines), out)
			}
			if !strings.Contains(stripANSI(lines[1]), "auto-registry") || !strings.Contains(stripANSI(lines[2]), "PingHandler") {
				t.Fatalf("expected route registration origins, got:\n%s", out)
			}

			var ctxCol, pipeCol int
			for i, raw := range lines {
				if strings.Contains(raw, "\t") {
					t.Errorf("line %d must not contain tabs: %q", i, raw)
				}
				vis := stripANSI(raw)
				if strings.HasSuffix(vis, " ") {
					t.Errorf("line %d must not have trailing spaces: %q", i, vis)
				}

				gotCtx := strings.IndexByte(vis, '[')
				if i == 0 {
					ctxCol = gotCtx
				} else if gotCtx != ctxCol {
					t.Errorf("line %d '[' at col %d, want %d:\n%s", i, gotCtx, ctxCol, vis)
				}

				gotPipe := strings.IndexByte(vis, '|')
				if gotPipe < 0 {
					t.Fatalf("line %d missing '|' separator: %q", i, vis)
				}
				if i == 0 {
					pipeCol = gotPipe
				} else if gotPipe != pipeCol {
					t.Errorf("line %d '|' at col %d, want %d:\n%s", i, gotPipe, pipeCol, vis)
				}

				if idx := strings.IndexByte(vis, '{'); idx >= 0 {
					if !(gotCtx < gotPipe && gotPipe < idx) {
						t.Errorf("line %d expected '[' < '|' < '{', got %d, %d, %d:\n%s", i, gotCtx, gotPipe, idx, vis)
					}
				}
			}

			// Verify context width expansion is shared across cloned loggers.
			out2 := writeLogsToFile(t, cfg, colored, noEnv, func(base Logger) {
				a := base.Named("short").WithoutCaller()
				b := base.Named("very-long-component-name").WithoutCaller()
				b.With(String("request_id", "1234567890123456789012345678901234567890")).Info(context.Background(), "a slightly longer status message here", Int("n", 1))
				a.Info(context.Background(), "short msg", Int("n", 2))
			})
			lines2 := strings.Split(strings.TrimSpace(out2), "\n")
			if len(lines2) != 2 {
				t.Fatalf("expected 2 lines, got %d", len(lines2))
			}
			v0, v1 := stripANSI(lines2[0]), stripANSI(lines2[1])
			if strings.IndexByte(v0, '|') != strings.IndexByte(v1, '|') {
				t.Fatalf("expected shared context width to align '|' across cloned loggers:\n%s\n%s", v0, v1)
			}
		})
	}
}

func TestConsoleMessageFieldSeparation(t *testing.T) {
	messages := []string{
		"stopped",
		"shutting down",
		"a much longer message that exceeds the old message column width",
		"stopped   ",
		"",
	}
	for _, colored := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "colored"}[colored], func(t *testing.T) {
			cfg := &config.AppConfig{Log: config.LogSettings{Level: "info", Format: "console", Color: boolPtr(colored)}}
			out := writeLogsToFile(t, cfg, colored, noEnv, func(base Logger) {
				log := base.Named("mice-core").WithoutCaller()
				for _, message := range messages {
					log.Info(context.Background(), message, String("component", "core/runtime"))
				}
				log.Info(context.Background(), "stopped")
			})
			lines := strings.Split(strings.TrimSpace(out), "\n")
			if len(lines) != len(messages)+1 {
				t.Fatalf("unexpected logs: %s", out)
			}
			for i, message := range messages {
				parts := strings.SplitN(stripANSI(lines[i]), " | ", 2)
				if len(parts) != 2 {
					t.Fatalf("missing separator: %q", lines[i])
				}
				message = strings.TrimRight(message, " ")
				want := `{"component": "core/runtime"}`
				if message != "" {
					want = message + "  " + want
				}
				if parts[1] != want {
					t.Errorf("got %q, want %q", parts[1], want)
				}
			}
			if !strings.HasSuffix(stripANSI(lines[len(messages)]), " | stopped") {
				t.Errorf("unexpected fieldless log: %q", lines[len(messages)])
			}
		})
	}
}

func TestRouteRegistrationConsoleSourceWidth(t *testing.T) {
	tests := []struct {
		name, method, displayed string
	}{
		{"Short", "GET", "Short"},
		{"ExactlyTwentyLetters", "POST", "ExactlyTwentyLetters"},
		{"LongHandlerNameBeyondTwenty", "DELETE", "LongHandlerNameBeyon"},
		{"ééééééééééééééééééééExtra", "PATCH", "éééééééééééééééééééé"},
	}
	for _, colored := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "colored"}[colored], func(t *testing.T) {
			cfg := &config.AppConfig{
				Log: config.LogSettings{Level: "info", Format: "console", Color: boolPtr(colored)},
			}
			out := writeLogsToFile(t, cfg, colored, noEnv, func(base Logger) {
				for _, tc := range tests {
					log := base.Named(tc.name).WithoutCaller().With(String("version", "v1"))
					log.Info(context.Background(), routeRegisteredMessage(tc.method), String("path", "/example"))
				}
			})
			lines := strings.Split(strings.TrimSpace(out), "\n")
			if len(lines) != len(tests) {
				t.Fatalf("got %d lines, want %d: %s", len(lines), len(tests), out)
			}
			pipeColumn, messageColumn := -1, -1
			for i, raw := range lines {
				line := stripANSI(raw)
				parts := strings.SplitN(line, " | ", 2)
				if len(parts) != 2 {
					t.Fatalf("missing separator in %q", line)
				}
				left := []rune(parts[0])
				if len(left) < 20 || string(left[len(left)-20:]) != tests[i].displayed+strings.Repeat(" ", 20-len([]rune(tests[i].displayed))) {
					t.Errorf("incorrect 20-character source column: %q", line)
				}
				pipe := len(left) + 1
				msg := len([]rune(line[:strings.Index(line, "route registered")]))
				if i == 0 {
					pipeColumn, messageColumn = pipe, msg
				} else if pipe != pipeColumn || msg != messageColumn {
					t.Errorf("misaligned route log: %q", line)
				}
				jsonStart := strings.Index(parts[1], "{")
				if jsonStart < 0 {
					t.Fatalf("missing JSON fields: %q", line)
				}
				var fields map[string]any
				if err := json.Unmarshal([]byte(parts[1][jsonStart:]), &fields); err != nil {
					t.Fatal(err)
				}
				if _, exists := fields["handler"]; exists || fields["version"] != "v1" || fields["path"] != "/example" {
					t.Errorf("unexpected fields: %+v", fields)
				}
			}
		})
	}
}

func TestJSONRouteLoggerPreservesFullName(t *testing.T) {
	name := "LongHandlerNameBeyondTwenty"
	cfg := &config.AppConfig{Log: config.LogSettings{Level: "info", Format: "json"}}
	out := writeLogsToFile(t, cfg, false, noEnv, func(base Logger) {
		base.Named(name).WithoutCaller().With(String("version", "v1")).Info(context.Background(), routeRegisteredMessage("GET"), String("path", "/example"))
	})
	var fields map[string]any
	if err := json.Unmarshal([]byte(out), &fields); err != nil {
		t.Fatal(err)
	}
	if _, exists := fields["handler"]; exists || fields["logger"] != name || fields["version"] != "v1" || fields["path"] != "/example" {
		t.Fatalf("unexpected JSON log: %+v", fields)
	}
}

func TestConsoleContextIdentifierResolutionAndDeduplication(t *testing.T) {
	cfg := &config.AppConfig{
		Name: "ctx-test",
		Log:  config.LogSettings{Level: "debug", Format: "console", Color: boolPtr(false)},
	}

	out := writeLogsToFile(t, cfg, false, noEnv, func(base Logger) {
		base.Named("http-server").WithoutCaller().Info(context.Background(), "http server listening", String("addr", "127.0.0.1:8080"))
		base.With(String("request_id", "req-from-with")).Info(context.Background(), "handling request", String("method", "GET"))
		base.Info(context.Background(), "queued message processed", String("request_id", "req-from-entry"), String("queue", "ping.events"))
		base.With(String("context_scope", "order-sync")).Info(context.Background(), "syncing batch", Int("count", 3))
		base.Info(context.Background(), "cron tick", String("process", "nightly-cleanup"))
		base.With(String("context_scope", "bg-job")).Info(context.Background(), "overridden by request", String("request_id", "req-wins"))
	})

	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 6 {
		t.Fatalf("expected 6 log lines, got %d:\n%s", len(lines), out)
	}

	assertLine := func(idx int, wantTag string, wantSubstr string, forbidden []string) {
		t.Helper()
		line := lines[idx]
		if !strings.Contains(line, " INFO  ["+wantTag+"]") {
			t.Errorf("line %d expected aligned INFO + [%s], got: %q", idx, wantTag, line)
		}
		if wantSubstr != "" && !strings.Contains(line, wantSubstr) {
			t.Errorf("line %d missing %q: %q", idx, wantSubstr, line)
		}
		for _, f := range forbidden {
			if strings.Contains(line, f) {
				t.Errorf("line %d must not repeat %q: %q", idx, f, line)
			}
		}
	}

	assertLine(0, "application-context", "http server listening", []string{`"request_id"`, `"context_scope"`})
	assertLine(1, "req-from-with", `"method": "GET"`, []string{`"request_id"`})
	assertLine(2, "req-from-entry", `"queue": "ping.events"`, []string{`"request_id"`})
	assertLine(3, "order-sync", `"count": 3`, []string{`"context_scope"`})
	assertLine(4, "nightly-cleanup", `"process": "nightly-cleanup"`, nil)
	assertLine(5, "req-wins", "overridden by request", []string{`"request_id"`, `"context_scope"`})
}

func TestJSONFormatPreservesRequestIDAndContextScopeFields(t *testing.T) {
	cfg := &config.AppConfig{
		Name: "json-ctx-test",
		Log:  config.LogSettings{Level: "info", Format: "json"},
	}

	out := writeLogsToFile(t, cfg, true, noEnv, func(base Logger) {
		base.With(String("request_id", "req-json-1"), String("context_scope", "checkout")).Info(context.Background(), "order created")
	})

	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace([]byte(out)), &entry); err != nil {
		t.Fatalf("decode json log failed: %v (raw: %q)", err, out)
	}
	if entry["request_id"] != "req-json-1" {
		t.Errorf("expected request_id 'req-json-1', got %v", entry["request_id"])
	}
	if entry["context_scope"] != "checkout" {
		t.Errorf("expected context_scope 'checkout', got %v", entry["context_scope"])
	}
	if entry["msg"] != "order created" {
		t.Errorf("expected msg 'order created', got %v", entry["msg"])
	}
}

func TestDateFormatResolutionConsoleAndJSON(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"", defaultTimeLayout},
		{"iso8601", defaultTimeLayout},
		{"ISO8601", defaultTimeLayout},
		{"rfc3339", time.RFC3339},
		{"rfc3339nano", time.RFC3339Nano},
		{"time", "15:04:05.000"},
		{"15:04:05.000", "15:04:05.000"},
		{"2006-01-02 15:04:05", "2006-01-02 15:04:05"},
	}

	for _, tc := range cases {
		if got := resolveTimeLayout(tc.input); got != tc.want {
			t.Errorf("resolveTimeLayout(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}

	consoleCfg := &config.AppConfig{
		Name: "date-console",
		Log: config.LogSettings{
			Level:  "info",
			Format: "console",
			Color:  boolPtr(false),
			Date:   config.LogDateSettings{Format: "time"},
		},
	}
	consoleOut := writeLogsToFile(t, consoleCfg, false, noEnv, func(log Logger) {
		log.Named("mice-core").WithoutCaller().Info(context.Background(), "tick")
	})
	firstToken := strings.SplitN(strings.TrimSpace(consoleOut), " ", 2)[0]
	if _, err := time.Parse("15:04:05.000", firstToken); err != nil {
		t.Fatalf("expected console timestamp matching 15:04:05.000, got %q (%v)", firstToken, err)
	}

	jsonCfg := &config.AppConfig{
		Name: "date-json",
		Log: config.LogSettings{
			Level:  "info",
			Format: "json",
			Date:   config.LogDateSettings{Format: "2006-01-02 15:04:05"},
		},
	}
	jsonOut := writeLogsToFile(t, jsonCfg, false, noEnv, func(log Logger) {
		log.Info(context.Background(), "tick")
	})
	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace([]byte(jsonOut)), &entry); err != nil {
		t.Fatalf("decode json log: %v", err)
	}
	ts, _ := entry["timestamp"].(string)
	if _, err := time.Parse("2006-01-02 15:04:05", ts); err != nil {
		t.Fatalf("expected json timestamp matching '2006-01-02 15:04:05', got %q (%v)", ts, err)
	}
}

func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && s[j] != 'm' {
				j++
			}
			if j < len(s) {
				i = j + 1
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}
