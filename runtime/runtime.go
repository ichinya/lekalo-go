// Package runtime evaluates Go syntax queries on the source bytes supplied by the host.
package runtime

import (
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/ichinya/lekalo-go/internal/wire"
	sitter "github.com/tree-sitter/go-tree-sitter"
	grammar "github.com/tree-sitter/tree-sitter-go/bindings/go"
)

const (
	declarations = "source.declarations/v1"
	matches      = "source.matches/v1"
	maxCaptures  = 10_000
	maxFactBytes = 7 << 20
)

//go:embed grammar.json
var grammarJSON []byte

type config struct {
	ID       string                    `json:"id"`
	Version  string                    `json:"version"`
	Bindings []string                  `json:"binding_apis"`
	Versions struct{ Min, Max string } `json:"target_versions"`
	Grammars []struct {
		Extensions   []string `json:"extensions"`
		Declarations string   `json:"declarations"`
	} `json:"grammars"`
}

var invalid = errors.New("invalid request")

func Handle(req wire.Object) (any, error) {
	var cfg config
	if err := json.Unmarshal(grammarJSON, &cfg); err != nil || len(cfg.Grammars) != 1 || len(cfg.Bindings) != 1 || len(cfg.Grammars[0].Extensions) == 0 {
		return nil, invalid
	}
	if _, ok := req["request_id"].(string); !ok {
		return nil, invalid
	}
	raw, ok := req["input"]
	if !ok {
		return nil, invalid
	}
	input, _ := raw.(wire.Object)
	switch req["operation"] {
	case "describe":
		return wire.Object{
			"id": cfg.ID, "version": cfg.Version,
			"rules_api":    []string{"lekalo/contract-rules/v1"},
			"binding_apis": cfg.Bindings,
			"capabilities": []string{declarations, matches},
			"operations":   []string{"check", "target.version"},
		}, nil
	case "target.version":
		version, _ := input["version"].(string)
		if len(input) != 1 || version == "" {
			return nil, invalid
		}
		return wire.Object{"version": version, "supported": supports(version, cfg.Versions.Min, cfg.Versions.Max)}, nil
	case "check":
		facts, ok := check(input, &cfg)
		if !ok {
			return wire.Object{"state": "partial", "facts": wire.Object{}}, nil
		}
		return wire.Object{"state": "complete", "facts": facts}, nil
	}
	return nil, invalid
}

// Go targets require major.minor, optionally followed by a numeric patch.
// Both bounds in grammar.json are inclusive minor versions.
func supports(version, minVersion, maxVersion string) bool {
	v, lo, hi := minor(version), minor(minVersion), minor(maxVersion)
	return v != nil && lo != nil && hi != nil && slices.Compare(v, lo) >= 0 && slices.Compare(v, hi) <= 0
}

func minor(version string) []uint64 {
	parts := strings.SplitN(version, ".", 4)
	if len(parts) < 2 || len(parts) > 3 {
		return nil
	}
	var numbers [3]uint64
	for i, part := range parts {
		if len(part) > 1 && part[0] == '0' {
			return nil
		}
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return nil
		}
		numbers[i] = n
	}
	return numbers[:2]
}

type source struct {
	path    string
	content string
	text    []byte
	tree    *sitter.Tree
}

type capture struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Path string `json:"path"`
}

func captures(lang *sitter.Language, pattern string, files []source) ([]capture, bool) {
	q, err := sitter.NewQuery(lang, pattern)
	if err != nil {
		return nil, false
	}
	defer q.Close()
	names := q.CaptureNames()
	cursor := sitter.NewQueryCursor()
	defer cursor.Close()
	cursor.SetMatchLimit(maxCaptures)
	rows := []capture{}
	for _, f := range files {
		iter := cursor.Captures(q, f.tree.RootNode(), f.text)
		for {
			match, index := iter.Next()
			if match == nil {
				break
			}
			if len(rows) >= maxCaptures {
				return nil, false
			}
			c := match.Captures[index]
			rows = append(rows, capture{Kind: names[c.Index], Name: f.content[c.Node.StartByte():c.Node.EndByte()], Path: f.path})
		}
		if cursor.DidExceedMatchLimit() {
			return nil, false
		}
	}
	return rows, true
}

func check(input wire.Object, cfg *config) (wire.Object, bool) {
	files, ok := input["files"].([]any)
	packages, valid := input["rules"].([]any)
	if !ok || !valid {
		return nil, false
	}
	lang := sitter.NewLanguage(grammar.Language())
	parser := sitter.NewParser()
	defer parser.Close()
	if parser.SetLanguage(lang) != nil {
		return nil, false
	}
	var sources []source
	defer func() {
		for _, f := range sources {
			f.tree.Close()
		}
	}()
	for _, raw := range files {
		file, _ := raw.(wire.Object)
		path, p := file["path"].(string)
		content, c := file["content"].(string)
		if !p || !c {
			return nil, false
		}
		if !slices.ContainsFunc(cfg.Grammars[0].Extensions, func(ext string) bool { return strings.HasSuffix(path, ext) }) {
			continue
		}
		text := []byte(content)
		tree := parser.Parse(text, nil)
		if tree == nil {
			return nil, false
		}
		sources = append(sources, source{path, content, text, tree})
		if tree.RootNode().HasError() {
			return nil, false
		}
	}
	decls, ok := captures(lang, cfg.Grammars[0].Declarations, sources)
	if !ok {
		return nil, false
	}
	facts := wire.Object{}
	remaining := maxFactBytes
	for _, raw := range packages {
		pkg, _ := raw.(wire.Object)
		id, ok := pkg["id"].(string)
		if !ok || facts[id] != nil {
			return nil, false
		}
		rules, _ := pkg["rules"].(wire.Object)
		requires, r := rules["requires"].([]any)
		checks, c := rules["checks"].([]any)
		if !r || !c {
			return nil, false
		}
		hasMatches := false
		for _, capability := range requires {
			s, ok := capability.(string)
			if !ok {
				return nil, false
			}
			if s == matches {
				hasMatches = true
			}
		}
		bindings, _ := rules["bindings"].(wire.Object)
		queries, _ := bindings[cfg.Bindings[0]].(wire.Object)
		values := wire.Object{}
		for _, item := range checks {
			check, _ := item.(wire.Object)
			name, ok := check["id"].(string)
			if !ok || values[name] != nil {
				return nil, false
			}
			key, rows := "declarations", decls
			if binding, found := queries[name]; found && hasMatches {
				query, valid := binding.(string)
				if !valid {
					return nil, false
				}
				key = "matches"
				rows, ok = captures(lang, query, sources)
				if !ok {
					return nil, false
				}
			} else if len(requires) != 1 || requires[0] != declarations {
				return nil, false
			}
			fact := wire.Object{key: rows}
			if !withinBudget(fact, rows, &remaining) {
				return nil, false
			}
			values[name] = fact
		}
		facts[id] = values
	}
	return facts, true
}

// Reject oversized repeated paths or overlapping captures before materializing
// their JSON. The shared budget then accounts for punctuation and escaping.
func withinBudget(fact wire.Object, rows []capture, remaining *int) bool {
	minimum := 0
	for _, row := range rows {
		minimum += len(row.Name) + len(row.Path) + len(row.Kind)
		if minimum > *remaining {
			return false
		}
	}
	data, err := wire.Encode(fact)
	if err != nil || len(data) > *remaining {
		return false
	}
	*remaining -= len(data)
	return true
}
