package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDayAtUsesCallerTimezone(t *testing.T) {
	now := time.Date(2026, time.November, 18, 2, 30, 0, 0, time.UTC)
	got, err := dayAt(now, "America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	if got.Date != "2026-11-17" || got.Weekday != "Tuesday" {
		t.Fatalf("today = %s %s, want 2026-11-17 Tuesday", got.Date, got.Weekday)
	}
	if got.Timezone != "America/New_York" {
		t.Fatalf("timezone = %q", got.Timezone)
	}
	if got.Tomorrow.Date != "2026-11-18" || got.Tomorrow.Weekday != "Wednesday" {
		t.Fatalf("tomorrow = %+v", got.Tomorrow)
	}
	if got.Yesterday.Date != "2026-11-16" || got.Yesterday.Weekday != "Monday" {
		t.Fatalf("yesterday = %+v", got.Yesterday)
	}
	if got.Text != "Today is Tuesday" {
		t.Fatalf("text = %q", got.Text)
	}
}

func TestDayAtCalendarArithmeticAcrossDST(t *testing.T) {
	now := time.Date(2026, time.March, 8, 5, 30, 0, 0, time.UTC)
	got, err := dayAt(now, "America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	if got.Date != "2026-03-08" || got.Weekday != "Sunday" {
		t.Fatalf("today = %s %s", got.Date, got.Weekday)
	}
	if got.Yesterday.Date != "2026-03-07" || got.Tomorrow.Date != "2026-03-09" {
		t.Fatalf("date arithmetic crossed DST incorrectly: yesterday=%+v tomorrow=%+v", got.Yesterday, got.Tomorrow)
	}
}

func TestDayAtRejectsMissingOrNonIanaTimezone(t *testing.T) {
	now := time.Date(2026, time.November, 18, 12, 0, 0, 0, time.UTC)
	for _, timezone := range []string{"", "   ", "Local", "Not/A_Real_Zone"} {
		t.Run(timezone, func(t *testing.T) {
			if _, err := dayAt(now, timezone); err == nil {
				t.Fatalf("dayAt accepted invalid timezone %q", timezone)
			}
		})
	}
}


func TestToolserverHostAndOriginAllowlist(t *testing.T) {
	t.Setenv("TOOLSERVER_ALLOWED_HOSTS", "")
	t.Setenv("TOOLSERVER_ALLOWED_ORIGINS", "")

	for _, host := range []string{"localhost", "localhost:8000", "127.0.0.1", "127.0.0.1:8000", "[::1]:8000"} {
		if !allowedHost(host) {
			t.Errorf("default loopback host %q was rejected", host)
		}
	}
	if allowedHost("mcp.attacker.example") {
		t.Error("non-loopback Host was accepted")
	}
	if allowedOrigin("https://attacker.example") {
		t.Error("Origin was accepted without an explicit allowlist")
	}

	t.Setenv("TOOLSERVER_ALLOWED_HOSTS", "mcp.example.test")
	t.Setenv("TOOLSERVER_ALLOWED_ORIGINS", "https://app.example.test")
	if !allowedHost("localhost:8000") {
		t.Error("custom Host allowlist removed the loopback health-check host")
	}
	if !allowedHost("mcp.example.test") || !allowedOrigin("https://app.example.test") {
		t.Error("explicit Host and Origin allowlists were not honored")
	}
}

func TestToolserverLoopbackBrowserOriginsAllowedByDefault(t *testing.T) {
	t.Setenv("TOOLSERVER_ALLOWED_ORIGINS", "")

	for _, origin := range []string{
		"http://localhost:8080",
		"http://127.0.0.1:5173",
		"http://[::1]:3000",
		"https://localhost:8443",
	} {
		if !allowedOrigin(origin) {
			t.Errorf("loopback browser origin %q was rejected by default", origin)
		}
	}

	for _, origin := range []string{
		"https://attacker.example",
		"http://localhost.attacker.example:8080",
		"http://127.0.0.1.attacker.example:8080",
		"null",
		"file://localhost",
		"http://user@localhost:8080",
		"http://localhost:8080/path",
	} {
		if allowedOrigin(origin) {
			t.Errorf("non-loopback or malformed browser origin %q was accepted", origin)
		}
	}
}

func TestToolserverLoopbackBrowserOriginCORSPreflight(t *testing.T) {
	t.Setenv("TOOLSERVER_ALLOWED_HOSTS", "")
	t.Setenv("TOOLSERVER_ALLOWED_ORIGINS", "")

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	handler := requestSecurity(next)

	preflight := httptest.NewRequest(http.MethodOptions, "http://localhost:8000/mcp", nil)
	preflight.Host = "localhost:8000"
	preflight.Header.Set("Origin", "http://localhost:8080")
	preflight.Header.Set("Access-Control-Request-Method", http.MethodPost)
	preflight.Header.Set("Access-Control-Request-Headers", "content-type, mcp-protocol-version")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, preflight)

	if response.Code != http.StatusNoContent {
		t.Fatalf("loopback preflight status = %d, want 204: %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:8080" {
		t.Errorf("Access-Control-Allow-Origin = %q, want the requesting loopback origin", got)
	}
}

func TestToolserverCORSPreflightAndActualRequest(t *testing.T) {
	t.Setenv("TOOLSERVER_ALLOWED_HOSTS", "")
	t.Setenv("TOOLSERVER_ALLOWED_ORIGINS", "https://app.example.test")

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	handler := requestSecurity(next)

	preflight := httptest.NewRequest(http.MethodOptions, "http://localhost:8000/mcp", nil)
	preflight.Host = "localhost:8000"
	preflight.Header.Set("Origin", "https://app.example.test")
	preflight.Header.Set("Access-Control-Request-Method", http.MethodPost)
	preflight.Header.Set("Access-Control-Request-Headers", "content-type, authorization, mcp-protocol-version, x-client-id")
	preflightResponse := httptest.NewRecorder()
	handler.ServeHTTP(preflightResponse, preflight)
	if preflightResponse.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204: %s", preflightResponse.Code, preflightResponse.Body.String())
	}
	for name, want := range map[string]string{
		"Access-Control-Allow-Origin": "https://app.example.test",
		"Access-Control-Allow-Methods": "GET, POST, DELETE",
		"Access-Control-Allow-Headers": "content-type, authorization, mcp-protocol-version, x-client-id",
	} {
		if got := preflightResponse.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	actual := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	actual.Host = "localhost:8000"
	actual.Header.Set("Origin", "https://app.example.test")
	actualResponse := httptest.NewRecorder()
	handler.ServeHTTP(actualResponse, actual)
	if actualResponse.Code != http.StatusAccepted {
		t.Fatalf("actual request status = %d, want 202", actualResponse.Code)
	}
	if got := actualResponse.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.test" {
		t.Errorf("actual response ACAO = %q", got)
	}
	if got := actualResponse.Header().Get("Vary"); got != "Origin" {
		t.Errorf("actual response Vary = %q, want Origin", got)
	}
}

func TestToolserverCORSRejectsUnlistedOriginsMethodsAndHeaders(t *testing.T) {
	t.Setenv("TOOLSERVER_ALLOWED_HOSTS", "")
	t.Setenv("TOOLSERVER_ALLOWED_ORIGINS", "https://app.example.test")
	handler := requestSecurity(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name, origin, method, headers string
	}{
		{name: "unlisted origin", origin: "https://attacker.example", method: http.MethodPost},
		{name: "unlisted method", origin: "https://app.example.test", method: http.MethodPut},
		{name: "unlisted header", origin: "https://app.example.test", method: http.MethodPost, headers: "x-unapproved"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodOptions, "http://localhost:8000/mcp", nil)
			r.Host = "localhost:8000"
			r.Header.Set("Origin", tt.origin)
			r.Header.Set("Access-Control-Request-Method", tt.method)
			r.Header.Set("Access-Control-Request-Headers", tt.headers)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", w.Code)
			}
		})
	}
}