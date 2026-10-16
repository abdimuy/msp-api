package domain

// MontoTierOrderOKForTest exposes the tier-order predicate to the external
// test package, so a test can state what the rule alone accepts.
func MontoTierOrderOKForTest(m MontoSnapshot) bool { return montoTierOrderOK(m) }
