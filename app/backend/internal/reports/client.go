package reports

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/example/appfolio-ai-assistant/backend/internal/config"
)

const maxResponseBytes = 64 << 20

type Page struct {
	Results     []map[string]any `json:"results"`
	NextPageURL string           `json:"next_page_url"`
}

type Runner interface {
	Run(context.Context, string, Definition, map[string]any, func(int, Page) error) error
}

func NewConfiguredRunner(cfg config.Config) (Runner, error) {
	if cfg.AppFolioMode == "fixtures" {
		return FixtureRunner{}, nil
	}
	if cfg.AppFolioBaseURL == "" {
		return nil, errors.New("APPFOLIO_BASE_URL is required in official mode")
	}
	return NewClient(cfg.AppFolioBaseURL, cfg.AppFolioClientID, cfg.AppFolioClientSecret, cfg.PageSize, cfg.Timeout)
}

type HTTPError struct {
	StatusCode int
	RequestID  string
	Retryable  bool
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("AppFolio returned HTTP %d (request_id=%s)", e.StatusCode, e.RequestID)
}

type Client struct {
	base             *url.URL
	id               string
	secret           string
	pageSize         int
	http             *http.Client
	limiter          *rollingLimiter
	logger           *slog.Logger
	maxRetries       int
	maxResponseBytes int64
	sleep            func(context.Context, time.Duration) error
}

func NewClient(baseURL, id, secret string, pageSize int, timeout time.Duration) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/") + "/")
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("APPFOLIO_BASE_URL must be an absolute URL")
	}
	if u.Scheme != "https" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" {
		return nil, fmt.Errorf("APPFOLIO_BASE_URL must use HTTPS")
	}
	if pageSize < 1 || pageSize > 5000 {
		return nil, fmt.Errorf("page size must be between 1 and 5000")
	}
	return &Client{
		base: u, id: id, secret: secret, pageSize: pageSize,
		http: &http.Client{Timeout: timeout}, limiter: newRollingLimiter(7, 15*time.Second),
		logger: slog.Default(), maxRetries: 3, sleep: sleepContext,
		maxResponseBytes: maxResponseBytes,
	}, nil
}

// Run rate-limits only the initial report execution. AppFolio explicitly exempts
// next_page_url requests because they read an already cached report execution.
func (c *Client) Run(ctx context.Context, runID string, d Definition, payload map[string]any, consume func(int, Page) error) error {
	if c.id == "" || c.secret == "" {
		return errors.New("AppFolio credentials are not configured")
	}
	method, target, body, err := c.initialRequest(d, payload)
	if err != nil {
		return err
	}
	if err = c.limiter.Wait(ctx); err != nil {
		return err
	}

	seen := map[string]struct{}{}
	for pageNumber := 1; target != ""; pageNumber++ {
		absolute, resolveErr := c.resolveURL(target)
		if resolveErr != nil {
			return resolveErr
		}
		if _, duplicate := seen[absolute]; duplicate {
			return fmt.Errorf("pagination loop detected at %s", redactURL(absolute))
		}
		seen[absolute] = struct{}{}
		started := time.Now()
		page, requestID, requestErr := c.request(ctx, method, absolute, body)
		if requestErr != nil {
			c.logger.Warn("AppFolio report page failed", "report_key", d.Key, "run_id", runID, "page", pageNumber, "duration_ms", time.Since(started).Milliseconds(), "error", requestErr)
			return requestErr
		}
		c.logger.Info("AppFolio report page received", "report_key", d.Key, "run_id", runID, "page", pageNumber, "rows", len(page.Results), "duration_ms", time.Since(started).Milliseconds(), "request_id", requestID)
		if err = consume(pageNumber, page); err != nil {
			return err
		}
		target = page.NextPageURL
		if d.Kind == Standard {
			method, body = http.MethodPost, []byte(`{}`)
		} else {
			method, body = http.MethodGet, nil
		}
	}
	return nil
}

func (c *Client) initialRequest(d Definition, payload map[string]any) (string, string, []byte, error) {
	switch d.Kind {
	case Standard:
		copyPayload := make(map[string]any, len(payload)+1)
		for key, value := range payload {
			copyPayload[key] = value
		}
		copyPayload["paginate_results"] = true
		encoded, err := json.Marshal(copyPayload)
		return http.MethodPost, "api/v2/reports/" + d.Endpoint + "?limit=" + strconv.Itoa(c.pageSize), encoded, err
	case Saved:
		if d.UUID == "" {
			return "", "", nil, errors.New("saved report UUID is not configured")
		}
		return http.MethodGet, "api/v2/reports/saved/" + url.PathEscape(d.UUID) + ".json?limit=" + strconv.Itoa(c.pageSize), nil, nil
	default:
		return "", "", nil, fmt.Errorf("unsupported report kind %q", d.Kind)
	}
}

func (c *Client) resolveURL(reference string) (string, error) {
	u, err := url.Parse(reference)
	if err != nil {
		return "", fmt.Errorf("invalid pagination URL: %w", err)
	}
	resolved := c.base.ResolveReference(u)
	if resolved.Scheme != "https" && resolved.Hostname() != "localhost" && resolved.Hostname() != "127.0.0.1" {
		return "", errors.New("pagination URL must use HTTPS outside local tests")
	}
	// Cached URLs may use another AppFolio host, but credentials must never be
	// forwarded to an unrelated domain.
	if !sameAppFolioHost(c.base.Hostname(), resolved.Hostname()) {
		return "", errors.New("pagination URL points outside the configured AppFolio host")
	}
	return resolved.String(), nil
}

func (c *Client) request(ctx context.Context, method, target string, body []byte) (Page, string, error) {
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
		if err != nil {
			return Page{}, "", err
		}
		req.SetBasicAuth(c.id, c.secret)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, requestErr := c.http.Do(req)
		if requestErr != nil {
			if attempt < c.maxRetries {
				if err = c.sleep(ctx, retryDelay(attempt, "")); err != nil {
					return Page{}, "", err
				}
				continue
			}
			return Page{}, "", errors.New("AppFolio network request failed after retry budget")
		}
		data, readErr := io.ReadAll(io.LimitReader(res.Body, c.maxResponseBytes+1))
		res.Body.Close()
		requestID := res.Header.Get("X-Request-ID")
		if readErr != nil {
			return Page{}, requestID, readErr
		}
		if int64(len(data)) > c.maxResponseBytes {
			return Page{}, requestID, fmt.Errorf("report response exceeds %d bytes", c.maxResponseBytes)
		}
		retryable := res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500
		if retryable && attempt < c.maxRetries {
			if err = c.sleep(ctx, retryDelay(attempt, res.Header.Get("Retry-After"))); err != nil {
				return Page{}, requestID, err
			}
			continue
		}
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return Page{}, requestID, &HTTPError{StatusCode: res.StatusCode, RequestID: requestID, Retryable: retryable}
		}
		var page Page
		if err = json.Unmarshal(data, &page); err != nil {
			return Page{}, requestID, fmt.Errorf("malformed report response: %w", err)
		}
		if page.Results == nil {
			return Page{}, requestID, errors.New("report response has no results array")
		}
		return page, requestID, nil
	}
	return Page{}, "", errors.New("retry budget exhausted")
}

func retryDelay(attempt int, retryAfter string) time.Duration {
	if seconds, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	return time.Duration(1<<attempt)*time.Second + time.Duration(rand.Intn(250))*time.Millisecond
}

func sleepContext(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "[invalid-url]"
	}
	u.RawQuery, u.Fragment, u.User = "", "", nil
	return u.String()
}

func sameAppFolioHost(configured, candidate string) bool {
	configured, candidate = strings.ToLower(configured), strings.ToLower(candidate)
	return candidate == configured || strings.HasSuffix(candidate, "."+configured)
}

type rollingLimiter struct {
	mu     sync.Mutex
	times  []time.Time
	limit  int
	window time.Duration
	now    func() time.Time
	sleep  func(context.Context, time.Duration) error
}

func newRollingLimiter(limit int, window time.Duration) *rollingLimiter {
	return &rollingLimiter{limit: limit, window: window, now: time.Now, sleep: sleepContext}
}
func (l *rollingLimiter) Wait(ctx context.Context) error {
	for {
		l.mu.Lock()
		now := l.now()
		firstCurrent := 0
		for firstCurrent < len(l.times) && now.Sub(l.times[firstCurrent]) >= l.window {
			firstCurrent++
		}
		l.times = l.times[firstCurrent:]
		if len(l.times) < l.limit {
			l.times = append(l.times, now)
			l.mu.Unlock()
			return nil
		}
		wait := l.times[0].Add(l.window).Sub(now)
		l.mu.Unlock()
		if err := l.sleep(ctx, wait); err != nil {
			return err
		}
	}
}
