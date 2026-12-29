package httpx

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

type TestUserReq struct {
	Name  string `json:"name" validate:"required,min=2"`
	Email string `json:"email" validate:"required,email"`
}

func TestBindAndValidateJSON_Success(t *testing.T) {
	body := `{"name":"Aman","email":"aman@example.com"}`
	req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewBufferString(body))

	dst, err := BindAndValidateJSON[TestUserReq](req, 1024)
	if err != nil {
		t.Fatalf("expected valid bind, got: %v", err)
	}
	if dst.Name != "Aman" || dst.Email != "aman@example.com" {
		t.Errorf("unexpected decoded values: %+v", dst)
	}
}

func TestBindAndValidateJSON_ValidationError(t *testing.T) {
	body := `{"name":"A","email":"invalid-email"}`
	req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewBufferString(body))

	_, err := BindAndValidateJSON[TestUserReq](req, 1024)
	if err == nil {
		t.Fatalf("expected validation error, got nil")
	}
}

func TestQueryHelpers(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/products?page=2&limit=50&active=true&search=milk", nil)

	if page := QueryInt(req, "page", 1); page != 2 {
		t.Errorf("expected page 2, got %d", page)
	}

	if limit := QueryInt(req, "limit", 10); limit != 50 {
		t.Errorf("expected limit 50, got %d", limit)
	}

	if missing := QueryInt(req, "offset", 100); missing != 100 {
		t.Errorf("expected default 100, got %d", missing)
	}

	if active := QueryBool(req, "active", false); !active {
		t.Errorf("expected active true, got %v", active)
	}

	if search := QueryString(req, "search", ""); search != "milk" {
		t.Errorf("expected search 'milk', got %s", search)
	}
}
