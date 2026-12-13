package psa

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

type item struct {
	ID int `json:"id"`
}

// pagedServer serves total items, honoring page and pageSize, and records each
// request's query.
func pagedServer(t *testing.T, total int) (*httptest.Server, *[]url.Values) {
	t.Helper()
	var queries []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		queries = append(queries, q)
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("pageSize"))
		items := []item{}
		for i := (page-1)*size + 1; i <= min(page*size, total); i++ {
			items = append(items, item{ID: i})
		}
		_ = json.NewEncoder(w).Encode(items)
	}))
	t.Cleanup(srv.Close)
	return srv, &queries
}

func TestListPagination(t *testing.T) {
	tests := []struct {
		name      string
		total     int
		q         Query
		wantItems int
		wantPages int
	}{
		{"partial last page", 5, Query{PageSize: 2}, 5, 3},
		{"exact multiple needs empty page", 4, Query{PageSize: 2}, 4, 3},
		{"empty", 0, Query{PageSize: 2}, 0, 1},
		{"limit stops early", 10, Query{PageSize: 2, Limit: 3}, 3, 2},
		{"limit smaller than page size", 10, Query{Limit: 3}, 3, 1},
		{"default page size", 3, Query{}, 3, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, queries := pagedServer(t, tt.total)
			c, _ := testClient(t, srv, nil)

			got, err := List[item](context.Background(), c, "/service/tickets", tt.q)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != tt.wantItems {
				t.Errorf("items = %d, want %d", len(got), tt.wantItems)
			}
			for i, it := range got {
				if it.ID != i+1 {
					t.Fatalf("item %d has id %d: pages out of order or duplicated", i, it.ID)
				}
			}
			if len(*queries) != tt.wantPages {
				t.Errorf("requests = %d, want %d", len(*queries), tt.wantPages)
			}
			for i, q := range *queries {
				if q.Get("page") != strconv.Itoa(i+1) {
					t.Errorf("request %d page = %q", i+1, q.Get("page"))
				}
			}
		})
	}
}

func TestListClampsPageSize(t *testing.T) {
	srv, queries := pagedServer(t, 0)
	c, _ := testClient(t, srv, nil)
	if _, err := List[item](context.Background(), c, "/x", Query{PageSize: 5000}); err != nil {
		t.Fatal(err)
	}
	if got := (*queries)[0].Get("pageSize"); got != "1000" {
		t.Errorf("pageSize = %q, want 1000", got)
	}
}

func TestBoardsQuery(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		_, _ = w.Write([]byte(`[{"id":1,"name":"Help Desk"}]`))
	}))
	defer srv.Close()
	c, _ := testClient(t, srv, nil)

	boards, err := c.Boards(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(boards) != 1 || boards[0].Name != "Help Desk" {
		t.Errorf("boards = %+v", boards)
	}
	q := got.URL.Query()
	if got.URL.Path != "/v4_6_release/apis/3.0/service/boards" {
		t.Errorf("path = %q", got.URL.Path)
	}
	if v := q.Get("conditions"); v != "inactiveFlag = false and projectFlag = false" {
		t.Errorf("conditions = %q", v)
	}
	if v := q.Get("fields"); v != "id,name" {
		t.Errorf("fields = %q", v)
	}
	if v := q.Get("orderBy"); v != "name" {
		t.Errorf("orderBy = %q", v)
	}
}

func TestBoardStatusesPath(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(`[{"id":5,"name":"New","sortOrder":1,"defaultFlag":true}]`))
	}))
	defer srv.Close()
	c, _ := testClient(t, srv, nil)

	statuses, err := c.BoardStatuses(context.Background(), 12)
	if err != nil {
		t.Fatal(err)
	}
	if path != "/v4_6_release/apis/3.0/service/boards/12/statuses" {
		t.Errorf("path = %q", path)
	}
	if len(statuses) != 1 || !statuses[0].DefaultFlag {
		t.Errorf("statuses = %+v", statuses)
	}
}
