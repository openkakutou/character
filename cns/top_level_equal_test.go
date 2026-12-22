package cns

import (
	"bytes"
	"strings"
	"testing"
)

// Line 3113 of Zenia Valov's -2.cns (ikemen-quick-versus).
const varExpressionLine = "var(42+(var(42)>=1)+(var(43)>=1))=(enemynear,stateno)"

func parseOneController(t *testing.T, lines string) Controller {
	t.Helper()
	states, err := Parse(strings.NewReader("[Statedef 0]\n[State 0, x]\ntype = VarSet\ntrigger1 = 1\n" + lines))
	if err != nil {
		t.Fatal(err)
	}
	return states[0].Controllers[0]
}

func TestParseSplitsAVarAssignmentAtTheEqualOutsideParentheses(t *testing.T) {
	ctrl := parseOneController(t, varExpressionLine+"\n")
	want := map[string]string{"var(42+(var(42)>=1)+(var(43)>=1))": "(enemynear,stateno)"}
	if len(ctrl.Parameters) != 1 || ctrl.Parameters["var(42+(var(42)>=1)+(var(43)>=1))"] != want["var(42+(var(42)>=1)+(var(43)>=1))"] {
		t.Errorf("Parameters = %q; want %q", ctrl.Parameters, want)
	}
}

func TestParseKeepsTheValueOfAPlainLineWithAComparison(t *testing.T) {
	ctrl := parseOneController(t, "value = a >= b\nvar(1) = var(2)>=3\n")
	if ctrl.Parameters["value"] != "a >= b" || ctrl.Parameters["var(1)"] != "var(2)>=3" {
		t.Errorf("Parameters = %q; want value=\"a >= b\" and var(1)=\"var(2)>=3\"", ctrl.Parameters)
	}
}

func TestParseSplitsAKeyWithSpacesAndUppercaseAroundTheEqual(t *testing.T) {
	ctrl := parseOneController(t, "  VAR( 1 + (2>=1) )  =  5  ; note\n")
	if ctrl.Parameters["var( 1 + (2>=1) )"] != "5" || len(ctrl.Parameters) != 1 {
		t.Errorf("Parameters = %q; want var( 1 + (2>=1) )=5", ctrl.Parameters)
	}
}

func TestParseKeepsTheFirstEqualForALineWithNoEqualOutsideParentheses(t *testing.T) {
	// A continuation line of a multi-line expression: Ikemen GO gives it no
	// name and skips it; the library keeps splitting at the first '='.
	ctrl := parseOneController(t, "ifelse(anim=300021,(animelemno(0)),1)\n")
	if ctrl.Parameters["ifelse(anim"] != "300021,(animelemno(0)),1)" {
		t.Errorf("Parameters = %q; want the line split at its first '='", ctrl.Parameters)
	}
}

func TestParseReadsATriggerWithAComparisonAfterTheKey(t *testing.T) {
	ctrl := parseOneController(t, "trigger2 = var(1)>=2\n")
	if len(ctrl.TriggerGroups) != 2 || ctrl.TriggerGroups[1][0] != "var(1)>=2" {
		t.Errorf("TriggerGroups = %q; want trigger2 = var(1)>=2", ctrl.TriggerGroups)
	}
}

func TestSerializeEditedPatchesTheValueOfAVarAssignmentWithAnExpressionIndex(t *testing.T) {
	src := "[Statedef 0]\n[State 0, x]\ntype = VarSet\ntrigger1 = 1\n" + varExpressionLine + " ; keep\n"
	doc, err := ParseDocument(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	edited := doc.StateDefs
	edited[0].Controllers[0].Parameters = map[string]string{"var(42+(var(42)>=1)+(var(43)>=1))": "7"}
	var out bytes.Buffer
	if err := doc.SerializeEdited(&out, edited); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(src, "(enemynear,stateno)", "7", 1)
	if out.String() != want {
		t.Errorf("SerializeEdited = %q; want %q", out.String(), want)
	}
}

func TestParseSkipsALineWhoseFirstEqualOutsideParenthesesIsAtItsStart(t *testing.T) {
	ctrl := parseOneController(t, "=x=y\n")
	if len(ctrl.Parameters) != 0 {
		t.Errorf("Parameters = %q; want none", ctrl.Parameters)
	}
}
