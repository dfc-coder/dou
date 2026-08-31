//go:build linux

package runtime

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestIgnoredReadKeepsHealthyRunAlive(t *testing.T) {
	fifo, control := newTestFIFO(t)

	released := make(chan error, 1)
	go func() {
		time.Sleep(30 * time.Millisecond)
		_, err := control.Write([]byte("done"))
		closeErr := control.Close()
		if err == nil {
			err = closeErr
		}
		released <- err
	}()

	r := newTestRuntime(t, &bytes.Buffer{})
	started := time.Now()
	if err := r.Run(singleModule("main.ts", fmt.Sprintf(`dou.fs.readText(%q)`, fifo))); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if elapsed := time.Since(started); elapsed < 20*time.Millisecond {
		t.Fatalf("Run returned after %v, want ignored read to keep runtime alive", elapsed)
	}
	if err := <-released; err != nil {
		t.Fatalf("release FIFO error = %v", err)
	}
	if r.loop.refs != 0 {
		t.Fatalf("refs = %d, want 0", r.loop.refs)
	}
}

func TestFatalRunDoesNotWaitForBlockedFilesystemReadOrLeakCompletion(t *testing.T) {
	fifo, control := newTestFIFO(t)

	release := make(chan struct{})
	released := make(chan error, 1)
	go func() {
		select {
		case <-release:
		case <-time.After(time.Second):
		}
		_, err := control.Write([]byte("late"))
		closeErr := control.Close()
		if err == nil {
			err = closeErr
		}
		released <- err
	}()

	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	started := time.Now()
	err := r.Run(singleModule("first.ts", fmt.Sprintf(`dou.fs.readText(%q); throw new Error("boom")`, fifo)))
	elapsed := time.Since(started)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Run() error = %v, want boom", err)
	}
	if elapsed >= 500*time.Millisecond {
		t.Fatalf("fatal Run took %v, want return without waiting for blocked read", elapsed)
	}
	if r.loop.refs != 0 {
		t.Fatalf("refs = %d after failed run, want 0", r.loop.refs)
	}

	go func() {
		time.Sleep(20 * time.Millisecond)
		close(release)
	}()
	if err := r.Run(singleModule("second.ts", `dou.sleep(50).then(() => console.log("second"))`)); err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	if err := <-released; err != nil {
		t.Fatalf("release FIFO error = %v", err)
	}
	if got := stdout.String(); got != "second\n" {
		t.Fatalf("stdout = %q, want only second run output", got)
	}
	if r.loop.refs != 0 {
		t.Fatalf("refs = %d after second run, want 0", r.loop.refs)
	}
}

func newTestFIFO(t *testing.T) (string, *os.File) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "blocked.fifo")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("Mkfifo() error = %v", err)
	}
	control, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("OpenFile(FIFO) error = %v", err)
	}
	t.Cleanup(func() { _ = control.Close() })
	return path, control
}
