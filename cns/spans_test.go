package cns

import (
	"reflect"
	"strings"
	"testing"
)

func spansOf(t *testing.T, src string) []Span {
	t.Helper()
	spans, err := StateSpans([]byte(src))
	if err != nil {
		t.Fatalf("StateSpans: %v", err)
	}
	return spans
}

// The blank and comment-only lines just above a header, up to the first line with text, belong to the state it heads.
func TestStateSpans_EachStateRunsFromItsLeadingCommentsToTheLineBeforeTheNextOnes(t *testing.T) {
	src := "text before\n; banner\n\n; first\n[Statedef 0]\ntype = S\n\n[State 0, a]\ntype = Null\ntrigger1 = 1\n\n;second\n[Statedef 0]\n[State 0, b]\ntype = Null\ntrigger1 = 1"
	want := []Span{
		{Kind: SpanPreamble, StartLine: 1, EndLine: 1},
		{Kind: SpanState, Number: 0, Index: 0, HeaderLine: 5, StartLine: 2, EndLine: 10, Controllers: []ControllerSpan{{Index: 0, HeaderLine: 8, StartLine: 7, EndLine: 10}}},
		{Kind: SpanState, Number: 0, Index: 1, HeaderLine: 13, StartLine: 11, EndLine: 16, Controllers: []ControllerSpan{{Index: 0, HeaderLine: 14, StartLine: 14, EndLine: 16}}},
	}
	got := spansOf(t, src)
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("span %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestStateSpans_BomIsNotALineAndCRLFAndLoneCREndLines(t *testing.T) {
	for name, src := range map[string]string{
		"bom":  "\xEF\xBB\xBF[Statedef 5]\n[State 5, a]\ntype = Null\n",
		"crlf": "[Statedef 5]\r\n[State 5, a]\r\ntype = Null\r\n",
		"cr":   "[Statedef 5]\r[State 5, a]\rtype = Null\r",
	} {
		got := spansOf(t, src)
		if len(got) != 1 || got[0].Number != 5 || got[0].HeaderLine != 1 || got[0].StartLine != 1 || got[0].EndLine != 3 {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

func TestStateSpans_OtherBlocksAreSpansToo_AndAFileWithNoStateIsAPreamble(t *testing.T) {
	got := spansOf(t, "[Command]\nname = \"a\"\n\n[Statedef -1]\n")
	if len(got) != 2 || got[0].Kind != SpanOther || got[0].EndLine != 2 || got[1].Kind != SpanState || got[1].Number != -1 || got[1].StartLine != 3 {
		t.Errorf("got %+v", got)
	}
	got = spansOf(t, "; only a comment\n")
	if len(got) != 1 || got[0].Kind != SpanPreamble || got[0].EndLine != 1 {
		t.Errorf("got %+v", got)
	}
	if got := spansOf(t, ""); len(got) != 0 {
		t.Errorf("empty file: %+v", got)
	}
}

func TestStateSpans_SpansCoverEveryLineOnceInOrder(t *testing.T) {
	src := "x\n; c\n[Statedef 1]\na = 1\n[State 1, z]\n[Foo]\nk=v\n\n; c2\n[Statedef 2]\n"
	got := spansOf(t, src)
	next := 1
	for _, s := range got {
		if s.StartLine != next {
			t.Fatalf("hole or overlap at %+v, expected start %d (all: %+v)", s, next, got)
		}
		next = s.EndLine + 1
	}
	if lines := len(strings.Split(strings.TrimSuffix(src, "\n"), "\n")); next-1 != lines {
		t.Errorf("spans end at %d, file has %d lines", next-1, lines)
	}
}

func TestStateSpans_ControllersHaveTheirLines_AndOtherBlocksTheirSection(t *testing.T) {
	src := "[Command]\nname = \"a\"\n\n[Command]\nname = \"b\"\n[Statedef -1]\n; first\n[State -1, x]\ntype = Null\ntrigger1 = 1\n\n[State -1, y]\ntype = Null\ntrigger1 = 1\n[Defaults]\n"
	got := spansOf(t, src)
	if len(got) != 4 {
		t.Fatalf("got %+v", got)
	}
	if got[0].Section != "command" || got[0].SectionIndex != 0 || got[1].Section != "command" || got[1].SectionIndex != 1 || got[3].Section != "defaults" {
		t.Errorf("sections: %+v", got)
	}
	state := got[2]
	if state.Kind != SpanState || len(state.Controllers) != 2 {
		t.Fatalf("state = %+v", state)
	}
	want := []ControllerSpan{{Index: 0, HeaderLine: 8, StartLine: 7, EndLine: 10}, {Index: 1, HeaderLine: 12, StartLine: 11, EndLine: 14}}
	for i := range want {
		if state.Controllers[i] != want[i] {
			t.Errorf("controller %d = %+v, want %+v", i, state.Controllers[i], want[i])
		}
	}
}
