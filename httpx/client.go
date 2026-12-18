package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"time"
)

// Client ek hardened, pooled HTTP client wrapper hai jo timeouts, retries,
// aur response size limits ko safely handle karta hai.
type Client struct {
	httpClient   *http.Client
	maxRetries   int
	retryWait    time.Duration
	maxBodyBytes int64
}

// ClientOption functional option hai jo Client ko configure karta hai.
type ClientOption func(*Client)

// WithTimeout client ke request timeout ko set karta hai (default: 10s).
// Agar d default ResponseHeaderTimeout se bada hai toh transport ka ResponseHeaderTimeout bhi adjust hota hai.
func WithTimeout(d time.Duration) ClientOption {
	return func(c *Client) {
		if d > 0 {
			c.httpClient.Timeout = d
			if tr, ok := c.httpClient.Transport.(*http.Transport); ok && d > tr.ResponseHeaderTimeout {
				tr.ResponseHeaderTimeout = d
			}
		}
	}
}

// WithResponseHeaderTimeout server ke headers wait karne ka max timeout set karta hai (default: 10s).
func WithResponseHeaderTimeout(d time.Duration) ClientOption {
	return func(c *Client) {
		if d > 0 {
			if tr, ok := c.httpClient.Transport.(*http.Transport); ok {
				tr.ResponseHeaderTimeout = d
			}
		}
	}
}

// WithRetries transient failures (429, 502, 503, 504, network errors) par max retry attempts set karta hai.
// Default: 0 (no automatic retry). Sirf idempotent methods (GET, HEAD, PUT, DELETE) retry hote hain.
func WithRetries(maxRetries int) ClientOption {
	return func(c *Client) {
		if maxRetries >= 0 {
			c.maxRetries = maxRetries
		}
	}
}

// WithMaxBodyBytes response body read karne ki max byte limit set karta hai (default: 10MB, OOM protection).
func WithMaxBodyBytes(limit int64) ClientOption {
	return func(c *Client) {
		if limit > 0 {
			c.maxBodyBytes = limit
		}
	}
}

// WithTransport custom http.RoundTripper (e.g. testing ya custom TLS) set karta hai.
func WithTransport(rt http.RoundTripper) ClientOption {
	return func(c *Client) {
		if rt != nil {
			c.httpClient.Transport = rt
		}
	}
}

// WithNetwork DialContext ka network ("tcp", "tcp4", ya "tcp6") set karta hai.
// .env me HTTP_NETWORK=tcp4 rakhkar IPv6 geo-blocks se bacha ja sakta hai aur baad me bina code badle switch kar sakte hain.
func WithNetwork(network string) ClientOption {
	return func(c *Client) {
		if network != "tcp" && network != "tcp4" && network != "tcp6" {
			return
		}
		if tr, ok := c.httpClient.Transport.(*http.Transport); ok {
			dialer := &net.Dialer{
				Timeout:   3 * time.Second,
				KeepAlive: 30 * time.Second,
			}
			tr.DialContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
				return dialer.DialContext(ctx, network, addr)
			}
		}
	}
}

// NewClient ek production-tuned HTTP client banata hai (connection pooling + dial/header timeouts).
func NewClient(opts ...ClientOption) *Client {
	transport := &http.Transport{
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   10,
		MaxConnsPerHost:       100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DialContext: (&net.Dialer{
			Timeout:   3 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
	}

	c := &Client{
		httpClient: &http.Client{
			Timeout:   10 * time.Second,
			Transport: transport,
		},
		maxRetries:   0,
		retryWait:    100 * time.Millisecond,
		maxBodyBytes: 10 << 20, // 10 MB
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Do request execute karta hai aur configured retries (with exponential backoff + jitter + Retry-After) apply karta hai.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	if req == nil {
		return nil, errors.New("httpx: request cannot be nil")
	}

	canRetry := isIdempotentMethod(req.Method) && (req.Body == nil || req.GetBody != nil)
	attempts := 1
	if canRetry && c.maxRetries > 0 {
		attempts += c.maxRetries
	}

	var lastErr error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			// Retry se pehle request body rewind karein agar GetBody available ho
			if req.Body != nil && req.GetBody != nil {
				bodyCopy, err := req.GetBody()
				if err != nil {
					return nil, fmt.Errorf("httpx: rewind body: %w", err)
				}
				req.Body = bodyCopy
			}
		}

		resp, err := c.httpClient.Do(req)
		if err == nil && !shouldRetryStatus(resp.StatusCode) {
			return resp, nil
		}

		var retryDelay time.Duration
		if err != nil {
			lastErr = fmt.Errorf("httpx: %s %s: %w", req.Method, req.URL.Redacted(), err)
		} else {
			lastErr = fmt.Errorf("httpx: %s %s returned status %d", req.Method, req.URL.Redacted(), resp.StatusCode)
			retryDelay = parseRetryAfter(resp.Header.Get("Retry-After"))
			// Connection reuse ke liye body drain karke close karein
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
		}

		if i == attempts-1 || req.Context().Err() != nil {
			break
		}

		if retryDelay <= 0 {
			base := c.retryWait * time.Duration(1<<i)
			jitter := time.Duration(rand.Int64N(int64(c.retryWait) + 1))
			retryDelay = base + jitter
		}

		timer := time.NewTimer(retryDelay)
		select {
		case <-req.Context().Done():
			timer.Stop()
			return nil, req.Context().Err()
		case <-timer.C:
		}
	}

	return nil, lastErr
}

// GetJSON URL par GET request bhejkar response JSON ko type T me decode karta hai (size-limited & leak-free).
func GetJSON[T any](ctx context.Context, c *Client, url string) (T, error) {
	var zero T
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return zero, fmt.Errorf("httpx: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	return DoJSON[T](c, req)
}

// PostJSON payload ko JSON encode karke POST bhejta hai aur response ko type Res me decode karta hai.
func PostJSON[Req any, Res any](ctx context.Context, c *Client, url string, payload Req) (Res, error) {
	var zero Res
	if ctx == nil {
		ctx = context.Background()
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return zero, fmt.Errorf("httpx: encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return zero, fmt.Errorf("httpx: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	return DoJSON[Res](c, req)
}

// DoJSON kisi bhi custom *http.Request (e.g. Authorization header, PUT/PATCH) ko execute karke
// response JSON ko size-limited tareeke se type T me decode karta hai.
func DoJSON[T any](c *Client, req *http.Request) (T, error) {
	var zero T
	if c == nil {
		c = NewClient()
	}

	resp, err := c.Do(req)
	if err != nil {
		return zero, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	limited := io.LimitReader(resp.Body, c.maxBodyBytes)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(limited, 2048))
		msg := bytes.TrimSpace(errBody)
		if len(msg) == 0 {
			msg = []byte("(empty body)")
		}
		return zero, fmt.Errorf("httpx: %s %s returned status %d: %s", req.Method, req.URL.Redacted(), resp.StatusCode, msg)
	}

	var out T
	if err := json.NewDecoder(limited).Decode(&out); err != nil {
		return zero, fmt.Errorf("httpx: decode %s %s response: %w", req.Method, req.URL.Redacted(), err)
	}
	return out, nil
}

func isIdempotentMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions:
		return true
	default:
		return false
	}
}

func shouldRetryStatus(code int) bool {
	return code == http.StatusTooManyRequests ||
		code == http.StatusBadGateway ||
		code == http.StatusServiceUnavailable ||
		code == http.StatusGatewayTimeout
}

func parseRetryAfter(val string) time.Duration {
	if val == "" {
		return 0
	}
	const maxRetryAfter = 60 * time.Second

	if secs, err := strconv.Atoi(val); err == nil && secs > 0 {
		d := time.Duration(secs) * time.Second
		if d > maxRetryAfter {
			return maxRetryAfter
		}
		return d
	}
	if t, err := http.ParseTime(val); err == nil {
		if d := time.Until(t); d > 0 {
			if d > maxRetryAfter {
				return maxRetryAfter
			}
			return d
		}
	}
	return 0
}
