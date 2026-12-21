package centreon

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const maxErrorBodySize = 1 << 20 // 1 MB

// APIError represents an error response from the Centreon API.
type APIError struct {
	HTTPStatus int    `json:"-"`
	Code       int    `json:"code"`
	Message    string `json:"message"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("centreon API error (HTTP %d): %s", e.HTTPStatus, e.Message)
}

// routeNotFoundPrefix is the fixed leading text of the Symfony "no matching
// route" error that Centreon returns when an endpoint is not available: the path
// is unregistered, or registered but not for the requested method (for example
// the per-id detail GET on a pre-25.10 Centreon, where the path exists only for
// DELETE and PATCH). A resource-not-found 404 uses a different message, such as
// "Host not found".
const routeNotFoundPrefix = "No route found for"

// IsRouteNotFound reports whether this error is a routing 404: the requested
// endpoint is not available on the connected Centreon (the path is unregistered,
// or not registered for this method), as opposed to a resource 404 where the
// endpoint exists but the requested resource does not. Both are HTTP 404; the
// distinguishing signal is the message, which begins "No route found for ..."
// for a routing 404 and is a resource message such as "Host not found"
// otherwise. Callers use this to gate endpoints that exist only on newer
// Centreon releases and to degrade gracefully on older ones.
//
// The body "code" field is deliberately NOT used: it is not stable across
// versions. A routing 404 carries code 0 on 25.10 but code 404 on 24.10 (both
// live-verified), while a resource 404 carries code 404 on both, so code cannot
// discriminate the two on 24.10. The message prefix is the only cross-version
// signal. An empty or non-JSON 404 body lacks the prefix and is correctly not
// treated as a routing error. The message comes from the response body, so this
// check runs inside the client (the layer that owns the response); a gateway
// consumer reads only the returned bool and never has to parse the message.
func (e *APIError) IsRouteNotFound() bool {
	return e != nil &&
		e.HTTPStatus == http.StatusNotFound &&
		strings.HasPrefix(e.Message, routeNotFoundPrefix)
}

// ErrUnsupportedListOption is wrapped by the error a list method returns when
// a ListOption cannot be sent to the connected Centreon with the meaning the
// caller gave it. The commands and connectors endpoints on Centreon 26.10 ignore
// filters they do not know and return every row, so the client refuses such an
// option before sending anything instead of returning unfiltered results. Test
// for it with errors.Is. See "Commands and connectors on Centreon 26.10" in
// doc/querying.md for the supported subset.
var ErrUnsupportedListOption = errors.New("centreon: list option not supported by this endpoint")

// ErrRequiresNewerCentreon is wrapped by the error a method returns, before the
// operation's request is sent, when the connected Centreon is too old for the
// operation or for a field the request sets. For example CommandService.Update,
// Delete and Duplicate need Centreon 26.10 or later, and so does a non-empty
// CreateCommandRequest.Comment. The message names the operation, the version it
// needs and the version detected. Test for it with errors.Is.
var ErrRequiresNewerCentreon = errors.New("centreon: operation needs a newer Centreon version")

// ErrRepeatedPage is wrapped by the error an All iterator yields when a page
// holds exactly the same rows as the page before it, compared by their JSON
// encoding. A server that ignores the page parameter answers that way, and so
// does a listing where a whole page of rows was inserted ahead of the read
// position between two requests. The iterator yields this error instead of the
// repeated rows and stops, so the rows already yielded may not be the whole
// collection. Test for it with errors.Is.
var ErrRepeatedPage = errors.New("centreon: list endpoint repeated the previous page")

// NotFoundError indicates a resource was not found via filtered list lookup.
type NotFoundError struct {
	Resource string
	ID       int
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("centreon: %s with ID %d not found", e.Resource, e.ID)
}

// parseError reads an HTTP response and returns an *APIError.
func parseError(resp *http.Response) error {
	apiErr := &APIError{HTTPStatus: resp.StatusCode}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodySize))
	if err != nil || len(body) == 0 {
		apiErr.Message = http.StatusText(resp.StatusCode)
		return apiErr
	}
	if err := json.Unmarshal(body, apiErr); err != nil {
		apiErr.Message = string(body)
	}
	return apiErr
}

// IsRouteNotFound reports whether err is, or wraps, an *APIError for a route
// that is not registered on the connected Centreon (a routing 404 rather than a
// resource 404). See (*APIError).IsRouteNotFound. It returns false for a nil
// error or any error that is not an *APIError.
func IsRouteNotFound(err error) bool {
	if apiErr, ok := errors.AsType[*APIError](err); ok {
		return apiErr.IsRouteNotFound()
	}
	return false
}
