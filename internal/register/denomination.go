package register

// Denomination represents a EUR coin or banknote.
type Denomination string

// All valid EUR denominations. Naming mirrors the JSON wire format used by the API:
// whole euros are EUR_{n}, sub-euro values use an underscore in place of the decimal
// point (e.g. EUR_0_50 = €0.50). €100/€200/€500 notes are excluded — a currywurst
// machine realistically never holds or dispenses them.
const (
	EUR_0_01 Denomination = "EUR_0_01" // €0.01 — 1 cent
	EUR_0_02 Denomination = "EUR_0_02" // €0.02 — 2 cents
	EUR_0_05 Denomination = "EUR_0_05" // €0.05 — 5 cents
	EUR_0_10 Denomination = "EUR_0_10" // €0.10 — 10 cents
	EUR_0_20 Denomination = "EUR_0_20" // €0.20 — 20 cents
	EUR_0_50 Denomination = "EUR_0_50" // €0.50 — 50 cents
	EUR_1    Denomination = "EUR_1"    // €1.00 — 100 cents
	EUR_2    Denomination = "EUR_2"    // €2.00 — 200 cents
	EUR_5    Denomination = "EUR_5"    // €5.00 — 500 cents
	EUR_10   Denomination = "EUR_10"   // €10.00 — 1000 cents
	EUR_20   Denomination = "EUR_20"   // €20.00 — 2000 cents
	EUR_50   Denomination = "EUR_50"   // €50.00 — 5000 cents
)

// denomValue maps each denomination to its value in cents.
var denomValue = map[Denomination]int{
	EUR_0_01: 1,
	EUR_0_02: 2,
	EUR_0_05: 5,
	EUR_0_10: 10,
	EUR_0_20: 20,
	EUR_0_50: 50,
	EUR_1:    100,
	EUR_2:    200,
	EUR_5:    500,
	EUR_10:   1000,
	EUR_20:   2000,
	EUR_50:   5000,
}

// denomsSorted lists all denominations in descending order of value.
// The change algorithm depends on this ordering to find the minimum-coin solution first.
var denomsSorted = []Denomination{
	EUR_50, EUR_20, EUR_10, EUR_5, EUR_2, EUR_1,
	EUR_0_50, EUR_0_20, EUR_0_10, EUR_0_05, EUR_0_02, EUR_0_01,
}

// Value returns the value in cents of d and whether d is a known denomination.
func Value(d Denomination) (int, bool) {
	v, ok := denomValue[d]
	return v, ok
}
