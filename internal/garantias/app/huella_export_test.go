package app

// HuellaDeParaPruebas exposes the fingerprint production computes for a
// command to the external test package, which needs it to build the stored
// event a replay or a mismatch expects. An EntregarCmd goes through
// huellaDeEntregar, exactly as Entregar does, so a test can never store a
// fingerprint production would not have written.
func HuellaDeParaPruebas(cmd any) string {
	switch c := cmd.(type) {
	case EntregarCmd:
		return huellaDeEntregar(c)
	case *EntregarCmd:
		if c == nil {
			return huellaDe(cmd)
		}
		return huellaDeEntregar(*c)
	}
	return huellaDe(cmd)
}
