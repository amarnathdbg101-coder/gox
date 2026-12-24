package mwx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompressNegotiatesGzipQuality(t *testing.T) {
	tests := []struct {
		name     string
		accept   string
		wantGzip bool
	}{
		{name: "gzip accepted", accept: "br, gzip", wantGzip: true},
		{name: "gzip quality accepted", accept: "gzip;q=0.5", wantGzip: true},
		{name: "wildcard accepted", accept: "*;q=1", wantGzip: true},
		{name: "gzip explicitly disabled", accept: "gzip;q=0, *;q=1"},
		{name: "wildcard disabled", accept: "*;q=0"},
		{name: "invalid quality rejected", accept: "gzip;q=2"},
		{name: "gzip not listed", accept: "br"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := Compress()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte("response"))
			}))
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.Header.Set("Accept-Encoding", tt.accept)
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			gotGzip := response.Header().Get("Content-Encoding") == "gzip"
			if gotGzip != tt.wantGzip {
				t.Fatalf("gzip = %v, want %v", gotGzip, tt.wantGzip)
			}
			if got := response.Header().Get("Vary"); got != "Accept-Encoding" {
				t.Fatalf("Vary = %q, want Accept-Encoding", got)
			}
		})
	}
}

func TestCompressFilterCanExcludeStreamingResponses(t *testing.T) {
	handler := Compress(WithCompressionFilter(func(_ *http.Request, contentType string) bool {
		return contentType != "text/event-stream"
	}))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: event\n\n"))
	}))
	request := httptest.NewRequest(http.MethodGet, "/events", nil)
	request.Header.Set("Accept-Encoding", "gzip")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if got := response.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("stream response unexpectedly compressed with %q", got)
	}
	if got := response.Body.String(); got != "data: event\n\n" {
		t.Fatalf("stream body = %q, want uncompressed event", got)
	}
}
