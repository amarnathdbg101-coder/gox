package pagex

import (
	"net/http"
	"strconv"
	"strings"
)

// Params represents standard pagination request parameters.
type Params struct {
	Page   int `json:"page"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// Response represents a standardized JSON pagination wrapper for API responses.
type Response[T any] struct {
	Data       []T  `json:"data"`
	Page       int  `json:"page"`
	Limit      int  `json:"limit"`
	TotalCount int  `json:"total_count"`
	TotalPages int  `json:"total_pages"`
	HasNext    bool `json:"has_next"`
	HasPrev    bool `json:"has_prev"`
}

// Parse extracts 'page' and 'limit' query parameters from http.Request with safe defaults and max limits.
func Parse(r *http.Request, defaultLimit, maxLimit int) Params {
	if defaultLimit <= 0 {
		defaultLimit = 20
	}
	if maxLimit <= 0 {
		maxLimit = 100
	}

	page := 1
	limit := defaultLimit

	if r != nil && r.URL != nil {
		q := r.URL.Query()
		if pStr := strings.TrimSpace(q.Get("page")); pStr != "" {
			if p, err := strconv.Atoi(pStr); err == nil && p > 0 {
				page = p
			}
		}

		if lStr := strings.TrimSpace(q.Get("limit")); lStr != "" {
			if l, err := strconv.Atoi(lStr); err == nil && l > 0 {
				limit = l
			}
		} else if sizeStr := strings.TrimSpace(q.Get("size")); sizeStr != "" {
			if l, err := strconv.Atoi(sizeStr); err == nil && l > 0 {
				limit = l
			}
		}
	}

	if limit > maxLimit {
		limit = maxLimit
	}

	offset := (page - 1) * limit

	return Params{
		Page:   page,
		Limit:  limit,
		Offset: offset,
	}
}

// NewResponse creates a standardized paginated response struct.
func NewResponse[T any](items []T, totalCount int, params Params) Response[T] {
	if items == nil {
		items = []T{}
	}
	if totalCount < 0 {
		totalCount = 0
	}

	limit := params.Limit
	if limit <= 0 {
		limit = 20
	}
	page := params.Page
	if page <= 0 {
		page = 1
	}

	totalPages := 0
	if totalCount > 0 {
		totalPages = (totalCount + limit - 1) / limit
	}

	hasNext := page < totalPages
	hasPrev := page > 1

	return Response[T]{
		Data:       items,
		Page:       page,
		Limit:      limit,
		TotalCount: totalCount,
		TotalPages: totalPages,
		HasNext:    hasNext,
		HasPrev:    hasPrev,
	}
}
