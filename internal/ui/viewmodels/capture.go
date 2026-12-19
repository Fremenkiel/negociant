package viewmodels

// The capture form of a visit. Context is what the user typed.
type Capture struct {
	Layout
	Context		string
	Errors		map[string]string
}
