package centreon

// nilToEmpty returns an empty, non-nil slice when s is nil, so it marshals to
// `[]` rather than `null` for API fields that reject a null array.
func nilToEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// ptrNilToEmpty returns a pointer to an empty slice when p points to a nil
// slice, so an optional PATCH array field the caller set marshals to `[]`
// rather than `null`. A nil p (field not set) and a non-nil slice are
// returned unchanged; the caller's slice is never modified.
func ptrNilToEmpty[T any](p *[]T) *[]T {
	if p != nil && *p == nil {
		empty := []T{}
		return &empty
	}
	return p
}

// namedRefIDs returns the IDs of refs. The result is never nil, so it marshals
// to `[]` for an empty list.
func namedRefIDs(refs []NamedRef) []int {
	ids := make([]int, len(refs))
	for i, r := range refs {
		ids[i] = r.ID
	}
	return ids
}
