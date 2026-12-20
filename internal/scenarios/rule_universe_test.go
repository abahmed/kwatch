package scenarios

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

const explainDir = "../rootcause/explain"

// ruleUniverse lists every rule the engine can name: the propagation
// table, the self row, and the rows built beside it (virtual rows) whose
// names are written in the source as a literal or a Rule constant. A row
// whose name is computed at run time is found only when it fires.
func ruleUniverse(t testing.TB) []string {
	t.Helper()
	names := map[string]bool{explain.RuleSelf: true}
	for _, row := range explain.Table() {
		names[row.Name] = true
	}
	files, err := filepath.Glob(filepath.Join(explainDir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	consts := map[string]string{}
	var parsed []*ast.File
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, file)
		ruleConsts(file, consts)
	}
	for _, value := range consts {
		names[value] = true
	}
	for _, file := range parsed {
		rowNames(file, consts, names)
	}
	return sortedNames(names)
}

// ruleConsts collects the string constants named Rule*.
func ruleConsts(file *ast.File, into map[string]string) {
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok || len(spec.Values) != len(spec.Names) {
			return true
		}
		for i, name := range spec.Names {
			if lit, ok := spec.Values[i].(*ast.BasicLit); ok &&
				strings.HasPrefix(name.Name, "Rule") {
				into[name.Name], _ = strconv.Unquote(lit.Value)
			}
		}
		return true
	})
}

// rowNames adds the name of each Row literal in the file: a composite
// literal with a Name and a Cause or Link key.
func rowNames(file *ast.File, consts map[string]string, into map[string]bool) {
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		keys := map[string]ast.Expr{}
		for _, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if key, ok := kv.Key.(*ast.Ident); ok {
					keys[key.Name] = kv.Value
				}
			}
		}
		_, cause := keys["Cause"]
		_, link := keys["Link"]
		if name := literalName(keys["Name"], consts); name != "" &&
			(cause || link) {
			into[name] = true
		}
		return true
	})
}

// literalName reads a string literal or a Rule constant; "" otherwise.
func literalName(expr ast.Expr, consts map[string]string) string {
	switch v := expr.(type) {
	case *ast.BasicLit:
		s, _ := strconv.Unquote(v.Value)
		return s
	case *ast.Ident:
		return consts[v.Name]
	}
	return ""
}

// reasonUniverse lists every detector reason that maps to a failure
// mode. Reasons without a mode are not in the reason tables' mode index
// and are not listed.
func reasonUniverse() []string {
	names := map[string]bool{}
	for _, entry := range detection.Modes() {
		for _, reason := range entry.Reasons {
			names[reason] = true
		}
	}
	return sortedNames(names)
}

func sortedNames(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
