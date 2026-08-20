package httpapi

import "net/http"

const (
	defaultPage = 1
	defaultSize = 20
	maxSize     = 200
)

// pagination holds parsed page/size query values with clamping applied.
type pagination struct {
	page int
	size int
}

// paginationFromQuery parses page and size query parameters, applying defaults
// and an upper bound so callers never see unbounded or invalid pagination.
func paginationFromQuery(r *http.Request) pagination {
	page := parsePositiveInt(r.URL.Query().Get("page"), defaultPage)
	size := parsePositiveInt(r.URL.Query().Get("size"), defaultSize)
	if size > maxSize {
		size = maxSize
	}
	return pagination{page: page, size: size}
}

// parsePositiveInt parses a decimal integer, returning def for empty, invalid
// or out-of-range input.
func parsePositiveInt(s string, def int) int {
	if s == "" {
		return def
	}
	var n int
	for _, c := range s {
		if c < '0' || c > '9' {
			return def
		}
		n = n*10 + int(c-'0')
		if n > 1_000_000 {
			return def
		}
	}
	if n == 0 {
		return def
	}
	return n
}
