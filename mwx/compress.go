package mwx

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
)

type compressConfig struct {
	level int
}

// CompressOption Compress middleware ko customize karta hai.
type CompressOption func(*compressConfig)

// WithCompressionLevel gzip level set karta hai (default: gzip.DefaultCompression).
func WithCompressionLevel(level int) CompressOption {
	return func(c *compressConfig) {
		if level >= gzip.HuffmanOnly && level <= gzip.BestCompression {
			c.level = level
		}
	}
}

// Compress sync.Pool-backed gzip compression lagata hai (near-zero GC overhead).
// Yeh 204/304 responses, images/videos/zips, aur WebSocket upgrades ko safely skip karta hai.
func Compress(opts ...CompressOption) Middleware {
	cfg := compressConfig{level: gzip.DefaultCompression}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	pool := &sync.Pool{
		New: func() any {
			w, _ := gzip.NewWriterLevel(io.Discard, cfg.level)
			return w
		},
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead ||
				!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") ||
				strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Add("Vary", "Accept-Encoding")
			gw := &gzipResponseWriter{
				ResponseWriter: w,
				pool:           pool,
			}
			defer gw.close()

			next.ServeHTTP(gw, r)
		})
	}
}

type gzipResponseWriter struct {
	http.ResponseWriter
	pool        *sync.Pool
	gz          *gzip.Writer
	wroteHeader bool
	skipGzip    bool
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true

	if code == http.StatusNoContent || code == http.StatusNotModified ||
		g.Header().Get("Content-Encoding") != "" ||
		isAlreadyCompressed(g.Header().Get("Content-Type")) {
		g.skipGzip = true
		g.ResponseWriter.WriteHeader(code)
		return
	}

	g.Header().Del("Content-Length")
	g.Header().Set("Content-Encoding", "gzip")
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if !g.wroteHeader {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(b))
		}
		g.WriteHeader(http.StatusOK)
	}
	if g.skipGzip {
		return g.ResponseWriter.Write(b)
	}
	if g.gz == nil {
		g.gz = g.pool.Get().(*gzip.Writer)
		g.gz.Reset(g.ResponseWriter)
	}
	return g.gz.Write(b)
}

func (g *gzipResponseWriter) Flush() {
	if g.gz != nil {
		_ = g.gz.Flush()
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

func (g *gzipResponseWriter) close() {
	if g.gz != nil {
		_ = g.gz.Close()
		g.gz.Reset(io.Discard) // Underlying ResponseWriter reference release karein
		g.pool.Put(g.gz)
		g.gz = nil
	}
}

func isAlreadyCompressed(contentType string) bool {
	ct := strings.ToLower(contentType)
	return strings.HasPrefix(ct, "image/") ||
		strings.HasPrefix(ct, "video/") ||
		strings.HasPrefix(ct, "audio/") ||
		strings.Contains(ct, "application/zip") ||
		strings.Contains(ct, "application/gzip")
}
