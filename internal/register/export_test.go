package register

// NewFromInventory creates a Register with an explicit initial inventory.
// Denominations absent from inv start at zero.
// Test helper only — not part of the production API.
func NewFromInventory(inv map[Denomination]int) *Register {
	i := make(map[Denomination]int, len(denomsSorted))
	for _, d := range denomsSorted {
		i[d] = inv[d] // zero-value if not present
	}
	return &Register{inventory: i}
}
