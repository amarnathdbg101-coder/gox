package validx

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestFluentValidatorAndJSONFormat(t *testing.T) {
	v := New()
	v.Check("email", Required("bad-email"), Email("bad-email"))
	v.Check("age", Range(15, 18, 120))
	v.Check("role", OneOf("guest", "user", "admin"))
	v.Check("id", UUID("550e8400-e29b-41d4-a716-446655440000"))
	v.Check("website", URL("https://example.com"))

	err := v.Err()
	if err == nil {
		t.Fatal("expected validation errors")
	}

	var ve *ValidationErrors
	if !errors.As(err, &ve) {
		t.Fatalf("expected *ValidationErrors, got %T", err)
	}
	if len(ve.Fields) != 3 {
		t.Fatalf("expected 3 failed fields (email, age, role), got %+v", ve.Fields)
	}

	b, jsonErr := json.Marshal(ve)
	if jsonErr != nil {
		t.Fatalf("json.Marshal failed: %v", jsonErr)
	}
	if !strings.Contains(string(b), `"errors":{`) || !strings.Contains(string(b), `"email":`) {
		t.Fatalf("unexpected JSON output: %s", string(b))
	}
}

func TestBooleanHelpersAndNewRules(t *testing.T) {
	if !IsEmail("test@example.com") || IsEmail("invalid-email") {
		t.Error("IsEmail failed")
	}
	if !IsURL("https://example.com") || IsURL("ftp://bad") {
		t.Error("IsURL failed")
	}
	if !IsUUID("550e8400-e29b-41d4-a716-446655440000") || IsUUID("123") {
		t.Error("IsUUID failed")
	}
	if !IsIP("192.168.1.1") || !IsIP("2001:db8::1") || IsIP("999.999.999.999") {
		t.Error("IsIP failed")
	}
	if !IsJSON(`{"a":1}`) || IsJSON(`{bad}`) {
		t.Error("IsJSON failed")
	}
	if !IsAlpha("Aman") || IsAlpha("Aman123") {
		t.Error("IsAlpha failed")
	}
	if !IsAlphanumeric("Aman123") || IsAlphanumeric("Aman@123") {
		t.Error("IsAlphanumeric failed")
	}

	v := New()
	v.Check("ip", IP("invalid-ip"))
	v.Check("json", JSON("invalid-json"))
	v.Check("name", Alpha("Aman123"))

	var ve *ValidationErrors
	if !errors.As(v.Err(), &ve) || len(ve.Fields) != 3 {
		t.Fatalf("expected 3 validation errors, got %+v", ve.Fields)
	}
}

func TestStructSliceValidation(t *testing.T) {
	type OrderItem struct {
		Name  string `json:"name" validate:"required,min=2"`
		Count int    `json:"count" validate:"min=1"`
	}
	type Order struct {
		Items []OrderItem `json:"items"`
	}

	order := Order{
		Items: []OrderItem{
			{Name: "Book", Count: 2},
			{Name: "", Count: 0},
		},
	}

	err := Struct(&order)
	if err == nil {
		t.Fatal("expected validation errors in slice items")
	}

	var ve *ValidationErrors
	if !errors.As(err, &ve) {
		t.Fatalf("expected *ValidationErrors")
	}

	if ve.Fields["items[1].name"] == "" || ve.Fields["items[1].count"] == "" {
		t.Fatalf("expected errors for items[1].name and items[1].count, got %+v", ve.Fields)
	}
}

func TestStructTagValidatorAndCache(t *testing.T) {
	type Address struct {
		City string `json:"city" validate:"required,min=2"`
	}
	type UserReq struct {
		Email   string   `json:"email" validate:"required,email"`
		Age     int      `json:"age" validate:"min=18,max=100"`
		Role    string   `json:"role" validate:"oneof=user admin"`
		Tags    []string `json:"tags" validate:"min=1"`
		Address Address  `json:"address"`
	}

	bad := UserReq{
		Email:   "not-an-email",
		Age:     12,
		Role:    "superadmin",
		Tags:    nil,
		Address: Address{City: ""},
	}

	err := Struct(&bad)
	if err == nil {
		t.Fatal("expected validation errors")
	}
	var ve *ValidationErrors
	if !errors.As(err, &ve) {
		t.Fatalf("expected *ValidationErrors")
	}

	for _, key := range []string{"email", "age", "role", "tags", "address.city"} {
		if ve.Fields[key] == "" {
			t.Errorf("expected error for JSON key %q, got map: %+v", key, ve.Fields)
		}
	}

	good := UserReq{
		Email:   "aman@example.com",
		Age:     25,
		Role:    "admin",
		Tags:    []string{"go"},
		Address: Address{City: "Delhi"},
	}
	if err := Struct(&good); err != nil {
		t.Fatalf("expected valid struct, got %v", err)
	}
}

func BenchmarkFluentValidator(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		v := New()
		v.Check("email", Required("aman@example.com"), Email("aman@example.com"))
		v.Check("age", Range(25, 18, 120))
		v.Check("role", OneOf("admin", "user", "admin"))
		if v.Err() != nil {
			b.Fatal("unexpected error")
		}
	}
}

func BenchmarkStructValidatorCached(b *testing.B) {
	type Req struct {
		Email string `json:"email" validate:"required,email"`
		Age   int    `json:"age" validate:"min=18,max=120"`
	}
	req := Req{Email: "aman@example.com", Age: 25}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := Struct(&req); err != nil {
			b.Fatal(err)
		}
	}
}

func TestAuditValidxEdgeCases(t *testing.T) {
	// 1. Email with double dots or control char must fail
	if Email("a@b..com")() == "" {
		t.Error("expected a@b..com to fail")
	}
	if Email("a@b.com\x00")() == "" {
		t.Error("expected control char in email to fail")
	}

	// 2. uint16, float64, and *Struct pointer nested validation
	type Meta struct {
		Code string `json:"code" validate:"required,min=3"`
	}
	type Req struct {
		Port  uint16  `json:"port" validate:"min=1,max=65535"`
		Price float64 `json:"price" validate:"min=1"`
		Meta  *Meta   `json:"meta"`
	}
	err := Struct(&Req{Port: 0, Price: 0.5, Meta: &Meta{Code: "x"}})
	if err == nil {
		t.Fatal("expected errors for uint16, float64, and *Meta")
	}
	var ve *ValidationErrors
	if !errors.As(err, &ve) || ve.Fields["port"] == "" || ve.Fields["price"] == "" || ve.Fields["meta.code"] == "" {
		t.Fatalf("unexpected validation fields: %+v", ve.Fields)
	}
}
