package centreon

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
)

// BulkResult is the outcome for one entry of a bulk operation. The doc of each
// bulk method says which object ID names.
type BulkResult struct {
	// ID is the object Href names, parsed from it; 0 when Href carries no ID.
	ID int `json:"-"`
	// Href is the entry's reference as the server sent it; "" when the entry
	// has none.
	Href string `json:"href"`
	// Status is the HTTP status the server reports for this entry. The doc of
	// each bulk method lists the values its route uses.
	Status  int    `json:"status"`
	Message string `json:"message"`
}

// OK reports whether the entry succeeded (a 2xx Status).
func (r *BulkResult) OK() bool {
	return r.Status >= http.StatusOK && r.Status < http.StatusMultipleChoices
}

// BulkError is returned by a bulk method, together with the full results, when
// one or more entries failed. Test for it with errors.AsType.
type BulkError struct {
	// Op names the call, for example "delete services".
	Op string
	// Failed holds the entries that were not 2xx, in server order.
	Failed []BulkResult
	// Total is the number of entries the server answered with.
	Total int
}

func (e *BulkError) Error() string {
	msgs := make([]string, 0, len(e.Failed))
	for i := range e.Failed {
		msgs = append(msgs, e.Failed[i].Message)
	}
	return fmt.Sprintf("centreon: %s: %d of %d failed: %s", e.Op, len(e.Failed), e.Total, strings.Join(msgs, "; "))
}

// idsRequest is the {"ids": [...]} body the bulk routes take.
type idsRequest struct {
	IDs []int `json:"ids"`
}

// bulkResponse is the {"results": [...]} envelope the bulk routes answer with.
type bulkResponse struct {
	Results []BulkResult `json:"results"`
}

// finishBulk sets the ID of every result from its Href with idOf, and returns a
// *BulkError for the entries that are not OK, or nil when all are.
func finishBulk(op string, results []BulkResult, idOf func(href string) int) error {
	var failed []BulkResult
	for i := range results {
		r := &results[i]
		r.ID = idOf(r.Href)
		if !r.OK() {
			failed = append(failed, *r)
		}
	}
	if len(failed) > 0 {
		return &BulkError{Op: op, Failed: failed, Total: len(results)}
	}
	return nil
}

// postBulk POSTs body to route and decodes the bulk envelope. It returns every
// entry the server sent, with a *BulkError when any is not OK.
func (c *Client) postBulk(ctx context.Context, route, op string, body any, idOf func(href string) int) ([]BulkResult, error) {
	var resp bulkResponse
	if err := c.post(ctx, route, body, &resp); err != nil {
		return nil, err
	}
	return resp.Results, finishBulk(op, resp.Results, idOf)
}

// idFromPath returns the ID in the last path segment of href, or 0 when href
// does not end in an ID. The URL is parsed first so a query or fragment cannot
// hide the ID.
func idFromPath(href string) int {
	u, err := url.Parse(href)
	if err != nil {
		return 0
	}
	id, err := strconv.Atoi(path.Base(u.Path))
	if err != nil {
		return 0
	}
	return id
}

// serviceIDFromHref returns the service_id query parameter of href, or 0 when it
// has none.
func serviceIDFromHref(href string) int {
	u, err := url.Parse(href)
	if err != nil {
		return 0
	}
	id, err := strconv.Atoi(u.Query().Get("service_id"))
	if err != nil {
		return 0
	}
	return id
}
