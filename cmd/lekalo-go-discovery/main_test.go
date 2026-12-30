package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/ichinya/lekalo-go/internal/wire"
)

func TestModuleDeclarationIsData(t *testing.T) {
	name, ok := modulePath("// module fake\nmodule example.com/team/service\nreplace x => ./local\n")
	if !ok || name != "example.com/team/service" {
		t.Fatal(name)
	}
	if _, ok := modulePath("// module fake"); ok {
		t.Fatal("recognized commented out module")
	}
}

func TestWorkspaceOrderAndLimit(t *testing.T) {
	text := "go 1.23\nuse (\r\n ./api // comment\n ./web\n ../sibling\n)\nreplace example.com/other => ./ignored\n"
	for i, want := range [][]string{{}, {"api"}, {"api", "web"}, {"api", "web", "../sibling"}} {
		if got := workMembers(text, i); !slices.Equal(got, want) {
			t.Errorf("limit %d got %v", i, got)
		}
	}
	if len(workMembers("// use (\n./outside", 64)) != 0 || len(workMembers("use (\n"+strings.Repeat("./a\n", 80)+")\n", 64)) != 64 {
		t.Fatal("workspace limit")
	}
}

func TestInspect(t *testing.T) {
	rows, err := inspect([]any{
		wire.Object{"path": "go.work", "content": "use (\n ./api\n)\n"},
		wire.Object{"path": "api/go.mod", "content": "module example.org/service"},
		wire.Object{"path": "go.mod"},
		wire.Object{"path": "ignore"},
	})
	if err != nil {
		t.Fatal(err)
	}
	modules := rows["modules"].([]wire.Object)
	gates := rows["gates"].([]wire.Object)
	if len(modules) != 2 || modules[0]["path"] != "api" || modules[0]["name"] != "service" || modules[1]["name"] != nil || modules[1]["path"] != "." {
		t.Fatal(modules)
	}
	if len(gates) != 4 || gates[0]["command"] != "go build ./..." || gates[1]["command"] != "go test ./..." {
		t.Fatal(gates)
	}
	if len(rows["hints"].([]wire.Object)) != 2 || len(rows["names"].([]wire.Object)) != 1 || len(rows["workspaces"].([]wire.Object)) != 1 {
		t.Fatal(rows)
	}
}

func TestEnvelopeAndFileLimits(t *testing.T) {
	req := wire.Object{"request_id": "sha256:" + strings.Repeat("1", 64), "operation": "discovery.describe"}
	if _, err := discover(req); err != nil {
		t.Fatal(err)
	}
	req["operation"] = "discovery.inspect"
	for _, files := range []any{nil, []any{wire.Object{}}, make([]any, 10001)} {
		req["input"] = wire.Object{"schema": schema, "files": files}
		if _, err := discover(req); err == nil {
			t.Fatal("accepted invalid files")
		}
	}
	req["operation"] = "describe"
	req["request_id"] = "x"
	if _, err := discover(req); err == nil {
		t.Fatal("accepted invalid id")
	}
}

func TestInspectParsesGoDirectives(t *testing.T) {
	rows, err := inspect([]any{
		wire.Object{"path": "api/go.mod", "content": "module\t\"example.com/team/api\" // public API\n"},
		wire.Object{"path": "go.work", "content": "go 1.23\nuse ./api // primary\nuse (\n \"./web app\"\n)\nuse ./worker\n"},
		wire.Object{"path": "bad/go.work", "content": "use (\n ./missing\n"},
	})
	if err != nil {
		t.Fatal(err)
	}
	names := rows["names"].([]wire.Object)
	if len(names) != 1 || names[0]["name"] != "api" {
		t.Fatal(names)
	}
	workspaces := rows["workspaces"].([]wire.Object)
	if len(workspaces) != 1 || !slices.Equal(workspaces[0]["members"].([]string), []string{"api", "web app", "worker"}) {
		t.Fatal(workspaces)
	}
}
