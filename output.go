package gonkey

// Output receives each completed scenario after its checks.
type Output interface {
	Process(*Result) error
}
