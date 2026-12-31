package runtime

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/ichinya/lekalo-go/internal/wire"
)

func readObject(t *testing.T, path string) wire.Object {
	t.Helper()
	buf, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var result wire.Object
	if err = json.Unmarshal(buf, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func request(t *testing.T, op string, input any) wire.Object {
	t.Helper()
	value, err := Handle(wire.Object{"request_id": "test-request", "operation": op, "input": input})
	if err != nil {
		t.Fatal(err)
	}
	return value.(wire.Object)
}

func TestDescribe(t *testing.T) {
	pkg := readObject(t, "../lekalo.package.json")
	info := request(t, "describe", wire.Object{})
	want := wire.Object{"id": pkg["id"], "version": pkg["version"], "rules_api": []string{"lekalo/contract-rules/v1"},
		"binding_apis": []string{"lekalo-go.queries/v1"}, "capabilities": []string{"source.declarations/v1", "source.matches/v1"},
		"operations": []string{"check", "target.version"}}
	if !reflect.DeepEqual(info, want) || pkg["command"].([]any)[0] != "lekalo-go-check" {
		t.Fatal(info)
	}
}

func TestVersions(t *testing.T) {
	for want, versions := range map[bool][]string{
		true:  {"1.18", "1.21", "1.22", "1.23", "1.24", "1.26", "1.26.9"},
		false: {"1.10", "1.17.9", "1.27", "2.0", "1", "go1.22", "1.023", "1.24.01", "1.24.18446744073709551616"},
	} {
		for _, v := range versions {
			result := request(t, "target.version", wire.Object{"version": v})
			if result["version"] != v || result["supported"] != want {
				t.Error(result)
			}
		}
	}
	for _, raw := range []wire.Object{{}, {"version": ""}, {"version": 2021}, {"version": "1.24", "extra": true}} {
		if _, err := Handle(wire.Object{"request_id": "x", "operation": "target.version", "input": raw}); err == nil {
			t.Errorf("accepted %v", raw)
		}
	}
}

func TestPortableDeclarations(t *testing.T) {
	fixture := readObject(t, "../test/portable-contract.json")
	for key, want := range map[string]string{
		"valid":   `{"facts":{"fixture":{"public-declaration":{"declarations":[{"kind":"function","name":"Health","path":"service.go"}]}}},"state":"complete"}`,
		"invalid": `{"facts":{"fixture":{"public-declaration":{"declarations":[]}}},"state":"complete"}`,
	} {
		input := wire.Object{"files": []any{wire.Object{"path": fixture["path"], "content": fixture[key]}},
			"rules": []any{wire.Object{"id": "fixture", "rules": fixture["rules"]}}}
		data, err := wire.Encode(request(t, "check", input))
		if err != nil || string(data) != want {
			t.Errorf("%s returned %s (%v)", key, data, err)
		}
	}
}

func TestCaptureAndPartialResults(t *testing.T) {
	const content = "package api\ntype Response struct {}\ntype Other struct {}\n"
	const query = `((type_spec name: (type_identifier) @boundary) (#eq? @boundary "Response"))`
	binding := wire.Object{"response": query}
	rules := wire.Object{"requires": []any{matches}, "bindings": wire.Object{"lekalo-go.queries/v1": binding},
		"checks": []any{wire.Object{"id": "response"}}}
	file := wire.Object{"path": "model.go", "content": content}
	pkg := wire.Object{"id": "wire", "rules": rules}
	input := wire.Object{"files": []any{wire.Object{"path": "notes.md", "content": "("}, file}, "rules": []any{pkg}}
	data, err := wire.Encode(request(t, "check", input))
	want := `{"facts":{"wire":{"response":{"matches":[{"kind":"boundary","name":"Response","path":"model.go"}]}}},"state":"complete"}`
	if err != nil || string(data) != want {
		t.Fatalf("%s (%v)", data, err)
	}
	partial := func() {
		t.Helper()
		result := request(t, "check", input)
		if !reflect.DeepEqual(result, wire.Object{"state": "partial", "facts": wire.Object{}}) {
			t.Error("expected partial evidence without facts")
		}
	}
	file["content"] = "package api\ntype Response struct {"
	partial()
	file["content"] = content
	binding["response"] = "(not_a_go_node)"
	partial()
	binding["response"] = query
	input["rules"] = []any{pkg, pkg}
	partial()
	input["rules"] = []any{pkg}
	rules["checks"] = []any{wire.Object{"id": "response"}, wire.Object{"id": "response"}}
	partial()
	rules["checks"] = []any{wire.Object{"id": "response"}}
	file["content"] = "package api\n" + strings.Repeat("func Example(){}\n", maxCaptures+1)
	partial()
}

func TestSharedBudgetIncludesEscapedBytes(t *testing.T) {
	rows := []capture{{Path: "path", Kind: "name", Name: "Café\n\""}}
	fact := wire.Object{"matches": rows}
	data, err := wire.Encode(fact)
	if err != nil {
		t.Fatal(err)
	}
	remaining := 2*len(data) - 1
	if !withinBudget(fact, rows, &remaining) || remaining != len(data)-1 || withinBudget(fact, rows, &remaining) {
		t.Fatal("incorrect fact budget")
	}
}

func TestTypeAliasesAreDeclarations(t *testing.T) {
	input := wire.Object{
		"files": []any{wire.Object{"path": "types.go", "content": "package api\ntype (\n UserID int\n CustomerID = UserID\n)\n"}},
		"rules": []any{wire.Object{"id": "p", "rules": wire.Object{"requires": []any{declarations}, "checks": []any{wire.Object{"id": "types"}}}}},
	}
	data, err := wire.Encode(request(t, "check", input))
	want := `{"facts":{"p":{"types":{"declarations":[{"kind":"type","name":"UserID","path":"types.go"},{"kind":"type","name":"CustomerID","path":"types.go"}]}}},"state":"complete"}`
	if err != nil || string(data) != want {
		t.Fatalf("%s (%v)", data, err)
	}
}
