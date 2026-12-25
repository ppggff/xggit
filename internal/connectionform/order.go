package connectionform

// Tokens name the window and the draft that a control was drawn for. An edit in
// the same report moves the draft on.
type Tokens struct{ Panel, Draft string }

// Order is a command that a control asks for.
type Order struct {
	Command   string
	Arguments map[string]any
	Continues bool // the controls drawn with it stay valid after it
}
