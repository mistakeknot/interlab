package orchestration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// systemBin locates a standard POSIX utility without picking up user PATH wrappers
// that may fail when tests isolate PATH to a temp directory.
func systemBin(t *testing.T, name string) string {
	t.Helper()
	for _, dir := range []string{"/bin", "/usr/bin"} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	p, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s not found", name)
	}
	return p
}

// fakeBD installs an executable named bd that runs body, alone on PATH.
// Scripts should use POSIX /bin/sh builtins so they do not depend on external PATH tools.
func fakeBD(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "bd"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestBdAvailableNoPanic(t *testing.T) {
	// bdAvailable should never panic regardless of whether bd is installed.
	avail := bdAvailable()
	// Just log the result — we can't assert either way since bd may or may not be on PATH.
	t.Logf("bdAvailable() = %v", avail)
}

func TestBdUpdateClaimAbsent(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := bdUpdateClaim("bead-1"); err != nil {
		t.Fatalf("expected nil when bd is absent, got: %v", err)
	}
}

func TestBdUpdateClaimSuccess(t *testing.T) {
	// Verify exact invocation: `bd update <id> --claim` with no invented identity flags.
	fakeBD(t, `if [ "$#" -ne 3 ] || [ "$1" != "update" ] || [ "$2" != "bead-1" ] || [ "$3" != "--claim" ]; then
  echo "unexpected args: $*" >&2
  exit 2
fi
exit 0`)

	if err := bdUpdateClaim("bead-1"); err != nil {
		t.Fatalf("bdUpdateClaim: %v", err)
	}
}

func TestBdUpdateClaimRefusalSurfacesStderr(t *testing.T) {
	fakeBD(t, `echo "claim refused: bead-1 is already owned by another holder" >&2
exit 1`)

	err := bdUpdateClaim("bead-1")
	if err == nil {
		t.Fatal("expected error when bd refuses claim, got nil")
	}
	if !strings.Contains(err.Error(), "already owned by another holder") {
		t.Errorf("error should include bd stderr, got: %v", err)
	}
}

func TestBdUpdateClaimRefusalFallsBackToStdout(t *testing.T) {
	fakeBD(t, `echo "claim refused: claimant identity required"
exit 1`)

	err := bdUpdateClaim("bead-1")
	if err == nil {
		t.Fatal("expected error when bd refuses claim, got nil")
	}
	if !strings.Contains(err.Error(), "claimant identity required") {
		t.Errorf("error should include bd stdout when stderr is empty, got: %v", err)
	}
}

func TestBdUpdateClaimBoundsErrorLength(t *testing.T) {
	// Emit >10KB across multiple lines on stderr using pure shell builtins to
	// exercise both capture capping and single-line bounding.
	fakeBD(t, `chunk="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
printf 'refusal-prefix: first line\n' >&2
i=0
while [ "$i" -lt 200 ]; do
  printf '%s\n' "$chunk" >&2
  i=$((i + 1))
done
exit 1`)

	err := bdUpdateClaim("bead-1")
	if err == nil {
		t.Fatal("expected error when bd refuses claim, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "refusal-prefix: first line") {
		t.Errorf("bounded error should retain prefix, got: %q", msg)
	}
	if strings.Contains(msg, "\n") {
		t.Errorf("bounded error should be single-line, got: %q", msg)
	}
	if !strings.HasSuffix(msg, "...") {
		t.Errorf("bounded error should end with ellipsis, got: %q", msg)
	}
	if len(msg) > 600 {
		t.Errorf("error message too long (%d bytes); expected bounded output", len(msg))
	}
}

func TestBdUpdateClaimSucceedingDoesNotWaitOnLingeringChild(t *testing.T) {
	sleepPath := systemBin(t, "sleep")

	fakeBD(t, fmt.Sprintf(`"%s" 2 &
exit 0`, sleepPath))

	start := time.Now()
	err := bdUpdateClaim("bead-1")
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("expected nil on succeeding claim with lingering child, got: %v", err)
	}
	if elapsed >= 500*time.Millisecond {
		t.Errorf("bdUpdateClaim waited %v for lingering background child", elapsed)
	}
}

func TestBdUpdateClaimRefusingDoesNotWaitOnLingeringChild(t *testing.T) {
	sleepPath := systemBin(t, "sleep")

	fakeBD(t, fmt.Sprintf(`echo "claim refused: already owned by another holder" >&2
"%s" 2 &
exit 1`, sleepPath))

	start := time.Now()
	err := bdUpdateClaim("bead-1")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected error when bd refuses claim, got nil")
	}
	if !strings.Contains(err.Error(), "already owned by another holder") {
		t.Errorf("error should include bd stderr, got: %v", err)
	}
	if elapsed >= 500*time.Millisecond {
		t.Errorf("bdUpdateClaim waited %v for lingering background child", elapsed)
	}
}

func TestBdUpdateClaimRefusalSurvivesMissingTMPDIR(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing-tmpdir"))
	fakeBD(t, `echo "claim refused: claimant identity required" >&2
exit 1`)

	err := bdUpdateClaim("bead-1")
	if err == nil {
		t.Fatal("expected error when bd refuses claim, got nil")
	}
	if !strings.Contains(err.Error(), "claimant identity required") {
		t.Errorf("refusal message lost when TMPDIR is missing, got: %v", err)
	}
}

func TestBdUpdateClaimDescendantCannotWriteAfterReturn(t *testing.T) {
	sleepPath := systemBin(t, "sleep")
	tmpDir := t.TempDir()
	t.Setenv("TMPDIR", tmpDir)
	marker := filepath.Join(t.TempDir(), "write-status")

	// Descendant waits until after bdUpdateClaim has returned, then attempts to
	// write to its inherited stderr descriptor. With closed pipes (not unlinked
	// temp files), the write must fail with EPIPE so the descendant cannot grow
	// memory or disk after return.
	fakeBD(t, fmt.Sprintf(`echo "claim refused: already owned" >&2
(
  trap '' PIPE
  "%s" 0.3
  if printf 'post-return-write\n' >&2; then
    printf 'still-writable' > "%s"
  else
    printf 'closed' > "%s"
  fi
) &
exit 1`, sleepPath, marker, marker))

	start := time.Now()
	err := bdUpdateClaim("bead-1")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected error when bd refuses claim, got nil")
	}
	if !strings.Contains(err.Error(), "already owned") {
		t.Errorf("error should include bd refusal message, got: %v", err)
	}
	if elapsed >= 500*time.Millisecond {
		t.Errorf("bdUpdateClaim waited %v for lingering descendant", elapsed)
	}

	// Wait for the background subshell to record its write outcome.
	deadline := time.Now().Add(2 * time.Second)
	var status string
	for time.Now().Before(deadline) {
		data, readErr := os.ReadFile(marker)
		if readErr == nil && len(data) > 0 {
			status = string(data)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if status != "closed" {
		t.Errorf("descendant stderr after return = %q, want %q (inherited descriptor stayed writable)", status, "closed")
	}

	entries, readErr := os.ReadDir(tmpDir)
	if readErr != nil {
		t.Fatalf("ReadDir(tmpDir): %v", readErr)
	}
	if len(entries) != 0 {
		t.Errorf("expected no capture files in TMPDIR, found %d", len(entries))
	}
}

func TestLimitedBufferCapsMemory(t *testing.T) {
	b := &limitedBuffer{max: maxBdErrorCapture}
	chunk := make([]byte, 4096)
	for i := range chunk {
		chunk[i] = 'a'
	}
	for i := 0; i < 256; i++ { // 1 MiB total
		n, err := b.Write(chunk)
		if err != nil || n != len(chunk) {
			t.Fatalf("Write returned (%d, %v), want (%d, nil)", n, err, len(chunk))
		}
	}
	s, truncated := b.snapshot()
	if !truncated {
		t.Error("expected truncated=true after exceeding cap")
	}
	if len(s) != maxBdErrorCapture {
		t.Errorf("buffered length = %d, want %d", len(s), maxBdErrorCapture)
	}
}
