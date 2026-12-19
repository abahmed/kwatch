package scenarios

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"testing"
)

func TestRowNamesReadLiteralsAndConstantsOfRowLiterals(t *testing.T) {
	t.Parallel()
	src := `package p
const RuleA = "a-row"
var rows = []Row{
	{Name: RuleA, Cause: Side{}},
	{Name: "literal-row", Link: LinkOwns},
	{Name: "not-a-row"},
	{Name: dynamic, Link: LinkOwns},
}`
	file, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	consts := map[string]string{}
	ruleConsts(file, consts)
	got := map[string]bool{}
	rowNames(file, consts, got)
	want := []string{"a-row", "literal-row"}
	if names := sortedNames(got); !slices.Equal(names, want) {
		t.Errorf("row names = %v, want %v", names, want)
	}
	if consts["RuleA"] != "a-row" {
		t.Errorf("consts = %v", consts)
	}
	if literalName(&ast.CallExpr{}, consts) != "" {
		t.Error("a computed name must read as empty")
	}
}

func TestRuleAndReasonUniversesAreNotEmpty(t *testing.T) {
	t.Parallel()
	rules := ruleUniverse(t)
	if len(rules) < 50 || !slices.Contains(rules, "self") ||
		!slices.Contains(rules, "policy-restricts") {
		t.Errorf("rule universe = %v: want the table, self and the "+
			"virtual rows", rules)
	}
	if reasons := reasonUniverse(); len(reasons) < 100 {
		t.Errorf("reason universe has %d reasons", len(reasons))
	}
}
