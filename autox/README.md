# `autox` — Safe, Pooled `chromedp` Browser Automation & PDF Engine

A standalone submodule (`github.com/amarnathdbg101-coder/gox/autox`) that wraps `chromedp` into a **1-line, leak-free, SSRF-safe** API for PDF generation, screenshots, and web scraping.

> Keeping `autox` as its own Go submodule keeps the root `gox` packages (`envx`, `dbx`, `httpx`, `mwx`, `concx`) **100% zero-dependency**.

---

## The Problem

1. **Zombie Chrome & RAM Crashes:** Forgetting to cancel `chromedp` allocator/tab contexts leaves orphan Chrome processes eating gigabytes of RAM.
2. **Chromium Memory Creep:** Even when tabs close, Chromium's internal allocator holds onto RAM over time.
3. **Slow Cold Starts:** Launching a new Chrome process for every PDF takes 1.5–3 seconds.
4. **SSRF Security Risks:** Passing unvalidated user URLs to Chrome lets attackers read `file:///etc/passwd` or `http://169.254.169.254` (cloud metadata).
5. **Docker Crashes:** Missing `--disable-dev-shm-usage` or `--no-sandbox` causes instant crashes inside Linux containers.

## The Solution

- **Bounded Tab Pool (`WithMaxTabs`):** Limits concurrent Chrome tabs with a context-aware semaphore (`O(1)` acquire/release).
- **Automatic Browser Recycling (`WithMaxJobsPerBrowser`):** Gracefully recycles the Chrome process every `N` jobs (default `100`) using an `RWMutex` so active tabs never break and RAM stays flat.
- **Built-in SSRF Protection (`ValidateURL`):** Blocks `file://`, `localhost`, loopback, private CIDRs, and `169.254.169.254` by default.
- **1-Line PDF & Scraping API:** `HTMLToPDF`, `URLToPDF`, `Screenshot`, and `ScrapeText` with strict per-task timeouts.

---

## Installation

```bash
go get github.com/amarnathdbg101-coder/gox/autox
```

---

## Quick Start

```go
package main

import (
	"context"
	"os"
	"time"

	"github.com/amarnathdbg101-coder/gox/autox"
)

func main() {
	browser := autox.New(
		autox.WithMaxTabs(4),
		autox.WithMaxJobsPerBrowser(100),
		autox.WithDefaultTimeout(20*time.Second),
		// autox.WithNoSandbox(), // Enable inside Docker/Linux containers
	)
	defer browser.Close()

	ctx := context.Background()

	// 1. HTML string -> PDF (no temp files!)
	pdfBytes, err := browser.HTMLToPDF(ctx, "<h1>Invoice #101</h1><p>Paid</p>",
		autox.WithA4(),
		autox.WithPrintBackground(true),
	)
	if err != nil {
		panic(err)
	}
	_ = os.WriteFile("invoice.pdf", pdfBytes, 0o644)

	// 2. Public URL -> Screenshot (SSRF-protected)
	pngBytes, err := browser.Screenshot(ctx, "https://example.com", true)
	if err == nil {
		_ = os.WriteFile("page.png", pngBytes, 0o644)
	}

	// 3. JS-rendered scraping
	title, err := browser.ScrapeText(ctx, "https://example.com", "h1")
	_, _ = title, err
}
```

---

## Options & Reference

| Function / Option | Purpose |
| :--- | :--- |
| `autox.New(opts...)` | Create browser pool (`WithMaxTabs`, `WithMaxJobsPerBrowser`, `WithDefaultTimeout`, `WithNoSandbox`, `WithAllowPrivateIPs`, `WithExecPath`) |
| `browser.HTMLToPDF(ctx, html, opts...)` | Render HTML string directly to PDF bytes (no temp files) |
| `browser.URLToPDF(ctx, url, opts...)` | Navigate to public URL (SSRF-checked) and print PDF bytes |
| `browser.Screenshot(ctx, url, fullPage)` | Capture viewport or full-page PNG screenshot |
| `browser.ScrapeText(ctx, url, selector)` | Wait for CSS selector and extract visible text |
| `autox.Run[T](ctx, browser, action)` | Run any custom `chromedp.Action[T]` in a bounded, timeout-safe tab |
| PDF Options | `WithA4()`, `WithLetter()`, `WithLandscape()`, `WithMargins(t, r, b, l)`, `WithScale(s)`, `WithPrintBackground(bool)`, `WithWaitSelector(css)` |
