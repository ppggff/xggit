package cmdexec

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sync"

	"xggit/internal/commandjson"
)

type FormField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func (f *FormField) UnmarshalJSON(raw []byte) error {
	fields, err := commandjson.Object(raw)
	if err != nil {
		return err
	}
	if len(fields) != 2 || fields["name"] == nil || fields["value"] == nil {
		return fmt.Errorf("参数草稿需要 name 和 value")
	}
	var next FormField
	for _, field := range [...]struct {
		key string
		out *string
	}{{"name", &next.Name}, {"value", &next.Value}} {
		v := fields[field.key]
		if bytes.Equal(v, []byte("null")) || json.Unmarshal(v, field.out) != nil {
			return fmt.Errorf("参数草稿需要文字：%s", field.key)
		}
	}
	*f = next
	return nil
}

type ColumnWidth struct {
	ID    string `json:"id"`
	Width string `json:"width"`
}

type SelectionRange struct {
	First     string `json:"first"`
	Last      string `json:"last"`
	Operation string `json:"operation"`
}

type DirectoryChange struct {
	Target    string `json:"target"`
	Expanded  bool   `json:"expanded"`
	Recursive bool   `json:"recursive,omitempty"`
}

func Bool(v bool) *bool     { return &v }
func Text(v string) *string { return &v }

// Payload marks the concrete request values that controls can submit.
// Embed Empty for an unaddressed request, or Address for a scoped one.
type Payload interface{ commandPayload() }
type Empty struct{}

func (Empty) commandPayload()   {}
func (Address) commandPayload() {}

// A typed pool avoids copying each large parameter value into a heap
// interface on every frame. Only zeroed structs enter the pool; the caller
// owns the JSON and it is never recycled.
var argPools sync.Map

func argumentPool[T Payload]() *sync.Pool {
	key := reflect.TypeFor[T]()
	if p, ok := argPools.Load(key); ok {
		return p.(*sync.Pool)
	}
	p, _ := argPools.LoadOrStore(key, &sync.Pool{New: func() any { return new(T) }})
	return p.(*sync.Pool)
}

// EncodeArgs returns the JSON form of v. The caller owns it.
func EncodeArgs[T Payload](v T) json.RawMessage {
	data, _ := encodeArgs(v, false)
	return data
}

// EncodeControlArgs also returns the original control key.
func EncodeControlArgs[T Payload](v T) (json.RawMessage, string) { return encodeArgs(v, true) }

func encodeArgs[T Payload](v T, control bool) (json.RawMessage, string) {
	pool := argumentPool[T]()
	buf := pool.Get().(*T)
	*buf = v
	data, _ := json.Marshal(buf)
	// Inspect the pooled pointer while it is live. Converting a concrete
	// request value to an interface here would allocate again for each control.
	var request any = buf
	if reflect.TypeFor[T]().Kind() != reflect.Struct {
		request = any(*buf) // interface or pointer passed by a command bridge
	}
	line, hasLine := request.(interface{ SendEmptyLine() bool })
	clearLine := hasLine && len(data) > 0 && data[0] == '{' && line.SendEmptyLine()
	var zero T
	*buf = zero
	pool.Put(buf)

	var key string
	if control {
		sum := sha256.Sum256(data)
		key = hex.EncodeToString(sum[:])
	}
	// A mounted Go To control distinguishes omission (open) from clearing
	// the field. The explicit empty line does not contribute to its key.
	if clearLine {
		data = data[:len(data)-1]
		if len(data) > 1 {
			data = append(data, ',')
		}
		data = append(data, `"line":""}`...)
	}
	return data, key
}
