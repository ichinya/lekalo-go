// Discovery only inspects the supplied manifests. The host owns filesystem access.
package main

import (
	"errors"
	"strings"

	"github.com/ichinya/lekalo-go/internal/wire"
)

const schema = "lekalo/discovery/v1"

func main() { wire.Run(discover, 1) }

func discover(req wire.Object) (any, error) {
	id, _ := req["request_id"].(string)
	if len(id) != 71 || !strings.HasPrefix(id, "sha256:") {
		return nil, errors.New("request envelope")
	}
	switch req["operation"] {
	case "describe":
		return wire.Object{"id": "lekalo-go-discovery", "version": "0.1.0", "rules_api": []string{}, "capabilities": []string{"discovery/v1"}, "operations": []string{"discovery.describe", "discovery.inspect"}}, nil
	case "discovery.describe":
		files := []string{"go.mod", "go.work"}
		return wire.Object{"schema": schema, "files": files, "reads": files}, nil
	case "discovery.inspect":
		input, _ := req["input"].(wire.Object)
		files, ok := input["files"].([]any)
		if input["schema"] != schema || !ok || len(files) > 10000 {
			return nil, errors.New("invalid discovery input")
		}
		return inspect(files)
	default:
		return nil, errors.New("unsupported operation")
	}
}

func inspect(files []any) (wire.Object, error) {
	out := wire.Object{"schema": schema}
	for _, key := range []string{"manifests", "managers", "hints", "workspaces", "tools", "gates", "modules", "names", "refused"} {
		out[key] = []wire.Object{}
	}
	add := func(key string, value wire.Object) { out[key] = append(out[key].([]wire.Object), value) }
	for _, item := range files {
		file, _ := item.(wire.Object)
		path, ok := file["path"].(string)
		if !ok {
			return nil, errors.New("missing file path")
		}
		content, _ := file["content"].(string)
		dir, name := ".", path
		if i := strings.LastIndexByte(path, '/'); i >= 0 {
			dir, name = path[:i], path[i+1:]
		}
		switch name {
		case "go.mod":
			add("manifests", wire.Object{"path": path, "detail": "go"})
			add("hints", wire.Object{"label": "go", "kind": "language", "path": path, "field": nil, "confidence": "high"})
			for _, gate := range []string{"build", "test"} {
				add("gates", wire.Object{"gate": gate, "command": "go " + gate + " ./...", "source": "derived", "evidence": path, "confidence": "medium"})
			}
			module := wire.Object{"path": dir, "manifest": path, "name": nil, "standalone": false, "priority": 30}
			if full, found := modulePath(content); found {
				short := full[strings.LastIndexByte(full, '/')+1:]
				module["name"] = short
				add("names", wire.Object{"path": path, "name": short, "source": "go.mod#module", "priority": 40})
			}
			add("modules", module)
		case "go.work":
			add("workspaces", wire.Object{"path": dir, "ecosystem": "go", "members": workMembers(content, 64), "confidence": "high"})
		}
	}
	return out, nil
}

func modulePath(text string) (string, bool) {
	for text != "" {
		var line string
		line, text, _ = strings.Cut(text, "\n")
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(value), true
		}
	}
	return "", false
}

func workMembers(text string, limit int) []string {
	members := []string{}
	inside := false
	for text != "" && len(members) < limit {
		var line string
		line, text, _ = strings.Cut(text, "\n")
		line, _, _ = strings.Cut(line, "//")
		line = strings.TrimSpace(line)
		if line == "use (" {
			inside = true
			continue
		}
		if !inside || line == "" {
			continue
		}
		if line == ")" {
			break
		}
		members = append(members, strings.TrimPrefix(line, "./"))
	}
	return members
}
