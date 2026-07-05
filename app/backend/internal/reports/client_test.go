package reports

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStandardPOSTThenPaginationPOST(t *testing.T) {
	calls := 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("id:secret")) {
			t.Error("missing Basic Auth")
		}
		if calls == 1 {
			if r.Method != http.MethodPost {
				t.Errorf("first method=%s", r.Method)
			}
			if r.URL.Query().Get("limit") != "5000" {
				t.Errorf("limit query=%q", r.URL.Query().Get("limit"))
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["paginate_results"] != true {
				t.Errorf("body=%v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{map[string]any{"id": 1}}, "next_page_url": server.URL + "/cached?token=secret"})
			return
		}
		if r.Method != http.MethodPost {
			t.Errorf("page method=%s", r.Method)
		}
		var pageBody map[string]any
		_ = json.NewDecoder(r.Body).Decode(&pageBody)
		if len(pageBody) != 0 || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("standard page body=%v content_type=%q", pageBody, r.Header.Get("Content-Type"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}})
	}))
	defer server.Close()
	c := testClient(t, server.URL)
	pages := 0
	err := c.Run(context.Background(), "run-1", Definition{Key: "work_order", Kind: Standard, Endpoint: "work_order.json"}, map[string]any{"paginate_results": true}, func(_ int, _ Page) error { pages++; return nil })
	if err != nil || pages != 2 || calls != 2 {
		t.Fatalf("pages=%d calls=%d err=%v", pages, calls, err)
	}
}

func TestRollingLimiterUsesSevenRequestWindow(t *testing.T) {
	limiter := newRollingLimiter(7, 15*time.Second)
	now := time.Unix(100, 0)
	limiter.now = func() time.Time { return now }
	waits := 0
	limiter.sleep = func(_ context.Context, duration time.Duration) error {
		waits++
		now = now.Add(duration)
		return nil
	}
	for range 8 {
		if err := limiter.Wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if waits != 1 || len(limiter.times) != 1 {
		t.Fatalf("waits=%d current_window=%d", waits, len(limiter.times))
	}
}

func TestPaginationDoesNotConsumeInitialRunCapacity(t *testing.T) {
	calls := 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		next := ""
		if calls == 1 {
			next = server.URL + "/cached"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}, "next_page_url": next})
	}))
	defer server.Close()
	c := testClient(t, server.URL)
	if err := c.Run(context.Background(), "run", Definition{Key: "x", Kind: Standard, Endpoint: "x.json"}, nil, func(int, Page) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(c.limiter.times) != 1 {
		t.Fatalf("HTTP calls=%d limiter capacity used=%d", calls, len(c.limiter.times))
	}
}

func TestSavedGETHasNoBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method=%s", r.Method)
		}
		if r.ContentLength > 0 {
			t.Errorf("saved report had a body")
		}
		if r.URL.Query().Get("limit") != "5000" {
			t.Errorf("limit query=%q", r.URL.Query().Get("limit"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}})
	}))
	defer server.Close()
	c := testClient(t, server.URL)
	err := c.Run(context.Background(), "run", Definition{Key: "saved", Kind: Saved, UUID: "abc-123"}, nil, func(int, Page) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
}

func TestSavedPaginationRemainsGET(t *testing.T) {
	calls := 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodGet || r.ContentLength > 0 {
			t.Errorf("saved page method=%s length=%d", r.Method, r.ContentLength)
		}
		next := ""
		if calls == 1 {
			next = server.URL + "/cached?metadata_id=redacted"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}, "next_page_url": next})
	}))
	defer server.Close()
	c := testClient(t, server.URL)
	if err := c.Run(context.Background(), "run", Definition{Key: "saved", Kind: Saved, UUID: "uuid"}, nil, func(int, Page) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestPaginationLoopRejected(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}, "next_page_url": server.URL + "/loop"})
	}))
	defer server.Close()
	c := testClient(t, server.URL)
	err := c.Run(context.Background(), "run", Definition{Key: "x", Kind: Standard, Endpoint: "x.json"}, map[string]any{}, func(int, Page) error { return nil })
	if err == nil {
		t.Fatal("pagination loop accepted")
	}
}

func TestRetryClassification(t *testing.T) {
	tests := []struct{ status, wantCalls int }{{http.StatusUnauthorized, 1}, {http.StatusBadRequest, 1}, {http.StatusTooManyRequests, 4}, {http.StatusInternalServerError, 4}}
	for _, tt := range tests {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(tt.status) }))
			defer server.Close()
			c := testClient(t, server.URL)
			c.sleep = func(context.Context, time.Duration) error { return nil }
			_ = c.Run(context.Background(), "run", Definition{Key: "x", Kind: Standard, Endpoint: "x.json"}, map[string]any{}, func(int, Page) error { return nil })
			if calls != tt.wantCalls {
				t.Fatalf("calls=%d want=%d", calls, tt.wantCalls)
			}
		})
	}
}

func TestMalformedAndMissingResultsRejected(t *testing.T) {
	for name, body := range map[string]string{"malformed": "{", "missing": "{}"} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
			defer server.Close()
			c := testClient(t, server.URL)
			if err := c.Run(context.Background(), "run", Definition{Key: "x", Kind: Standard, Endpoint: "x.json"}, map[string]any{}, func(int, Page) error { return nil }); err == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
}

func TestOversizedResponseRejected(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"results":[]}`)) }))
	defer server.Close()
	c := testClient(t, server.URL)
	c.maxResponseBytes = 4
	err := c.Run(context.Background(), "run", Definition{Key: "x", Kind: Standard, Endpoint: "x.json"}, map[string]any{}, func(int, Page) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("err=%v", err)
	}
}

func TestExpiredCacheIsNotRetried(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(http.StatusGone) }))
	defer server.Close()
	c := testClient(t, server.URL)
	err := c.Run(context.Background(), "run", Definition{Key: "x", Kind: Standard, Endpoint: "x.json"}, map[string]any{}, func(int, Page) error { return nil })
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusGone || httpErr.Retryable || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestRetryAfterAndNetworkRetry(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}})
	}))
	defer server.Close()
	c := testClient(t, server.URL)
	var waited time.Duration
	c.sleep = func(_ context.Context, duration time.Duration) error { waited = duration; return nil }
	if err := c.Run(context.Background(), "run", Definition{Key: "x", Kind: Standard, Endpoint: "x.json"}, map[string]any{}, func(int, Page) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || waited != 2*time.Second {
		t.Fatalf("calls=%d waited=%s", calls, waited)
	}

	networkCalls := 0
	c.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		networkCalls++
		return nil, errors.New("connection reset")
	})
	c.maxRetries = 2
	c.sleep = func(context.Context, time.Duration) error { return nil }
	_ = c.Run(context.Background(), "run", Definition{Key: "x", Kind: Standard, Endpoint: "x.json"}, map[string]any{}, func(int, Page) error { return nil })
	if networkCalls != 3 {
		t.Fatalf("network calls=%d", networkCalls)
	}
}

func TestLogsAndErrorsRedactSecrets(t *testing.T) {
	var logs bytes.Buffer
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}, "next_page_url": server.URL + "/cached?metadata_id=very-secret-token"})
	}))
	defer server.Close()
	c := testClient(t, server.URL)
	c.secret = "client-secret-value"
	c.logger = slog.New(slog.NewTextHandler(&logs, nil))
	err := c.Run(context.Background(), "run", Definition{Key: "x", Kind: Standard, Endpoint: "x.json"}, map[string]any{}, func(int, Page) error { return nil })
	combined := logs.String()
	if err != nil {
		combined += err.Error()
	}
	for _, secret := range []string{"client-secret-value", "very-secret-token", "metadata_id"} {
		if strings.Contains(combined, secret) {
			t.Fatalf("secret %q leaked in %s", secret, combined)
		}
	}
}

func TestPaginationHostBoundary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}, "next_page_url": "https://evil.example/cached"})
	}))
	defer server.Close()
	c := testClient(t, server.URL)
	err := c.Run(context.Background(), "run", Definition{Key: "x", Kind: Standard, Endpoint: "x.json"}, map[string]any{}, func(int, Page) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("err=%v", err)
	}
}

func TestProductionBaseURLRequiresHTTPS(t *testing.T) {
	if _, err := NewClient("http://customer.appfolio.com", "id", "secret", 5000, time.Second); err == nil {
		t.Fatal("insecure production URL accepted")
	}
	if _, err := NewClient("https://customer.appfolio.com", "id", "secret", 5000, time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestCancellationStopsRetrySleep(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer server.Close()
	c := testClient(t, server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	c.sleep = func(context.Context, time.Duration) error { cancel(); return context.Canceled }
	err := c.Run(ctx, "run", Definition{Key: "x", Kind: Standard, Endpoint: "x.json"}, map[string]any{}, func(int, Page) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func TestRollingLimiterWaitsAfterSeven(t *testing.T) {
	now := time.Unix(100, 0)
	waits := 0
	l := newRollingLimiter(7, 15*time.Second)
	l.now = func() time.Time { return now }
	l.sleep = func(context.Context, time.Duration) error { waits++; now = now.Add(15 * time.Second); return nil }
	for i := 0; i < 8; i++ {
		if err := l.Wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if waits != 1 {
		t.Fatalf("waits=%d", waits)
	}
}

func testClient(t *testing.T, base string) *Client {
	t.Helper()
	c, err := NewClient(base, "id", "secret", 5000, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c.logger = slog.New(slog.NewTextHandler(ioDiscard{}, nil))
	return c
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}
