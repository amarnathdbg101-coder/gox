# `pagex` — Unified Pagination & API Response Builder

Lightweight, zero-dependency pagination parameter parser and standardized API response builder for Go web services.

---

## Features

- **Safe Defaults & Caps**: Parses `page`, `limit`, and `size` query params with configurable fallback defaults and maximum caps to prevent DB memory exhaustion.
- **Automatic Offset Calculation**: Computes SQL `LIMIT` and `OFFSET` values (`offset = (page - 1) * limit`).
- **Generic Response Struct**: Generates typed JSON response wrappers with `total_count`, `total_pages`, `has_next`, and `has_prev` boolean flags.

---

## Example Usage

```go
package main

import (
	"net/http"

	"github.com/amarnathdbg101-coder/gox/httpx"
	"github.com/amarnathdbg101-coder/gox/pagex"
)

type Product struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func ListProductsHandler(w http.ResponseWriter, r *http.Request) {
	// Parse page, limit & calculate offset (default 20, max 100)
	p := pagex.Parse(r, 20, 100)

	// Fetch items & total count from DB using p.Limit and p.Offset
	products, totalCount := getProductsFromDB(p.Limit, p.Offset)

	// Build paginated JSON response
	response := pagex.NewResponse(products, totalCount, p)

	httpx.WriteJSON(w, http.StatusOK, response)
}
```
