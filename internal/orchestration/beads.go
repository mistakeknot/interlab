package orchestration

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

const (
	maxBdErrorCapture = 8192
	maxBdErrorLen     = 512
)

// limitedBuffer captures up to max bytes written to it, discarding any excess
// without returning a write error so child processes do not hit broken pipes.
type limitedBuffer struct {
	buf       bytes.Buffer
	max       int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	rem := b.max - b.buf.Len()
	if rem > 0 {
		if len(p) > rem {
			b.buf.Write(p[:rem])
			b.truncated = true
		} else {
			b.buf.Write(p)
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

// formatBdError normalizes CLI error output into a single bounded line.
func formatBdError(s string, wasTruncated bool, maxRunes int) string {
	var parts []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			parts = append(parts, line)
		}
	}
	msg := strings.Join(parts, "; ")
	if msg == "" {
		return ""
	}
	if maxRunes <= 0 {
		return msg
	}
	runes := []rune(msg)
	if len(runes) > maxRunes {
		if maxRunes <= 3 {
			return string(runes[:maxRunes])
		}
		return string(runes[:maxRunes-3]) + "..."
	}
	if wasTruncated {
		if maxRunes <= 3 {
			return string(runes[:min(len(runes), maxRunes)])
		}
		if len(runes) > maxRunes-3 {
			return string(runes[:maxRunes-3]) + "..."
		}
		return msg + "..."
	}
	return msg
}

// BeadStatus holds metadata returned by bd show.
type BeadStatus struct {
	ID     string
	Title  string
	Status string
}

// bdAvailable returns true if the bd CLI is on PATH.
func bdAvailable() bool {
	_, err := exec.LookPath("bd")
	return err == nil
}

// bdCreate creates a bead and returns the ID parsed from output.
// Best-effort: returns ("", nil) if bd is not available.
func bdCreate(title, description, beadType string, priority int) (string, error) {
	if !bdAvailable() {
		return "", nil
	}

	args := []string{"create",
		fmt.Sprintf("--title=%s", title),
		fmt.Sprintf("--type=%s", beadType),
		fmt.Sprintf("--priority=%d", priority),
	}
	if description != "" {
		args = append(args, fmt.Sprintf("--description=%s", description))
	}

	out, err := exec.Command("bd", args...).Output()
	if err != nil {
		return "", fmt.Errorf("bd create: %w", err)
	}

	// Parse ID from output line like: "✓ Created issue: ID — title"
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "Created issue:") {
			parts := strings.SplitN(line, "Created issue:", 2)
			if len(parts) == 2 {
				rest := strings.TrimSpace(parts[1])
				// ID is before the em-dash
				if idx := strings.Index(rest, "—"); idx > 0 {
					return strings.TrimSpace(rest[:idx]), nil
				}
				// fallback: entire rest is the ID
				return rest, nil
			}
		}
	}

	return "", fmt.Errorf("bd create: could not parse ID from output: %s", string(out))
}

// bdDepAdd adds a dependency relationship (child depends on parent).
// Best-effort: returns nil if bd is not available.
func bdDepAdd(child, parent string) error {
	if !bdAvailable() {
		return nil
	}

	err := exec.Command("bd", "dep", "add", child, parent).Run()
	if err != nil {
		return fmt.Errorf("bd dep add: %w", err)
	}
	return nil
}

// bdSetState sets a key=value state on a bead. Best-effort: ignores errors.
func bdSetState(beadID, key, value string) error {
	if !bdAvailable() {
		return nil
	}

	// bd set-state <beadID> "key=value"
	cmd := exec.Command("bd", "set-state", beadID, fmt.Sprintf("%s=%s", key, value))
	cmd.Run() // best-effort: ignore errors
	return nil
}

// bdUpdateClaim claims a bead via `bd update <id> --claim`.
// Best-effort when bd is absent: returns nil if bd is not on PATH.
// When bd is installed and refuses or fails the claim, the returned error
// includes bd's error output (bounded in length).
func bdUpdateClaim(beadID string) error {
	if !bdAvailable() {
		return nil
	}

	cmd := exec.Command("bd", "update", beadID, "--claim")
	stderr := &limitedBuffer{max: maxBdErrorCapture}
	stdout := &limitedBuffer{max: maxBdErrorCapture}
	cmd.Stderr = stderr
	cmd.Stdout = stdout

	err := cmd.Run()
	if err != nil {
		msg := formatBdError(stderr.buf.String(), stderr.truncated, maxBdErrorLen)
		if msg == "" {
			msg = formatBdError(stdout.buf.String(), stdout.truncated, maxBdErrorLen)
		}
		if msg != "" {
			return fmt.Errorf("bd update --claim: %w: %s", err, msg)
		}
		return fmt.Errorf("bd update --claim: %w", err)
	}
	return nil
}

// bdClose closes a bead with a reason. Best-effort: returns nil if bd is not available.
func bdClose(beadID, reason string) error {
	if !bdAvailable() {
		return nil
	}

	args := []string{"close", beadID}
	if reason != "" {
		args = append(args, fmt.Sprintf("--reason=%s", reason))
	}

	err := exec.Command("bd", args...).Run()
	if err != nil {
		return fmt.Errorf("bd close: %w", err)
	}
	return nil
}

// bdGetState reads a state value for a bead. Returns "" if bd is not available or on error.
func bdGetState(beadID, key string) string {
	if !bdAvailable() {
		return ""
	}

	// bd state <beadID> <key>
	out, err := exec.Command("bd", "state", beadID, key).Output()
	if err != nil {
		return ""
	}
	result := strings.TrimSpace(string(out))
	// bd returns "(no <key> state set)" when no state exists
	if strings.HasPrefix(result, "(no ") {
		return ""
	}
	return result
}

// bdShow returns bead metadata. Returns (nil, nil) if bd is not available.
func bdShow(beadID string) (*BeadStatus, error) {
	if !bdAvailable() {
		return nil, nil
	}

	out, err := exec.Command("bd", "show", beadID).Output()
	if err != nil {
		return nil, fmt.Errorf("bd show: %w", err)
	}

	bs := &BeadStatus{ID: beadID}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Title:") {
			bs.Title = strings.TrimSpace(strings.TrimPrefix(line, "Title:"))
		} else if strings.HasPrefix(line, "Status:") {
			bs.Status = strings.TrimSpace(strings.TrimPrefix(line, "Status:"))
		}
	}
	return bs, nil
}
