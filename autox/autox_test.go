package autox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestValidateURLSSRFProtection(t *testing.T) {
	blocked := []string{
		"",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"http://localhost:8080/admin",
		"http://127.0.0.1:5432",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.5/internal",
		"http://192.168.1.1",
		"http://[::1]:8080",
		"http://[::ffff:127.0.0.1]:8080",
	}

	for _, u := range blocked {
		if err := ValidateURL(u, false); err == nil {
			t.Errorf("expected SSRF block for %q, got nil", u)
		}
	}

	// Localhost allowed only when explicitly enabled
	if err := ValidateURL("http://127.0.0.1:8080/health", true); err != nil {
		t.Errorf("expected allowPrivate=true to allow 127.0.0.1, got %v", err)
	}
	// Unsafe scheme still blocked even when allowPrivate=true
	if err := ValidateURL("file:///etc/passwd", true); err == nil {
		t.Errorf("expected file:// to remain blocked even with allowPrivate=true")
	}
}

func TestPDFConfigOptions(t *testing.T) {
	cfg := buildPDFConfig(
		WithLetter(),
		WithLandscape(),
		WithPrintBackground(false),
		WithScale(1.25),
		WithMargins(0.5, 0.6, 0.7, 0.8),
		WithWaitSelector("#invoice-ready"),
	)

	if cfg.paperSize != chromedp.PaperLetter || !cfg.landscape {
		t.Fatalf("unexpected paper/orientation: %+v", cfg)
	}
	if cfg.printBackground || cfg.scale != 1.25 || cfg.marginLeft != 0.8 || cfg.waitSelector != "#invoice-ready" {
		t.Fatalf("unexpected pdf options: %+v", cfg)
	}
}

func TestBrowserLifecycleRecyclingAndSemaphore(t *testing.T) {
	b := New(WithMaxTabs(1), WithMaxJobsPerBrowser(2), WithDefaultTimeout(5*time.Second))

	// Simulate semaphore saturation + context timeout
	b.sem <- struct{}{}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := b.Do(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded when tab pool is full, got %v", err)
	}
	<-b.sem

	// Simulate recycling counter
	b.maybeRecycle()
	if b.jobCount != 1 {
		t.Fatalf("expected jobCount=1, got %d", b.jobCount)
	}
	b.maybeRecycle()
	if b.jobCount != 0 {
		t.Fatalf("expected jobCount reset to 0 after recycling, got %d", b.jobCount)
	}

	// Close guard
	if err := b.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if err := b.Do(context.Background()); err == nil {
		t.Fatal("expected error when calling Do on closed Browser")
	}
}
