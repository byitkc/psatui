package store

import (
	"context"
	"testing"
	"time"

	"github.com/byitkc/psatui/internal/psa/model"
)

type fakeClient struct {
	calls map[string]int
}

func (f *fakeClient) hit(key string) { f.calls[key]++ }

func (f *fakeClient) Boards(context.Context) ([]model.Named, error) {
	f.hit("boards")
	return boards, nil
}

func (f *fakeClient) BoardStatuses(_ context.Context, id int) ([]model.BoardStatus, error) {
	f.hit("statuses")
	return []model.BoardStatus{{ID: id * 10, Name: "New"}}, nil
}

func (f *fakeClient) BoardTypes(_ context.Context, id int) ([]model.Named, error) {
	f.hit("types")
	return []model.Named{{ID: id, Name: "Request"}}, nil
}

func (f *fakeClient) BoardSubTypes(_ context.Context, id int) ([]model.Named, error) {
	f.hit("subtypes")
	return []model.Named{{ID: id, Name: "Account"}}, nil
}

func (f *fakeClient) BoardItems(_ context.Context, id int) ([]model.Named, error) {
	f.hit("items")
	return []model.Named{{ID: id, Name: "Password"}}, nil
}

func (f *fakeClient) Priorities(context.Context) ([]model.Priority, error) {
	f.hit("priorities")
	return []model.Priority{{ID: 1, Name: "P1"}}, nil
}

func (f *fakeClient) Members(context.Context) ([]model.Member, error) {
	f.hit("members")
	return []model.Member{{ID: 1, Identifier: "byoung"}}, nil
}

func (f *fakeClient) WorkRoles(context.Context) ([]model.Named, error) {
	f.hit("work-roles")
	return []model.Named{{ID: 3, Name: "Engineer"}}, nil
}

func (f *fakeClient) WorkTypes(context.Context) ([]model.Named, error) {
	f.hit("work-types")
	return []model.Named{{ID: 5, Name: "Remote"}}, nil
}

func (f *fakeClient) Locations(context.Context) ([]model.Named, error) {
	f.hit("locations")
	return []model.Named{{ID: 1, Name: "Main"}}, nil
}

func (f *fakeClient) Departments(context.Context) ([]model.Named, error) {
	f.hit("departments")
	return []model.Named{{ID: 2, Name: "IT"}}, nil
}

func TestLookupsCachePerBoard(t *testing.T) {
	useTempCache(t)
	ctx := context.Background()
	fc := &fakeClient{calls: map[string]int{}}
	l := NewLookups(New("examplecorp", "na.myconnectwise.net", time.Hour, nil), fc)

	for range 2 {
		s1, err := l.BoardStatuses(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		s2, err := l.BoardStatuses(ctx, 2)
		if err != nil {
			t.Fatal(err)
		}
		if s1[0].ID != 10 || s2[0].ID != 20 {
			t.Fatalf("boards share a cache entry: %+v %+v", s1, s2)
		}
	}
	if fc.calls["statuses"] != 2 {
		t.Errorf("status fetches = %d, want 2 (one per board)", fc.calls["statuses"])
	}

	for range 2 {
		if _, err := l.Boards(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := l.BoardTypes(ctx, 1); err != nil {
			t.Fatal(err)
		}
		if _, err := l.BoardSubTypes(ctx, 1); err != nil {
			t.Fatal(err)
		}
		if _, err := l.BoardItems(ctx, 1); err != nil {
			t.Fatal(err)
		}
		if _, err := l.Priorities(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := l.Members(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for _, k := range []string{"boards", "types", "subtypes", "items", "priorities", "members"} {
		if fc.calls[k] != 1 {
			t.Errorf("%s fetches = %d, want 1", k, fc.calls[k])
		}
	}
}
