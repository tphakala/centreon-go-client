package centreon

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
)

func TestQueryParams_Empty(t *testing.T) {
	opts := &ListOptions{}
	q, err := opts.queryParams()
	if err != nil {
		t.Fatalf("queryParams: %v", err)
	}
	if len(q) != 0 {
		t.Errorf("expected empty query params, got %v", q)
	}
}

func TestQueryParams_Page(t *testing.T) {
	opts := &ListOptions{Page: 2, Limit: 50}
	q, err := opts.queryParams()
	if err != nil {
		t.Fatalf("queryParams: %v", err)
	}
	if q.Get("page") != "2" {
		t.Errorf("page = %q, want %q", q.Get("page"), "2")
	}
	if q.Get("limit") != "50" {
		t.Errorf("limit = %q, want %q", q.Get("limit"), "50")
	}
}

func TestQueryParams_Search(t *testing.T) {
	opts := &ListOptions{Search: Eq("name", "host1")}
	q, err := opts.queryParams()
	if err != nil {
		t.Fatalf("queryParams: %v", err)
	}
	got := q.Get("search")
	want := `{"name":{"$eq":"host1"}}`
	if got != want {
		t.Errorf("search = %q, want %q", got, want)
	}
}

func TestQueryParams_Sort(t *testing.T) {
	opts := &ListOptions{SortBy: map[string]string{"name": "asc"}}
	q, err := opts.queryParams()
	if err != nil {
		t.Fatalf("queryParams: %v", err)
	}
	got := q.Get("sort_by")
	// Parse to avoid map ordering issues
	var m map[string]string
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatalf("unmarshal sort_by: %v", err)
	}
	if m["name"] != "asc" {
		t.Errorf("sort_by[name] = %q, want %q", m["name"], "asc")
	}
}

func TestWithPage(t *testing.T) {
	opts := &ListOptions{}
	WithPage(3)(opts)
	if opts.Page != 3 {
		t.Errorf("Page = %d, want 3", opts.Page)
	}
}

func TestWithLimit(t *testing.T) {
	opts := &ListOptions{}
	WithLimit(100)(opts)
	if opts.Limit != 100 {
		t.Errorf("Limit = %d, want 100", opts.Limit)
	}
}

func TestWithSearch(t *testing.T) {
	f := Eq("name", "x")
	opts := &ListOptions{}
	WithSearch(f)(opts)
	if opts.Search == nil {
		t.Fatal("Search should not be nil")
	}
}

func TestWithSort(t *testing.T) {
	opts := &ListOptions{}
	WithSort(map[string]string{"id": "desc"})(opts)
	if opts.SortBy["id"] != "desc" {
		t.Errorf("SortBy[id] = %q, want %q", opts.SortBy["id"], "desc")
	}
}

func TestClientList_Integration(t *testing.T) {
	type item struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}

	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/hosts", func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		if page != "1" {
			t.Errorf("page = %q, want %q", page, "1")
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []item{{ID: 1, Name: "host1"}},
			"meta":   map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})

	var resp ListResponse[item]
	err := c.list(t.Context(), "/hosts", []ListOption{WithPage(1), WithLimit(10)}, &resp)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(resp.Result) != 1 {
		t.Fatalf("len(Result) = %d, want 1", len(resp.Result))
	}
	if resp.Result[0].Name != "host1" {
		t.Errorf("Name = %q, want %q", resp.Result[0].Name, "host1")
	}
	if resp.Meta.Total != 1 {
		t.Errorf("Total = %d, want 1", resp.Meta.Total)
	}
}

func TestAll_TwoPages(t *testing.T) {
	type item struct {
		ID int `json:"id"`
	}

	mux, c := newTestMux(t)
	callCount := 0

	mux.HandleFunc("GET /centreon/api/latest/items", func(w http.ResponseWriter, r *http.Request) {
		callCount++
		page := r.URL.Query().Get("page")
		switch page {
		case "", "1":
			writeJSON(w, http.StatusOK, map[string]any{
				"result": []item{{ID: 1}, {ID: 2}},
				"meta":   map[string]any{"page": 1, "limit": 2, "total": 3},
			})
		case "2":
			writeJSON(w, http.StatusOK, map[string]any{
				"result": []item{{ID: 3}},
				"meta":   map[string]any{"page": 2, "limit": 2, "total": 3},
			})
		default:
			t.Errorf("unexpected page %q", page)
		}
	})

	listFn := func(ctx context.Context, opts ...ListOption) (*ListResponse[item], error) {
		var resp ListResponse[item]
		err := c.list(ctx, "/items", opts, &resp)
		if err != nil {
			return nil, err
		}
		return &resp, nil
	}

	var collected []int
	for ptr, err := range all(t.Context(), listFn, []ListOption{WithLimit(2)}) {
		if err != nil {
			t.Fatalf("all: %v", err)
		}
		collected = append(collected, ptr.ID)
	}

	if len(collected) != 3 {
		t.Fatalf("collected %d items, want 3", len(collected))
	}
	for i, want := range []int{1, 2, 3} {
		if collected[i] != want {
			t.Errorf("collected[%d] = %d, want %d", i, collected[i], want)
		}
	}
	if callCount != 2 {
		t.Errorf("handler called %d times, want 2", callCount)
	}
}

// pagedItem is the element type the empty-page tests list.
type pagedItem struct {
	ID int `json:"id"`
}

// pagesServer describes how the test list endpoint answers: each page comes
// from pages (missing pages are empty), meta.total is total unless totals
// overrides it for that page, meta.is_approximate is sent when approximate is
// set, and ignoresPage answers every request from pages[1].
type pagesServer struct {
	pages       map[int][]pagedItem
	metaLimit   int
	total       int
	totals      map[int]int
	approximate bool
	ignoresPage bool
	maxCalls    int
}

// servePages registers the list handler for s. It fails the test and answers
// 500 once more than s.maxCalls requests arrive, so a regressed iterator stops
// quickly instead of paging until the context ends.
func servePages(t *testing.T, mux *http.ServeMux, s pagesServer) *atomic.Int32 {
	t.Helper()
	var calls atomic.Int32
	mux.HandleFunc("GET /centreon/api/latest/items", func(w http.ResponseWriter, r *http.Request) {
		n := int(calls.Add(1))
		if n > s.maxCalls {
			t.Errorf("request %d: iterator kept paging", n)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"message": "stop"})
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		page = max(page, 1)
		total := s.total
		if v, ok := s.totals[page]; ok {
			total = v
		}
		if s.ignoresPage {
			page = 1
		}
		result := s.pages[page]
		if result == nil {
			result = []pagedItem{}
		}
		meta := map[string]any{"page": page, "limit": s.metaLimit, "total": total}
		if s.approximate {
			meta["is_approximate"] = true
		}
		writeJSON(w, http.StatusOK, map[string]any{"result": result, "meta": meta})
	})
	return &calls
}

// collectIDs drains all over the test list endpoint and returns the IDs read
// until the first iterator error, which it returns as well. It overwrites each
// row's ID after reading it, as a consumer reusing the row would.
func collectIDs(ctx context.Context, c *Client, opts []ListOption) ([]int, error) {
	listFn := func(ctx context.Context, opts ...ListOption) (*ListResponse[pagedItem], error) {
		var resp ListResponse[pagedItem]
		if err := c.list(ctx, "/items", opts, &resp); err != nil {
			return nil, err
		}
		return &resp, nil
	}
	var ids []int
	for ptr, err := range all(ctx, listFn, opts) {
		if err != nil {
			return ids, err
		}
		ids = append(ids, ptr.ID)
		ptr.ID = -1
	}
	return ids, nil
}

// TestPageRepeatCheck_EncodeFailure pins that rows which cannot be encoded are
// never reported as a repeat and leave nothing to compare the next page with.
func TestPageRepeatCheck_EncodeFailure(t *testing.T) {
	var r pageRepeatCheck
	rows := []pagedItem{{ID: 1}}
	if r.repeats(rows) {
		t.Fatal("first page reported as a repeat")
	}
	if r.repeats(make(chan int)) {
		t.Error("rows that fail to encode reported as a repeat")
	}
	if r.repeats(rows) {
		t.Error("page after an encode failure compared with the page before it")
	}
	if !r.repeats(rows) {
		t.Error("identical page not reported as a repeat")
	}
}

// TestAll_StopRule pins when All stops paging: on an empty page, once the rows
// received reach a positive total that is not approximate, and on an exact
// repeat of the previous page. The page size (WithLimit or meta.limit) never
// decides it.
func TestAll_StopRule(t *testing.T) {
	cappedPages := map[int][]pagedItem{1: {{ID: 1}, {ID: 2}}, 2: {{ID: 3}, {ID: 4}}, 3: {{ID: 5}}}
	tests := []struct {
		name      string
		opts      []ListOption
		srv       pagesServer
		wantIDs   []int
		wantCalls int
		wantErrIs error
	}{
		{
			name:      "first page empty, user limit",
			opts:      []ListOption{WithLimit(50)},
			srv:       pagesServer{metaLimit: 50, total: 100000},
			wantCalls: 1,
		},
		{
			name:      "first page empty, server limit only",
			srv:       pagesServer{metaLimit: 10, total: 100000},
			wantCalls: 1,
		},
		{
			name:      "first page empty, no limit anywhere",
			srv:       pagesServer{total: 100000},
			wantCalls: 1,
		},
		{
			name:      "full page then empty page",
			opts:      []ListOption{WithLimit(2)},
			srv:       pagesServer{pages: map[int][]pagedItem{1: {{ID: 1}, {ID: 2}}}, metaLimit: 2, total: 100000},
			wantIDs:   []int{1, 2},
			wantCalls: 2,
		},
		{
			name:      "capped server with a total",
			opts:      []ListOption{WithLimit(5)},
			srv:       pagesServer{pages: cappedPages, metaLimit: 5, total: 5},
			wantIDs:   []int{1, 2, 3, 4, 5},
			wantCalls: 3,
		},
		{
			name:      "capped server without a total",
			opts:      []ListOption{WithLimit(5)},
			srv:       pagesServer{pages: cappedPages, metaLimit: 5},
			wantIDs:   []int{1, 2, 3, 4, 5},
			wantCalls: 4,
		},
		{
			name: "server ignoring page and limit, with a total",
			opts: []ListOption{WithLimit(1)},
			srv: pagesServer{
				pages: map[int][]pagedItem{1: {{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}}}, metaLimit: 1, total: 4, ignoresPage: true,
			},
			wantIDs:   []int{1, 2, 3, 4},
			wantCalls: 1,
		},
		{
			name: "repeated full page without a total",
			opts: []ListOption{WithLimit(2)},
			srv: pagesServer{
				pages: map[int][]pagedItem{1: {{ID: 1}, {ID: 2}}}, metaLimit: 2, ignoresPage: true,
			},
			wantIDs:   []int{1, 2},
			wantCalls: 2,
			wantErrIs: ErrRepeatedPage,
		},
		{
			name: "total shrinks below the rows received",
			opts: []ListOption{WithLimit(5)},
			srv: pagesServer{
				pages: map[int][]pagedItem{1: {{ID: 1}, {ID: 2}}, 2: {{ID: 3}}}, metaLimit: 5, totals: map[int]int{1: 5, 2: 2},
			},
			wantIDs:   []int{1, 2, 3},
			wantCalls: 2,
		},
		{
			name:      "approximate total below the row count",
			opts:      []ListOption{WithLimit(2)},
			srv:       pagesServer{pages: cappedPages, metaLimit: 2, total: 3, approximate: true},
			wantIDs:   []int{1, 2, 3, 4, 5},
			wantCalls: 4,
		},
		{
			name: "total grows between pages",
			opts: []ListOption{WithLimit(5)},
			srv: pagesServer{
				pages: cappedPages, metaLimit: 5, totals: map[int]int{1: 3, 2: 5, 3: 5},
			},
			wantIDs:   []int{1, 2, 3, 4, 5},
			wantCalls: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mux, c := newTestMux(t)
			tt.srv.maxCalls = tt.wantCalls + 2
			calls := servePages(t, mux, tt.srv)

			got, err := collectIDs(t.Context(), c, tt.opts)

			if !errors.Is(err, tt.wantErrIs) {
				t.Fatalf("All error = %v, want %v", err, tt.wantErrIs)
			}
			wantInt(t, "handler calls", int(calls.Load()), tt.wantCalls)
			if !slices.Equal(got, tt.wantIDs) {
				t.Errorf("collected %v, want %v", got, tt.wantIDs)
			}
		})
	}
}

func TestGetByID_Found(t *testing.T) {
	type item struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}

	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/items", func(w http.ResponseWriter, r *http.Request) {
		search := r.URL.Query().Get("search")
		expected := `{"id":{"$eq":42}}`
		if search != expected {
			t.Errorf("search = %q, want %q", search, expected)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []item{{ID: 42, Name: "found"}},
			"meta":   map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})

	listFn := func(ctx context.Context, opts ...ListOption) (*ListResponse[item], error) {
		var resp ListResponse[item]
		err := c.list(ctx, "/items", opts, &resp)
		if err != nil {
			return nil, err
		}
		return &resp, nil
	}

	got, err := getByID(t.Context(), listFn, "item", 42)
	if err != nil {
		t.Fatalf("getByID: %v", err)
	}
	if got.ID != 42 || got.Name != "found" {
		t.Errorf("got ID=%d Name=%q, want 42/found", got.ID, got.Name)
	}
}

func TestGetByID_NotFound(t *testing.T) {
	type item struct {
		ID int `json:"id"`
	}

	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/items", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []item{},
			"meta":   map[string]any{"page": 1, "limit": 10, "total": 0},
		})
	})

	listFn := func(ctx context.Context, opts ...ListOption) (*ListResponse[item], error) {
		var resp ListResponse[item]
		err := c.list(ctx, "/items", opts, &resp)
		if err != nil {
			return nil, err
		}
		return &resp, nil
	}

	_, err := getByID(t.Context(), listFn, "item", 99)
	if err == nil {
		t.Fatal("expected error")
	}
	nfErr, ok := errors.AsType[*NotFoundError](err)
	if !ok {
		t.Fatalf("expected *NotFoundError, got %T: %v", err, err)
	}
	if nfErr.Resource != "item" || nfErr.ID != 99 {
		t.Errorf("got Resource=%q ID=%d, want item/99", nfErr.Resource, nfErr.ID)
	}
}

// TestAll_BreakEarly verifies that the iterator stops fetching when the
// consumer breaks out of the range loop.
func TestAll_BreakEarly(t *testing.T) {
	type item struct {
		ID int `json:"id"`
	}

	mux, c := newTestMux(t)
	callCount := 0

	mux.HandleFunc("GET /centreon/api/latest/items", func(w http.ResponseWriter, _ *http.Request) {
		callCount++
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []item{{ID: callCount}},
			"meta":   map[string]any{"page": callCount, "limit": 1, "total": 100},
		})
	})

	listFn := func(ctx context.Context, opts ...ListOption) (*ListResponse[item], error) {
		var resp ListResponse[item]
		err := c.list(ctx, "/items", opts, &resp)
		if err != nil {
			return nil, err
		}
		return &resp, nil
	}

	count := 0
	for _, err := range all(t.Context(), listFn, []ListOption{WithLimit(1)}) {
		if err != nil {
			t.Fatalf("all: %v", err)
		}
		count++
		if count >= 2 {
			break
		}
	}

	if count != 2 {
		t.Errorf("count = %d, want 2", count)
	}
	// Should have stopped after 2 pages, not fetched all 100
	if callCount > 3 {
		t.Errorf("handler called %d times, expected at most 3", callCount)
	}
}

func TestQueryParams_ArrayFilter_JSONScalar(t *testing.T) {
	opts := &ListOptions{ArrayFilters: map[string][]string{"statuses": {"OK", "WARNING"}}}
	q, err := opts.queryParams()
	if err != nil {
		t.Fatalf("queryParams: %v", err)
	}
	got := q.Get("statuses")
	want := `["OK","WARNING"]`
	if got != want {
		t.Errorf("statuses = %q, want %q", got, want)
	}
	// The wire format is a scalar param holding a JSON array, never the bracketed
	// repeated form; assert the bracketed key never appears.
	if _, ok := q["statuses[]"]; ok {
		t.Errorf("unexpected bracketed key statuses[] present: %v", q)
	}
}

func TestQueryParams_ArrayFilter_Multi(t *testing.T) {
	opts := &ListOptions{ArrayFilters: map[string][]string{
		"types":           {"host"},
		"hostgroup_names": {"ESX-Paris", "ESX-Lyon"},
	}}
	q, err := opts.queryParams()
	if err != nil {
		t.Fatalf("queryParams: %v", err)
	}
	if got, want := q.Get("types"), `["host"]`; got != want {
		t.Errorf("types = %q, want %q", got, want)
	}
	if got, want := q.Get("hostgroup_names"), `["ESX-Paris","ESX-Lyon"]`; got != want {
		t.Errorf("hostgroup_names = %q, want %q", got, want)
	}
	// url.Values.Encode sorts keys, so the output is deterministic across runs
	// (hostgroup_names sorts before types).
	want := url.Values{
		"hostgroup_names": {`["ESX-Paris","ESX-Lyon"]`},
		"types":           {`["host"]`},
	}.Encode()
	if got := q.Encode(); got != want {
		t.Errorf("Encode() = %q, want %q", got, want)
	}
}

func TestQueryParams_ArrayFilter_EmptySkipped(t *testing.T) {
	opts := &ListOptions{ArrayFilters: map[string][]string{"statuses": {}}}
	q, err := opts.queryParams()
	if err != nil {
		t.Fatalf("queryParams: %v", err)
	}
	if _, ok := q["statuses"]; ok {
		t.Errorf("statuses key present for empty slice: %v", q)
	}
}

func TestWithArrayFilter_Accumulate(t *testing.T) {
	opts := &ListOptions{}
	WithArrayFilter("statuses", "OK")(opts)
	WithArrayFilter("statuses", "WARNING", "CRITICAL")(opts)
	wantStrSlice(t, `ArrayFilters["statuses"]`, opts.ArrayFilters["statuses"], []string{"OK", "WARNING", "CRITICAL"})
}

func TestWithArrayFilter_EmptyNoop(t *testing.T) {
	opts := &ListOptions{}
	WithArrayFilter("statuses")(opts)
	if opts.ArrayFilters != nil {
		t.Errorf("ArrayFilters = %v, want nil (empty values must be a no-op)", opts.ArrayFilters)
	}
}
