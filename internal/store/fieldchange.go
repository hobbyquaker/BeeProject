package store

// fieldChange is one changed field in the "changes" of an activity row, as shopping items and
// commissions log them.
type fieldChange struct {
	Field string `json:"field"`
	Change
}

// equalPtr compares two nullable values.
func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
