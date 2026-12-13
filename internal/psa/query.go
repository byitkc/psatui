package psa

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// MaxPageSize is the largest pageSize PSA accepts.
const MaxPageSize = 1000

// Query holds the list parameters shared by PSA collection endpoints.
type Query struct {
	Conditions            Condition
	ChildConditions       Condition
	CustomFieldConditions Condition
	// OrderBy is e.g. "dateEntered desc".
	OrderBy string
	// Fields limits the response to these fields. Always set it: PSA records
	// are large (a ticket has 124 fields).
	Fields []string
	// PageSize defaults to MaxPageSize.
	PageSize int
	// Limit caps the total number of records List returns; 0 means no cap.
	Limit int
}

func (q Query) values() url.Values {
	v := url.Values{}
	if !q.Conditions.IsZero() {
		v.Set("conditions", q.Conditions.String())
	}
	if !q.ChildConditions.IsZero() {
		v.Set("childConditions", q.ChildConditions.String())
	}
	if !q.CustomFieldConditions.IsZero() {
		v.Set("customFieldConditions", q.CustomFieldConditions.String())
	}
	if q.OrderBy != "" {
		v.Set("orderBy", q.OrderBy)
	}
	if len(q.Fields) > 0 {
		v.Set("fields", strings.Join(q.Fields, ","))
	}
	return v
}

func (q Query) pageSize() int {
	size := q.PageSize
	if size <= 0 || size > MaxPageSize {
		size = MaxPageSize
	}
	if q.Limit > 0 && q.Limit < size {
		size = q.Limit
	}
	return size
}

// List fetches every page of a collection endpoint (up to q.Limit records).
// It stops at the first page shorter than the page size.
func List[T any](ctx context.Context, c *Client, path string, q Query) ([]T, error) {
	size := q.pageSize()
	values := q.values()
	values.Set("pageSize", strconv.Itoa(size))

	var all []T
	for page := 1; ; page++ {
		values.Set("page", strconv.Itoa(page))
		var items []T
		if err := c.do(ctx, http.MethodGet, path, values, nil, &items); err != nil {
			return nil, err
		}
		all = append(all, items...)
		if q.Limit > 0 && len(all) >= q.Limit {
			return all[:q.Limit], nil
		}
		if len(items) < size {
			return all, nil
		}
	}
}

// Get fetches a single record, limited to fields.
func Get[T any](ctx context.Context, c *Client, path string, fields ...string) (T, error) {
	var out T
	err := c.do(ctx, http.MethodGet, path, Query{Fields: fields}.values(), nil, &out)
	return out, err
}
