package ptr

// To returns a pointer to value.
func To[T any](value T) *T {
	return &value
}

// ValueOr returns the value pointed to by pointer, or fallback when pointer is nil.
func ValueOr[T any](pointer *T, fallback T) T {
	if pointer == nil {
		return fallback
	}

	return *pointer
}

// Clone returns a copy of pointer's value, or nil when pointer is nil.
func Clone[T any](pointer *T) *T {
	if pointer == nil {
		return nil
	}

	value := *pointer
	return &value
}
