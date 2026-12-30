package patch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const modifyDiff = `diff --git a/AGENTS.md b/AGENTS.md
--- a/AGENTS.md
+++ b/AGENTS.md
@@ -1,2 +1,3 @@
 line one
 line two
+line three
`

const createDiff = `diff --git b/SKILL.md b/SKILL.md
new file mode 100644
--- /dev/null
+++ b/SKILL.md
@@ -0,0 +1,2 @@
+---
+name: demo
`

func TestFilePaths(t *testing.T) {
	got := FilePaths(modifyDiff)
	if len(got) != 1 || got[0] != "AGENTS.md" {
		t.Fatalf("FilePaths(modify) = %#v", got)
	}
	got = FilePaths(createDiff)
	if len(got) != 1 || got[0] != "SKILL.md" {
		t.Fatalf("FilePaths(create) = %#v", got)
	}
	// No prefix (plan diff -u output) and a tab-separated timestamp.
	plain := "--- old\t2026-12-30\n+++ AGENTS.md\t2026-12-30\n@@ -1 +1 @@\n-a\n+b\n"
	got = FilePaths(plain)
	if len(got) != 1 || got[0] != "AGENTS.md" {
		t.Fatalf("FilePaths(plain) = %#v", got)
	}
}

func TestValidate(t *testing.T) {
	if err := Validate(modifyDiff); err != nil {
		t.Fatalf("modify diff rejected: %v", err)
	}
	if err := Validate(createDiff); err != nil {
		t.Fatalf("create diff rejected: %v", err)
	}
	if err := Validate("just some text\n"); err == nil {
		t.Fatal("expected non-diff text to be rejected")
	}
	if err := Validate("--- a/x\n+++ b/x\n@@ -1 +1 @@\n"); err == nil {
		t.Fatal("expected a hunk without +/- lines to be rejected")
	}
}

func TestSHA256File(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.txt")
	got, err := SHA256File(missing)
	if err != nil || got != "" {
		t.Fatalf("missing file = %q, %v", got, err)
	}
	path := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(path, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := SHA256File(path)
	if err != nil || len(first) != 64 {
		t.Fatalf("SHA256File = %q, %v", first, err)
	}
	if err := os.WriteFile(path, []byte("hello\nchanged\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	second, _ := SHA256File(path)
	if first == second {
		t.Fatal("hash did not change with content")
	}
}

func TestApplyModify(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "AGENTS.md")
	if err := os.WriteFile(target, []byte("line one\nline two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Apply(modifyDiff, dir, true); err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if err := Apply(modifyDiff, dir, false); err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	data, _ := os.ReadFile(target)
	if string(data) != "line one\nline two\nline three\n" {
		t.Fatalf("content = %q", data)
	}
	// Re-applying the same diff must fail the check: the context changed.
	if err := Apply(modifyDiff, dir, true); err == nil {
		t.Fatal("expected the patch not to apply twice")
	}
}

func TestApplyCreateInNewDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := Apply(createDiff, dir, true); err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if err := Apply(createDiff, dir, false); err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "---\nname: demo\n") {
		t.Fatalf("content = %q", data)
	}
}
