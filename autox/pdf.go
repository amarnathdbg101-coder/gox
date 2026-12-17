package autox

import (
	"context"
	"fmt"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

type pdfConfig struct {
	paperSize       chromedp.PaperSize
	landscape       bool
	printBackground bool
	scale           float64
	marginTop       float64
	marginRight     float64
	marginBottom    float64
	marginLeft      float64
	waitSelector    string
}

// PDFOption PDF generation settings ko customize karta hai.
type PDFOption func(*pdfConfig)

// WithA4 A4 page size set karta hai (default).
func WithA4() PDFOption {
	return func(c *pdfConfig) { c.paperSize = chromedp.PaperA4 }
}

// WithLetter US Letter page size set karta hai.
func WithLetter() PDFOption {
	return func(c *pdfConfig) { c.paperSize = chromedp.PaperLetter }
}

// WithLandscape landscape orientation enable karta hai.
func WithLandscape() PDFOption {
	return func(c *pdfConfig) { c.landscape = true }
}

// WithPrintBackground CSS background colors/images ko PDF me include karta hai (default: true).
func WithPrintBackground(enabled bool) PDFOption {
	return func(c *pdfConfig) { c.printBackground = enabled }
}

// WithScale PDF zoom scale set karta hai (0.1 to 2.0, default: 1.0).
func WithScale(scale float64) PDFOption {
	return func(c *pdfConfig) {
		if scale >= 0.1 && scale <= 2.0 {
			c.scale = scale
		}
	}
}

// WithMargins page margins inches me set karta hai (default: 0.4 inch each).
func WithMargins(top, right, bottom, left float64) PDFOption {
	return func(c *pdfConfig) {
		c.marginTop = top
		c.marginRight = right
		c.marginBottom = bottom
		c.marginLeft = left
	}
}

// WithWaitSelector PDF print karne se pehle kisi CSS selector ke visible hone ka wait karta hai.
func WithWaitSelector(selector string) PDFOption {
	return func(c *pdfConfig) { c.waitSelector = selector }
}

func buildPDFConfig(opts ...PDFOption) pdfConfig {
	cfg := pdfConfig{
		paperSize:       chromedp.PaperA4,
		printBackground: true,
		scale:           1.0,
		marginTop:       0.4,
		marginRight:     0.4,
		marginBottom:    0.4,
		marginLeft:      0.4,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

func (c pdfConfig) toChromedpOpts() []chromedp.PDFOption {
	opts := []chromedp.PDFOption{
		chromedp.PDFPaper(c.paperSize),
		chromedp.PDFMargins(c.marginTop, c.marginRight, c.marginBottom, c.marginLeft),
		chromedp.PDFScale(c.scale),
	}
	if c.landscape {
		opts = append(opts, chromedp.PDFLandscape())
	}
	if c.printBackground {
		opts = append(opts, chromedp.PDFPrintBackground())
	}
	return opts
}

// HTMLToPDF raw HTML string ko bina temp file banaye directly fast PDF []byte me convert karta hai.
func (b *Browser) HTMLToPDF(ctx context.Context, html string, opts ...PDFOption) ([]byte, error) {
	if html == "" {
		return nil, fmt.Errorf("autox: html cannot be empty")
	}
	cfg := buildPDFConfig(opts...)

	pdfBytes, err := Run(ctx, b, func(c context.Context, t *chromedp.Target) ([]byte, error) {
		if _, err := chromedp.Navigate("about:blank")(c, t); err != nil {
			return nil, err
		}
		ft, err := cdp.Call(c, t, page.GetFrameTree, cdp.Empty{})
		if err != nil {
			return nil, err
		}
		if _, err := cdp.Call(c, t, page.SetDocumentContent, page.SetDocumentContentParams{
			FrameID: ft.FrameTree.Frame.ID,
			HTML:    html,
		}); err != nil {
			return nil, err
		}
		if cfg.waitSelector != "" {
			if _, err := chromedp.WaitVisible(cfg.waitSelector)(c, t); err != nil {
				return nil, err
			}
		}
		return chromedp.PrintToPDF(cfg.toChromedpOpts()...)(c, t)
	})
	if err != nil {
		return nil, fmt.Errorf("autox: html to pdf: %w", err)
	}
	return pdfBytes, nil
}

// URLToPDF kisi public URL ko SSRF check ke baad PDF []byte me convert karta hai.
func (b *Browser) URLToPDF(ctx context.Context, rawURL string, opts ...PDFOption) ([]byte, error) {
	if err := ValidateURL(rawURL, b.cfg.allowPrivateIPs); err != nil {
		return nil, err
	}
	cfg := buildPDFConfig(opts...)

	pdfBytes, err := Run(ctx, b, func(c context.Context, t *chromedp.Target) ([]byte, error) {
		if _, err := chromedp.Navigate(rawURL)(c, t); err != nil {
			return nil, err
		}
		if _, err := chromedp.WaitReady("body")(c, t); err != nil {
			return nil, err
		}
		if cfg.waitSelector != "" {
			if _, err := chromedp.WaitVisible(cfg.waitSelector)(c, t); err != nil {
				return nil, err
			}
		} else {
			if _, err := chromedp.Sleep(250 * time.Millisecond)(c, t); err != nil {
				return nil, err
			}
		}
		return chromedp.PrintToPDF(cfg.toChromedpOpts()...)(c, t)
	})
	if err != nil {
		return nil, fmt.Errorf("autox: url to pdf %q: %w", rawURL, err)
	}
	return pdfBytes, nil
}

// Screenshot kisi URL ka PNG screenshot capture karta hai (SSRF-safe).
func (b *Browser) Screenshot(ctx context.Context, rawURL string, fullPage bool) ([]byte, error) {
	if err := ValidateURL(rawURL, b.cfg.allowPrivateIPs); err != nil {
		return nil, err
	}

	img, err := Run(ctx, b, func(c context.Context, t *chromedp.Target) ([]byte, error) {
		if _, err := chromedp.Navigate(rawURL)(c, t); err != nil {
			return nil, err
		}
		if _, err := chromedp.WaitReady("body")(c, t); err != nil {
			return nil, err
		}
		if fullPage {
			return chromedp.FullScreenshot(100)(c, t)
		}
		return chromedp.CaptureScreenshot()(c, t)
	})
	if err != nil {
		return nil, fmt.Errorf("autox: screenshot %q: %w", rawURL, err)
	}
	return img, nil
}

// ScrapeText JS-rendered page se CSS selector ka visible text extract karta hai (SSRF-safe).
func (b *Browser) ScrapeText(ctx context.Context, rawURL, selector string) (string, error) {
	if err := ValidateURL(rawURL, b.cfg.allowPrivateIPs); err != nil {
		return "", err
	}
	if selector == "" {
		return "", fmt.Errorf("autox: css selector cannot be empty")
	}

	text, err := Run(ctx, b, func(c context.Context, t *chromedp.Target) (string, error) {
		if _, err := chromedp.Navigate(rawURL)(c, t); err != nil {
			return "", err
		}
		if _, err := chromedp.WaitVisible(selector)(c, t); err != nil {
			return "", err
		}
		return chromedp.Text(selector)(c, t)
	})
	if err != nil {
		return "", fmt.Errorf("autox: scrape text %q (%s): %w", rawURL, selector, err)
	}
	return text, nil
}
