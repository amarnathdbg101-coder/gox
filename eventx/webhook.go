package eventx

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// SignatureHeader is the default HTTP header carrying the replay-protected HMAC signature.
	SignatureHeader = "X-Event-Signature"
)

// SignWebhook computes a replay-protected HMAC-SHA256 signature header in the format:
// "t=<unix_seconds>,v1=<hex_hmac>" over "<unix_seconds>.<payload>".
func SignWebhook(secret, payload []byte, now time.Time) (string, error) {
	if len(secret) == 0 {
		return "", ErrEmptySecret
	}
	if now.IsZero() {
		now = time.Now()
	}
	ts := strconv.FormatInt(now.Unix(), 10)
	sig := computeWebhookMAC(secret, ts, payload)
	return "t=" + ts + ",v1=" + hex.EncodeToString(sig), nil
}

// VerifyWebhook validates a webhook signature header against secret and payload, enforcing
// replay protection within tolerance (e.g. 5 * time.Minute).
func VerifyWebhook(secret, payload []byte, header string, tolerance time.Duration) error {
	return verifyWebhookAt(secret, payload, header, tolerance, time.Now())
}

// VerifyWebhookMiddleware creates an HTTP middleware that verifies incoming webhooks' HMAC X-Event-Signature
// and rewinds r.Body so downstream HTTP handlers can read the payload cleanly.
func VerifyWebhookMiddleware(secret []byte, tolerance time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(secret) == 0 {
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
			header := r.Header.Get(SignatureHeader)
			if header == "" {
				http.Error(w, "missing webhook signature", http.StatusUnauthorized)
				return
			}

			body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
			if err != nil {
				http.Error(w, "failed to read body", http.StatusBadRequest)
				return
			}
			_ = r.Body.Close()
			r.Body = io.NopCloser(bytes.NewReader(body))

			if err := VerifyWebhook(secret, body, header, tolerance); err != nil {
				http.Error(w, "invalid webhook signature", http.StatusUnauthorized)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func verifyWebhookAt(secret, payload []byte, header string, tolerance time.Duration, now time.Time) error {
	if len(secret) == 0 {
		return ErrEmptySecret
	}
	if len(header) == 0 || len(header) > 512 {
		return ErrMalformedSignatureHeader
	}
	tsStr, sigHex, ok := parseSignatureHeader(header)
	if !ok {
		return ErrMalformedSignatureHeader
	}

	tsSec, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return ErrMalformedSignatureHeader
	}

	if tolerance > 0 {
		nowSec := now.Unix()
		var diff uint64
		if nowSec >= tsSec {
			diff = uint64(nowSec - tsSec)
		} else {
			diff = uint64(tsSec - nowSec)
		}
		if diff > uint64(tolerance.Seconds()) {
			return ErrSignatureExpired
		}
	}

	providedSig, err := hex.DecodeString(sigHex)
	if err != nil || len(providedSig) != sha256.Size {
		return ErrMalformedSignatureHeader
	}

	expectedSig := computeWebhookMAC(secret, tsStr, payload)
	if !hmac.Equal(providedSig, expectedSig) {
		return ErrInvalidSignature
	}
	return nil
}

func computeWebhookMAC(secret []byte, ts string, payload []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(payload)
	return mac.Sum(nil)
}

func parseSignatureHeader(header string) (ts, v1 string, ok bool) {
	for len(header) > 0 {
		var part string
		if idx := strings.IndexByte(header, ','); idx >= 0 {
			part = header[:idx]
			header = header[idx+1:]
		} else {
			part = header
			header = ""
		}
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "t=") {
			ts = strings.TrimPrefix(part, "t=")
		} else if strings.HasPrefix(part, "v1=") {
			v1 = strings.TrimPrefix(part, "v1=")
		}
	}
	return ts, v1, ts != "" && v1 != ""
}

// WebhookDispatcher delivers HMAC-signed JSON webhooks with exponential backoff + jitter retries.
type WebhookDispatcher struct {
	client      *http.Client
	maxAttempts int
	baseBackoff time.Duration
	maxBackoff  time.Duration
}

// DispatcherOption configures a WebhookDispatcher.
type DispatcherOption func(*WebhookDispatcher)

// WithHTTPClient sets a custom *http.Client (defaults to 10s timeout client).
func WithHTTPClient(c *http.Client) DispatcherOption {
	return func(d *WebhookDispatcher) {
		if c != nil {
			d.client = c
		}
	}
}

// WithWebhookRetries sets max delivery attempts and backoff bounds (default 4 attempts, 100ms..5s).
func WithWebhookRetries(maxAttempts int, base, max time.Duration) DispatcherOption {
	return func(d *WebhookDispatcher) {
		if maxAttempts > 0 {
			d.maxAttempts = maxAttempts
		}
		if base > 0 {
			d.baseBackoff = base
		}
		if max > 0 {
			d.maxBackoff = max
		}
	}
}

// NewWebhookDispatcher creates a reliable WebhookDispatcher.
func NewWebhookDispatcher(opts ...DispatcherOption) *WebhookDispatcher {
	d := &WebhookDispatcher{
		client:      &http.Client{Timeout: 10 * time.Second},
		maxAttempts: 4,
		baseBackoff: 100 * time.Millisecond,
		maxBackoff:  5 * time.Second,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(d)
		}
	}
	return d
}

// Send marshals payload to JSON, signs it with secret (if non-empty), and POSTs to targetURL,
// retrying transient network errors, 429, and 5xx responses with jittered exponential backoff.
func (d *WebhookDispatcher) Send(ctx context.Context, targetURL string, secret []byte, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("eventx: webhook marshal failed: %w", err)
	}

	var lastErr error
	for attempt := 1; attempt <= d.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
		if err != nil {
			return fmt.Errorf("eventx: invalid webhook request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		if len(secret) > 0 {
			sig, err := SignWebhook(secret, body, time.Now())
			if err != nil {
				return err
			}
			req.Header.Set(SignatureHeader, sig)
		}

		resp, err := d.client.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()

			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return nil
			}
			lastErr = fmt.Errorf("eventx: webhook %s returned status %d", targetURL, resp.StatusCode)
			// Do not retry non-429 4xx client errors.
			if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
				return lastErr
			}
		} else {
			lastErr = err
		}

		if attempt == d.maxAttempts {
			break
		}
		delay := webhookBackoff(attempt, d.baseBackoff, d.maxBackoff)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return lastErr
}

func webhookBackoff(attempt int, base, max time.Duration) time.Duration {
	shift := attempt - 1
	if shift > 30 {
		shift = 30
	}
	d := base << shift
	if d <= 0 || d > max {
		d = max
	}
	if d <= 1 {
		return d
	}
	half := d / 2
	return half + time.Duration(rand.Int64N(int64(d-half)+1))
}
