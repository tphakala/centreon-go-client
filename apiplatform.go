package centreon

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Centreon Web 26.10 serves /configuration/commands and
// /configuration/connectors as API Platform collections. They take page and
// itemsPerPage instead of page and limit, name[eq] and name[lk] instead of the
// search JSON, and sort[field]=DIR instead of sort_by. They answer with a bare
// array, or with a JSON-LD {member, totalItems, view} object when asked for
// application/ld+json (All follows the view's next link), and they silently
// ignore any query key they do not know. The code in this file translates
// ListOptions into that format, and refuses an option it cannot translate
// exactly instead of letting the server ignore it and return every row.

// filterStyle is how a field's conditions are written in the query string.
type filterStyle int

const (
	// styleOperator writes field[eq]=v, field[eq][]=v for each value of an $in,
	// and field[lk]=v.
	styleOperator filterStyle = iota
	// stylePlain writes field=v, and field[]=v for each value of an $in.
	stylePlain
)

// collectionField describes one filterable field of a collection.
type collectionField struct {
	style  filterStyle
	ops    map[string]bool
	encode func(any) (string, error)
}

// collectionSpec describes the filters and sorts one API Platform collection
// accepts. Design rule: a spec exposes only filters that both Centreon 25.10 and
// 26.10 can apply, so caller code is portable. is_activated and
// is_from_monitoring_connector exist only on 26.10, and the second ignores
// false, so they are left out.
type collectionSpec struct {
	resource string
	fields   map[string]collectionField
	sorts    map[string]bool
}

// nameField is the name filter and sort field of both collections.
const nameField = "name"

var (
	opsEq   = map[string]bool{opEq: true, opIn: true}
	opsName = map[string]bool{opEq: true, opIn: true, opLk: true}
)

var commandsCollection = &collectionSpec{
	resource: "commands",
	fields: map[string]collectionField{
		nameField: {style: styleOperator, ops: opsName, encode: encodeName},
		"type":    {style: stylePlain, ops: opsEq, encode: encodeCommandType},
	},
	sorts: map[string]bool{nameField: true, "type": true},
}

var connectorsCollection = &collectionSpec{
	resource: "connectors",
	fields: map[string]collectionField{
		"id":      {style: styleOperator, ops: opsEq, encode: encodePositiveID},
		nameField: {style: styleOperator, ops: opsName, encode: encodeName},
	},
}

// apiPlatformCollection is the JSON-LD body of a collection. Member is a
// pointer so a body in another format (which decodes without error but has no
// member key) is told apart from an empty page.
type apiPlatformCollection[T any] struct {
	Member     *[]T                   `json:"member"`
	TotalItems int                    `json:"totalItems"`
	View       *partialCollectionView `json:"view"`
}

// partialCollectionView is the view object of a paged JSON-LD collection. Its
// next link is present on every page before the last (checked live on 26.10.2),
// and the whole view is absent when a page-only request fits one page.
type partialCollectionView struct {
	Next string `json:"next"`
}

// nextPage is the paging signal of the view; a nil view gives no signal.
func (v *partialCollectionView) nextPage() nextPage {
	switch {
	case v == nil:
		return nextPageUnknown
	case v.Next != "":
		return nextPageLinked
	default:
		return nextPageNone
	}
}

func (s *collectionSpec) unsupported(format string, args ...any) error {
	return fmt.Errorf("%w: %s: %s", ErrUnsupportedListOption, s.resource, fmt.Sprintf(format, args...))
}

// query translates o into the collection's query parameters. It sends page
// whenever Page is set, so every request made by All carries it.
func (s *collectionSpec) query(o *ListOptions) (url.Values, error) {
	q := url.Values{}
	if o.Page > 0 {
		q.Set("page", strconv.Itoa(o.Page))
	}
	if o.Limit > 0 {
		q.Set("itemsPerPage", strconv.Itoa(o.Limit))
	}
	if len(o.ArrayFilters) > 0 {
		return nil, s.unsupported("array filters are only for /monitoring/resources")
	}
	if o.Search != nil {
		if err := s.addFilter(q, o.Search, map[string]bool{}); err != nil {
			return nil, err
		}
	}
	for _, field := range slices.Sorted(maps.Keys(o.SortBy)) {
		dir := strings.ToUpper(o.SortBy[field])
		if !s.sorts[field] {
			return nil, s.unsupported("sort by %q", field)
		}
		if dir != "ASC" && dir != "DESC" {
			return nil, s.unsupported("sort direction %q for %q, want ASC or DESC", o.SortBy[field], field)
		}
		q.Set("sort["+field+"]", dir)
	}
	return q, nil
}

// addFilter adds f to q. seen holds the parameters already set, shared across
// the recursion into $and.
func (s *collectionSpec) addFilter(q url.Values, f Filter, seen map[string]bool) error {
	switch v := f.(type) {
	case condition:
		return s.addCondition(q, v, seen)
	case aggregator:
		if v.op != "$and" {
			return s.unsupported("%s filters", v.op)
		}
		for _, child := range v.children {
			if err := s.addFilter(q, child, seen); err != nil {
				return err
			}
		}
		return nil
	default:
		return s.unsupported("filter type %T", f)
	}
}

// param returns the query parameter name for a condition, and the key under
// which repeats are detected. The server ORs repeated values of one parameter,
// so And(Eq(name, a), Eq(name, b)) must not turn into name IN (a, b).
func (f collectionField) param(field, op string) (name, key string) {
	if f.style == stylePlain {
		if op == opIn {
			return field + "[]", field
		}
		return field, field
	}
	switch op {
	case opLk:
		return field + "[lk]", field + "[lk]"
	case opIn:
		return field + "[eq][]", field + "[eq]"
	default:
		return field + "[eq]", field + "[eq]"
	}
}

func (s *collectionSpec) addCondition(q url.Values, c condition, seen map[string]bool) error {
	f, ok := s.fields[c.field]
	if !ok {
		return s.unsupported("filter on field %q", c.field)
	}
	if !f.ops[c.operator] {
		return s.unsupported("operator %s on field %q", c.operator, c.field)
	}
	name, key := f.param(c.field, c.operator)
	if seen[key] {
		return s.unsupported("field %q is filtered more than once", c.field)
	}
	seen[key] = true

	switch c.operator {
	case opIn:
		values, ok := c.value.([]any)
		if !ok || len(values) == 0 {
			return s.unsupported("$in on field %q needs at least one value", c.field)
		}
		for _, v := range values {
			enc, err := f.encode(v)
			if err != nil {
				return s.unsupported("field %q: %v", c.field, err)
			}
			q.Add(name, enc)
		}
	case opLk:
		str, ok := c.value.(string)
		if !ok || !isWrappedLikePattern(str) {
			return s.unsupported("$lk on field %q must be a %%...%% pattern", c.field)
		}
		q.Set(name, str)
	default:
		enc, err := f.encode(c.value)
		if err != nil {
			return s.unsupported("field %q: %v", c.field, err)
		}
		q.Set(name, enc)
	}
	return nil
}

// isWrappedLikePattern reports whether s starts with % and ends with an
// unescaped %. Centreon 26.10 wraps an $lk value in %...% itself, while 25.10
// passes it to SQL LIKE as given, so only a pattern that is already wrapped
// means the same on both. "%" alone qualifies. An odd run of backslashes before
// the last % escapes it.
func isWrappedLikePattern(s string) bool {
	if s == "" || s[0] != '%' || s[len(s)-1] != '%' {
		return false
	}
	body := s[:len(s)-1]
	run := len(body) - len(strings.TrimRight(body, `\`))
	return run%2 == 0
}

var errEncode = errors.New("unsupported value")

func encodeName(v any) (string, error) {
	if s, ok := v.(string); ok && s != "" {
		return s, nil
	}
	return "", fmt.Errorf("%w %v: want a non-empty string", errEncode, v)
}

func encodePositiveID(v any) (string, error) {
	switch n := v.(type) {
	case int:
		if n > 0 {
			return strconv.Itoa(n), nil
		}
	case int64:
		if n > 0 {
			return strconv.FormatInt(n, 10), nil
		}
	}
	return "", fmt.Errorf("%w %v: want an integer greater than 0", errEncode, v)
}

// encodeCommandType accepts only a CommandType or an int, never the name as a
// string: Eq("type", "Check") would send a string to a 25.10 server, which
// compares it with an integer column and matches nothing.
func encodeCommandType(v any) (string, error) {
	var t CommandType
	switch n := v.(type) {
	case CommandType:
		t = n
	case int:
		t = CommandType(n)
	default:
		return "", fmt.Errorf("%w %v: want a CommandType", errEncode, v)
	}
	if name, ok := t.apiName(); ok {
		return name, nil
	}
	return "", fmt.Errorf("%w %d: want a command type from 1 to 4", errEncode, int(t))
}

// listCollection lists path in the format the connected Centreon expects:
// the legacy list on versions before 26.10, the API Platform collection from
// 26.10. Like the legacy list it returns a non-nil response alongside an error.
func listCollection[T any](
	ctx context.Context, c *Client, path string, spec *collectionSpec, opts []ListOption,
) (*ListResponse[T], error) {
	resp, _, err := listCollectionPage[T](ctx, c, path, spec, opts)
	return resp, err
}

// allCollection iterates a collection like all, but on Centreon 26.10 it asks
// for another page while the response's view links one and fewer rows than a
// positive total have arrived, so a server that serves fewer rows than
// WithLimit asked for does not end it early.
func allCollection[T any](
	ctx context.Context, c *Client, path string, spec *collectionSpec, opts []ListOption,
) iter.Seq2[*T, error] {
	return allPages(ctx, func(ctx context.Context, opts []ListOption) (*ListResponse[T], nextPage, error) {
		return listCollectionPage[T](ctx, c, path, spec, opts)
	}, opts)
}

// listCollectionPage is listCollection plus what the response says about the
// next page. Only a 26.10 body can say anything; every other result is
// nextPageUnknown.
func listCollectionPage[T any](
	ctx context.Context, c *Client, path string, spec *collectionSpec, opts []ListOption,
) (*ListResponse[T], nextPage, error) {
	used, modern, err := c.apiPlatformCollections(ctx)
	if err != nil {
		return &ListResponse[T]{}, nextPageUnknown, err
	}
	if !modern {
		resp, err := legacyList[T](ctx, c, path, used, opts)
		return resp, nextPageUnknown, err
	}

	o := applyOptions(opts)
	q, err := spec.query(o)
	if err != nil {
		return &ListResponse[T]{}, nextPageUnknown, err
	}
	fullPath := path
	if encoded := q.Encode(); encoded != "" {
		fullPath = path + "?" + encoded
	}
	var coll apiPlatformCollection[T]
	if err := c.doAccept(ctx, http.MethodGet, fullPath, acceptJSONLD, nil, &coll); err != nil {
		if isShapeMismatch(err) {
			c.forgetServerVersion(used)
		}
		return &ListResponse[T]{}, nextPageUnknown, err
	}
	if coll.Member == nil {
		c.forgetServerVersion(used)
		return &ListResponse[T]{}, nextPageUnknown, fmt.Errorf(
			"centreon: decode response: %s list has no JSON-LD member array (unexpected response shape for the detected Centreon version)",
			spec.resource)
	}
	return &ListResponse[T]{
		Result: *coll.Member,
		Meta:   Meta{Page: max(o.Page, 1), Limit: max(o.Limit, 0), Total: coll.TotalItems},
	}, coll.View.nextPage(), nil
}

// legacyList is the list request of Centreon before 26.10. A body in the other
// format means the version used was wrong, so it is forgotten.
func legacyList[T any](
	ctx context.Context, c *Client, path string, used ComponentVersion, opts []ListOption,
) (*ListResponse[T], error) {
	var resp ListResponse[T]
	err := c.list(ctx, path, opts, &resp)
	if isShapeMismatch(err) {
		c.forgetServerVersion(used)
	}
	return &resp, err
}

// getVersioned fetches one resource by id. From Centreon 26.10 it uses the
// per-id route; before that there is none, so it falls back to a filtered list
// lookup. A missing resource is a *NotFoundError on both. One version decision
// covers the whole call.
func getVersioned[T any](ctx context.Context, c *Client, path string, id int, resource string) (*T, error) {
	used, modern, err := c.apiPlatformCollections(ctx)
	if err != nil {
		return nil, err
	}
	if !modern {
		return getByID(ctx, func(ctx context.Context, opts ...ListOption) (*ListResponse[T], error) {
			return legacyList[T](ctx, c, path, used, opts)
		}, resource, id)
	}

	var v T
	if err := c.get(ctx, fmt.Sprintf("%s/%d", path, id), &v); err != nil {
		if apiErr, ok := errors.AsType[*APIError](err); ok && apiErr.HTTPStatus == http.StatusNotFound {
			if apiErr.IsRouteNotFound() {
				c.forgetServerVersion(used)
				return nil, err
			}
			return nil, &NotFoundError{Resource: resource, ID: id}
		}
		return nil, err
	}
	return &v, nil
}
