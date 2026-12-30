// Package patch validates unified diffs and applies them with `git apply`.
// Proposals are single-file patches applied with the target file's directory
// as the working directory, so diff paths are plain file names.
package patch

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// FilePaths returns the target paths declared by a unified diff's +++ headers
// (new file names), skipping /dev/null. A leading a/ or b/ prefix is removed
// and any trailing tab-separated timestamp is dropped.
func FilePaths(diff string) []string {
	var out []string
	for _, line := range strings.Split(diff, "\n") {
		if !strings.HasPrefix(line, "+++ ") {
			continue
		}
		path := strings.TrimSpace(strings.TrimPrefix(line, "+++ "))
		if i := strings.IndexByte(path, '\t'); i >= 0 {
			path = strings.TrimSpace(path[:i])
		}
		if path == "" || path == "/dev/null" {
			continue
		}
		path = strings.TrimPrefix(path, "b/")
		path = strings.TrimPrefix(path, "a/")
		if path != "" {
			out = append(out, path)
		}
	}
	return out
}

// Validate reports whether diff has the minimum shape of a unified diff: file
// headers, at least one hunk header, and at least one added or removed line.
func Validate(diff string) error {
	hasHeader, hasHunk, hasBody := false, false, false
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "+++ "):
			hasHeader = true
		case strings.HasPrefix(line, "@@ "):
			hasHunk = true
		case strings.HasPrefix(line, "+"), strings.HasPrefix(line, "-"):
			hasBody = true
		}
	}
	if !hasHeader || !hasHunk || !hasBody {
		return errors.New("not a unified diff: expected ---/+++ headers, a @@ hunk, and +/- lines")
	}
	return nil
}

// SHA256File returns the hex sha256 of the file's content, or "" when the
// file does not exist.
func SHA256File(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// Apply runs `git apply` with diff on dir. With check=true it only verifies
// that the patch applies (`git apply --check`).
func Apply(diff, dir string, check bool) error {
	args := []string{"apply", "--whitespace=nowarn"}
	if check {
		args = append(args, "--check")
	}
	args = append(args, "-")
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(diff)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(out.String())
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("git apply: %s", message)
	}
	return nil
}
