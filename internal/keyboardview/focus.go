package keyboardview

type Binding struct {
	Key, Identity, Kind, Scene, Lifetime, Document string
	Version                                        uint64
}
type Request struct {
	Serial        uint64
	Key, Identity string
}
