package wire

import (
	"bytes"
	"strings"
	"testing"
)

func TestStrictRuntimeInput(t *testing.T) {
	for _, raw := range []string{
		`{}`, `{"protocol":"other"}`,
		`{"protocol":"lekalo/runtime/v1"}{}`,
		`{"protocol":"lekalo/runtime/v1","x":"\ud800"}`,
		`{"protocol":"lekalo/runtime/v1","x":"\udc00"}`,
		`{"protocol":"lekalo/runtime/v1","x":"` + "\xff" + `"}`,
		`{"protocol":"lekalo/runtime/v1","x":` + strings.Repeat("[", 127) + strings.Repeat("]", 127) + "}",
		`{"protocol":"lekalo/runtime/v1"}` + strings.Repeat(" ", MaxInput),
	} {
		var buf bytes.Buffer
		err := Serve(strings.NewReader(raw), &buf, func(Object) (any, error) { t.Fatal("invalid request reached handler"); return nil, nil })
		if err == nil || buf.Len() > 0 {
			t.Fatal("invalid request must not produce a response")
		}
	}
}

func TestUnicodeAndEscapedSeparators(t *testing.T) {
	raw := `{"protocol":"lekalo/runtime/v1","request_id":"abc","input":"<\ud83d\ude00&>\u2028\\u2029"}`
	var buf bytes.Buffer
	err := Serve(strings.NewReader(raw), &buf, func(req Object) (any, error) { return req["input"], nil })
	want := `{"protocol":"lekalo/runtime/v1","request_id":"abc","result":"<😀&>` + "\u2028" + `\\u2029"}`
	if err != nil || buf.String() != want {
		t.Fatalf("%v %q", err, buf.String())
	}
}
