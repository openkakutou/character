package guard

import (
	"errors"
	"strings"
	"testing"
)

func failure(err error) any { return map[string]any{"error": err.Error()} }

func TestRecover_PanicBecomesFailureNamingCallAndValue(t *testing.T) {
	got := Recover("saveDef", failure, func() any { panic("boom") })

	obj, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("got %T, want the failure shape", got)
	}
	msg, _ := obj["error"].(string)
	if !strings.Contains(msg, "OpenKakutouCharacter.saveDef") || !strings.Contains(msg, "boom") {
		t.Errorf("error = %q, want it to name the call and the panic value", msg)
	}
}

func TestRecover_ErrorPanicValueIsKept(t *testing.T) {
	got := Recover("load", failure, func() any { panic(errors.New("index out of range")) })

	msg, _ := got.(map[string]any)["error"].(string)
	if !strings.Contains(msg, "index out of range") {
		t.Errorf("error = %q, want the panic error text", msg)
	}
}

func TestRecover_NormalResultIsReturnedUnchanged(t *testing.T) {
	want := map[string]any{"character": "{}", "error": nil}
	got := Recover("load", failure, func() any { return want })

	obj, ok := got.(map[string]any)
	if !ok || obj["character"] != "{}" || obj["error"] != nil {
		t.Errorf("got %v, want %v", got, want)
	}
}
