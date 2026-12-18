package gonkey

// Checker returns assertion mismatches separately from execution errors.
type Checker interface {
	Check(*Test, *Result) ([]error, error)
}
