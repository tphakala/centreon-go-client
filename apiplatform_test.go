package centreon

import (
	"errors"
	"net/url"
	"reflect"
	"testing"
)

// customFilter is a caller-supplied Filter implementation. The API Platform
// translator cannot read it, so it must be rejected.
type customFilter struct{}

func (customFilter) Build() any { return map[string]any{"name": "x"} }

func TestCollectionQuery_Translates(t *testing.T) {
	tests := []struct {
		name string
		spec *collectionSpec
		opts []ListOption
		want url.Values
	}{
		{"eq name", commandsCollection, []ListOption{WithSearch(Eq("name", "x"))}, url.Values{"name[eq]": {"x"}}},
		{"lk wrapped", commandsCollection, []ListOption{WithSearch(Lk("name", "%x%"))}, url.Values{"name[lk]": {"%x%"}}},
		{"in name", commandsCollection, []ListOption{WithSearch(In("name", "a", "b"))}, url.Values{"name[eq][]": {"a", "b"}}},
		{
			"and of different operators", commandsCollection,
			[]ListOption{WithSearch(And(Eq("name", "a"), Lk("name", "%b%")))},
			url.Values{"name[eq]": {"a"}, "name[lk]": {"%b%"}},
		},
		{"eq type", commandsCollection, []ListOption{WithSearch(Eq("type", CommandTypeCheck))}, url.Values{"type": {"Check"}}},
		{"eq type int", commandsCollection, []ListOption{WithSearch(Eq("type", 1))}, url.Values{"type": {"Notification"}}},
		{
			"in type", commandsCollection,
			[]ListOption{WithSearch(In("type", CommandTypeCheck, CommandTypeNotification))},
			url.Values{"type[]": {"Check", "Notification"}},
		},
		{"connector id", connectorsCollection, []ListOption{WithSearch(Eq("id", 5))}, url.Values{"id[eq]": {"5"}}},
		{"connector id int64", connectorsCollection, []ListOption{WithSearch(Eq("id", int64(5)))}, url.Values{"id[eq]": {"5"}}},
		{"page and limit", commandsCollection, []ListOption{WithPage(2), WithLimit(3)}, url.Values{"page": {"2"}, "itemsPerPage": {"3"}}},
		{"sort", commandsCollection, []ListOption{WithSort(map[string]string{"name": "desc"})}, url.Values{"sort[name]": {"DESC"}}},
		{"bare percent", commandsCollection, []ListOption{WithSearch(Lk("name", "%"))}, url.Values{"name[lk]": {"%"}}},
		{"even backslash run before final percent", commandsCollection, []ListOption{WithSearch(Lk("name", `%foo\\%`))}, url.Values{"name[lk]": {`%foo\\%`}}},
		{"nothing", commandsCollection, nil, url.Values{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.spec.query(applyOptions(tc.opts))
			if err != nil {
				t.Fatalf("query: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("query = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCollectionQuery_RejectsUnsupportedOptions(t *testing.T) {
	tests := []struct {
		name string
		spec *collectionSpec
		opts []ListOption
	}{
		{"unsupported operator", commandsCollection, []ListOption{WithSearch(Neq("name", "x"))}},
		{"or", commandsCollection, []ListOption{WithSearch(Or(Eq("name", "a"), Eq("name", "b")))}},
		{"lk not wrapped", commandsCollection, []ListOption{WithSearch(Lk("name", "foo"))}},
		{"lk escaped trailing percent", commandsCollection, []ListOption{WithSearch(Lk("name", `%foo\%`))}},
		{"lk non-string", commandsCollection, []ListOption{WithSearch(Lk("name", 5))}},
		{"empty name", commandsCollection, []ListOption{WithSearch(Eq("name", ""))}},
		{"in without values", commandsCollection, []ListOption{WithSearch(In("name"))}},
		{"duplicate key", commandsCollection, []ListOption{WithSearch(And(Eq("name", "a"), Eq("name", "b")))}},
		{"eq and in on one field", commandsCollection, []ListOption{WithSearch(And(Eq("name", "a"), In("name", "b", "c")))}},
		{"two lk on one field", commandsCollection, []ListOption{WithSearch(And(Lk("name", "%a%"), Lk("name", "%b%")))}},
		{"duplicate key in nested and", commandsCollection, []ListOption{WithSearch(And(Eq("name", "a"), And(Eq("name", "b"))))}},
		{"duplicate plain key", commandsCollection, []ListOption{WithSearch(And(Eq("type", CommandTypeCheck), In("type", CommandTypeNotification)))}},
		{"commands id field", commandsCollection, []ListOption{WithSearch(Eq("id", 1))}},
		{"caller filter type", commandsCollection, []ListOption{WithSearch(customFilter{})}},
		{"array filter", commandsCollection, []ListOption{WithArrayFilter("statuses", "OK")}},
		{"connectors sort", connectorsCollection, []ListOption{WithSort(map[string]string{"name": "ASC"})}},
		{"commands sort on id", commandsCollection, []ListOption{WithSort(map[string]string{"id": "ASC"})}},
		{"sort direction", commandsCollection, []ListOption{WithSort(map[string]string{"name": "UP"})}},
		{"in with a bad value", commandsCollection, []ListOption{WithSearch(In("type", CommandTypeCheck, "Notification"))}},
		{"type out of range", commandsCollection, []ListOption{WithSearch(Eq("type", 9))}},
		{"type as string", commandsCollection, []ListOption{WithSearch(Eq("type", "Check"))}},
		{"connector id as string", connectorsCollection, []ListOption{WithSearch(Eq("id", "5"))}},
		{"connector id zero", connectorsCollection, []ListOption{WithSearch(Eq("id", 0))}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.spec.query(applyOptions(tc.opts))
			if !errors.Is(err, ErrUnsupportedListOption) {
				t.Errorf("query error = %v, want ErrUnsupportedListOption", err)
			}
		})
	}
}
