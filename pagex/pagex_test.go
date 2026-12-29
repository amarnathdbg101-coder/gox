package pagex

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParse_Defaults(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/products", nil)
	p := Parse(req, 20, 100)

	if p.Page != 1 || p.Limit != 20 || p.Offset != 0 {
		t.Errorf("unexpected defaults: %+v", p)
	}
}

func TestParse_CustomParams(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/products?page=3&limit=50", nil)
	p := Parse(req, 20, 100)

	if p.Page != 3 || p.Limit != 50 || p.Offset != 100 {
		t.Errorf("unexpected parsed params: %+v", p)
	}
}

func TestParse_MaxLimitCap(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/products?page=1&limit=5000", nil)
	p := Parse(req, 20, 100)

	if p.Limit != 100 {
		t.Errorf("expected limit capped at 100, got %d", p.Limit)
	}
}

func TestNewResponse(t *testing.T) {
	items := []string{"item1", "item2"}
	p := Params{Page: 1, Limit: 10, Offset: 0}

	res := NewResponse(items, 25, p)

	if res.TotalCount != 25 || res.TotalPages != 3 || !res.HasNext || res.HasPrev {
		t.Errorf("unexpected response structure: %+v", res)
	}
}
