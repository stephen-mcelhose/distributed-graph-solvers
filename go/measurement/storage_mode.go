package measurement

// StorageMode declares whether a system graph is represented sparsely (non-zero
// edges only) or densely (all N x N entries materialized).
type StorageMode string

const (
	// StorageModeSparse stores only non-zero edges.
	StorageModeSparse StorageMode = "sparse"
	// StorageModeDense materializes all N x N matrix entries.
	StorageModeDense StorageMode = "dense"
)

// IsValid reports whether m is one of the declared storage modes.
func (m StorageMode) IsValid() bool {
	return m == StorageModeSparse || m == StorageModeDense
}
