package main

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/ichinya/lekalo-go/internal/wire"
)

func TestExpressions(t *testing.T) {
	for raw, want := range map[string]string{
		`{"PlainInt":0}`:          "0",
		`{"Str":"x\u003c\u0026"}`: `"x<&"`,
		`{"Equal":[true,{"Int":-42},{"Call":["lekGetInt",[{"Str":"x"}]]}]}`:     `((-42) != (lekGetInt(env, "x")))`,
		`{"If":[{"Bool":true},{"Int":1},{"Call":["lekClock",[]]},"Int"]}`:       "(func() int64 { if true { return 1 }; return lekClock(env) })()",
		`{"And":[{"Not":{"Bool":true}},{"Compare":["<",{"Int":1},{"Int":2}]}]}`: "((!(true))) && ((1 < 2))",
		`{"Or":[{"Bool":false},{"Call":["lekIsNull",[{"Str":"field"}]]}]}`:      `(false) || (lekIsNull(env, "field"))`,
	} {
		d := json.NewDecoder(strings.NewReader(raw))
		d.UseNumber()
		var body any
		if err := d.Decode(&body); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		if err := emit(&out, body); err != nil || out.String() != want {
			t.Errorf("%s emitted %q (%v)", raw, out.String(), err)
		}
	}
}

func TestIntegerLiterals(t *testing.T) {
	for _, op := range []string{"Int", "PlainInt"} {
		for _, raw := range []string{"0", "-1", "-9223372036854775808", "9223372036854775807"} {
			var out strings.Builder
			if err := emit(&out, wire.Object{op: json.Number(raw)}); err != nil || out.String() != raw {
				t.Errorf("%s %s emitted %q (%v)", op, raw, out.String(), err)
			}
		}
		for _, raw := range []string{"-0", "0.0", "1e0", "-9223372036854775809", "9223372036854775808"} {
			var out strings.Builder
			if err := emit(&out, wire.Object{op: json.Number(raw)}); err == nil {
				t.Errorf("%s accepted %s", op, raw)
			}
		}
	}
}

func TestProjection(t *testing.T) {
	param := wire.Object{"scope": "input", "field": "tag", "ty": wire.Object{"Set": "Str"}, "nullable": true}
	record := wire.Object{"id": "enabled", "params": []any{param}, "body": wire.Object{"Bool": true}, "result": wire.Object{"Scalar": "Bool"}}
	program, err := project("test", []any{record})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = parser.ParseFile(token.NewFileSet(), "main.go", program, parser.AllErrors); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`{"input", "tag", "set:string", true}`, `row["value"] = lekEncBool(true)`} {
		if !strings.Contains(program, part) {
			t.Errorf("missing %s", part)
		}
	}
	for _, raw := range []any{nil, wire.Object{}, wire.Object{"Int": json.Number("9223372036854775808")}, wire.Object{"Call": []any{"a", nil}}, wire.Object{"Bool": true, "Int": json.Number("3")}} {
		record["body"] = raw
		if _, err := project("test", []any{record}); err == nil {
			t.Errorf("accepted %v", raw)
		}
	}
}

func TestScalarAndSetEncoders(t *testing.T) {
	for scalar, encoder := range map[string]string{"Bool": "Bool", "Int": "Int", "Str": "Str", "DateTime": "Dt", "Duration": "Dur"} {
		for kind, prefix := range map[string]string{"Scalar": "", "Set": "Set"} {
			got, err := expressionType(wire.Object{kind: scalar})
			if err != nil || got.encoder != prefix+encoder {
				t.Error(kind, scalar, got, err)
			}
		}
	}
}
