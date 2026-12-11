//go:build unix

package character

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLoad_ReferencedFifo_ReturnsErrorInsteadOfBlocking(t *testing.T) {
	defPath := writeFixtureCharacter(t)
	if err := syscall.Mkfifo(filepath.Join(filepath.Dir(defPath), "pipe.cns"), 0o644); err != nil {
		t.Skipf("cannot create a FIFO: %v", err)
	}
	setDefLine(t, defPath, "cns = char.cns", "cns = pipe.cns")

	done := make(chan error, 1)
	go func() {
		_, err := Load(defPath)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Errorf("expected a not-a-regular-file error, got: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Load blocked on a FIFO")
	}
}

func TestLoad_ReferenceEscapingToDevZero_ReturnsErrorInsteadOfReadingForever(t *testing.T) {
	defPath := writeFixtureCharacter(t)
	setDefLine(t, defPath, "cns = char.cns", "cns = ../../../../../../../../../../dev/zero")

	done := make(chan error, 1)
	go func() {
		_, err := Load(defPath)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "leaves its folder") {
			t.Errorf("expected a leaves-its-folder error, got: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Load kept reading /dev/zero")
	}
}
