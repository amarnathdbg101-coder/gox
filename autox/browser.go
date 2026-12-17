package autox

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/chromedp/chromedp"
)

type browserConfig struct {
	maxTabs           int
	maxJobsPerBrowser int
	defaultTimeout    time.Duration
	headless          bool
	noSandbox         bool
	allowPrivateIPs   bool
	execPath          string
}

// Option Browser configuration customize karta hai.
type Option func(*browserConfig)

// WithMaxTabs ek time par max concurrent Chrome tabs ki limit set karta hai (default: 4).
func WithMaxTabs(n int) Option {
	return func(c *browserConfig) {
		if n > 0 {
			c.maxTabs = n
		}
	}
}

// WithMaxJobsPerBrowser kitne jobs ke baad Chrome process recycle hoga (RAM creep rokne ke liye, default: 100).
// 0 set karne par recycling disable hoti hai.
func WithMaxJobsPerBrowser(n int) Option {
	return func(c *browserConfig) {
		if n >= 0 {
			c.maxJobsPerBrowser = n
		}
	}
}

// WithDefaultTimeout har browser task ke liye default timeout set karta hai (default: 30s).
func WithDefaultTimeout(d time.Duration) Option {
	return func(c *browserConfig) {
		if d > 0 {
			c.defaultTimeout = d
		}
	}
}

// WithHeadless headless mode toggle karta hai (default: true).
func WithHeadless(enabled bool) Option {
	return func(c *browserConfig) {
		c.headless = enabled
	}
}

// WithNoSandbox Docker/Linux containers ke liye --no-sandbox flag enable karta hai.
func WithNoSandbox() Option {
	return func(c *browserConfig) {
		c.noSandbox = true
	}
}

// WithAllowPrivateIPs SSRF protection me localhost/private IPs ko allow karta hai (local testing ke liye).
func WithAllowPrivateIPs() Option {
	return func(c *browserConfig) {
		c.allowPrivateIPs = true
	}
}

// WithExecPath custom Chrome/Chromium binary path set karta hai.
func WithExecPath(path string) Option {
	return func(c *browserConfig) {
		c.execPath = path
	}
}

// Browser ek thread-safe, bounded-tab chromedp manager hai jo zombie processes aur RAM leaks rokta hai.
type Browser struct {
	cfg browserConfig
	sem chan struct{}

	allocMu       sync.RWMutex
	allocCancel   context.CancelFunc
	browserCtx    context.Context
	browserCancel context.CancelFunc
	jobCount      int
	closed        bool
}

// New ek configured Browser pool banata hai. Chrome lazily pehle job par start hota hai.
func New(opts ...Option) *Browser {
	cfg := browserConfig{
		maxTabs:           4,
		maxJobsPerBrowser: 100,
		defaultTimeout:    30 * time.Second,
		headless:          true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	return &Browser{
		cfg: cfg,
		sem: make(chan struct{}, cfg.maxTabs),
	}
}

// Run ek bounded tab context me typed chromedp.Action[T] execute karta hai aur tab turant close karta hai.
func Run[T any](ctx context.Context, b *Browser, action chromedp.Action[T]) (T, error) {
	var zero T
	if b == nil {
		return zero, errors.New("autox: browser cannot be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	// 1. Bounded tab slot acquire karein (OOM crash protection)
	select {
	case b.sem <- struct{}{}:
		defer func() { <-b.sem }()
	case <-ctx.Done():
		return zero, ctx.Err()
	}

	if err := b.ensureBrowser(); err != nil {
		return zero, err
	}

	// 2. RLock ke andar tab run karein taaki recycling active tab ko na maare
	b.allocMu.RLock()
	if b.closed || b.browserCtx == nil {
		b.allocMu.RUnlock()
		return zero, errors.New("autox: browser is closed")
	}

	tabCtx, cancelTab := chromedp.NewContext(b.browserCtx)
	runCtx, cancelTimeout := context.WithTimeout(tabCtx, b.cfg.defaultTimeout)
	// Caller ctx cancel hone par tab turant abort ho (shared browserCtx safe rahe)
	stopAfter := context.AfterFunc(ctx, cancelTimeout)

	res, err := chromedp.Run(runCtx, action)

	stopAfter()
	cancelTimeout()
	cancelTab()
	b.allocMu.RUnlock()

	// 3. Automatic browser recycling check (Chromium memory creep rokne ke liye)
	b.maybeRecycle()

	if err != nil {
		return zero, fmt.Errorf("autox: run action: %w", err)
	}
	return res, nil
}

// Do multiple void actions ko ek bounded tab me execute karta hai.
func (b *Browser) Do(ctx context.Context, steps ...chromedp.Action[chromedp.Void]) error {
	_, err := Run(ctx, b, chromedp.Steps(steps...))
	return err
}

// Close shared Chrome allocator aur saare child processes ko cleanly band karta hai.
func (b *Browser) Close() error {
	b.allocMu.Lock()
	defer b.allocMu.Unlock()

	b.closed = true
	b.resetLocked()
	return nil
}

func (b *Browser) ensureBrowser() error {
	b.allocMu.RLock()
	ready := b.browserCtx != nil && !b.closed
	closed := b.closed
	b.allocMu.RUnlock()

	if closed {
		return errors.New("autox: browser is closed")
	}
	if ready {
		return nil
	}

	b.allocMu.Lock()
	defer b.allocMu.Unlock()
	if b.closed {
		return errors.New("autox: browser is closed")
	}
	if b.browserCtx != nil {
		return nil
	}

	execOpts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	execOpts = append(execOpts,
		chromedp.Flag("headless", b.cfg.headless),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-extensions", true),
		chromedp.Flag("hide-scrollbars", true),
	)
	if b.cfg.noSandbox {
		execOpts = append(execOpts,
			chromedp.Flag("no-sandbox", true),
			chromedp.Flag("disable-setuid-sandbox", true),
		)
	}
	if b.cfg.execPath != "" {
		execOpts = append(execOpts, chromedp.ExecPath(b.cfg.execPath))
	}

	allocCtx, allocCancel := chromedp.NewExecAllocator(context.Background(), execOpts...)
	browserCtx, browserCancel := chromedp.NewContext(allocCtx)

	// First Run bina timeout ke karein taaki shared browser context timeout se band na ho
	if _, err := chromedp.Run(browserCtx, chromedp.Steps()); err != nil {
		browserCancel()
		allocCancel()
		return fmt.Errorf("autox: start browser: %w", err)
	}

	b.allocCancel = allocCancel
	b.browserCtx = browserCtx
	b.browserCancel = browserCancel
	b.jobCount = 0
	return nil
}

func (b *Browser) maybeRecycle() {
	b.allocMu.Lock()
	defer b.allocMu.Unlock()

	b.jobCount++
	if b.cfg.maxJobsPerBrowser > 0 && b.jobCount >= b.cfg.maxJobsPerBrowser && !b.closed {
		b.resetLocked()
	}
}

func (b *Browser) resetLocked() {
	if b.browserCancel != nil {
		b.browserCancel()
		b.browserCancel = nil
		b.browserCtx = nil
	}
	if b.allocCancel != nil {
		b.allocCancel()
		b.allocCancel = nil
	}
	b.jobCount = 0
}
