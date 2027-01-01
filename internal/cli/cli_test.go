package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const modifyAGENTS = `diff --git a/AGENTS.md b/AGENTS.md
--- a/AGENTS.md
+++ b/AGENTS.md
@@ -1,2 +1,3 @@
 line one
 line two
+line three
`

const createSkill = `diff --git b/SKILL.md b/SKILL.md
new file mode 100644
--- /dev/null
+++ b/SKILL.md
@@ -0,0 +1,3 @@
+---
+name: demo
+---
`

type proposalJSON struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	Kind       string `json:"kind"`
	Action     string `json:"action"`
	Title      string `json:"title"`
	Target     string `json:"target"`
	Diff       string `json:"diff"`
	BaseSHA256 string `json:"baseSha256"`
	Location   string `json:"location"`
	Source     string `json:"source"`
}

func setupEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PROMPT_LEARNING_DB", filepath.Join(dir, "learning.db"))
	return dir
}

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func writeDiff(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func decodeProposal(t *testing.T, out string) proposalJSON {
	t.Helper()
	var payload struct {
		Success  bool         `json:"success"`
		Proposal proposalJSON `json:"proposal"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("JSON: %v\n%s", err, out)
	}
	if !payload.Success {
		t.Fatalf("not success: %s", out)
	}
	return payload.Proposal
}

func TestAddListShowApproveModify(t *testing.T) {
	dir := setupEnv(t)
	project := filepath.Join(dir, "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(project, "AGENTS.md")
	if err := os.WriteFile(target, []byte("line one\nline two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	diffPath := writeDiff(t, dir, "change.diff", modifyAGENTS)

	code, out, errOut := runCLI(t, "add", "--title", "Add line three", "--kind", "agents-md",
		"--target", target, "--diff-file", diffPath, "--rationale", "Repeated correction",
		"--location", project, "--source", "job:weekly", "--json")
	if code != 0 {
		t.Fatalf("add exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	created := decodeProposal(t, out)
	if created.ID != 1 || created.Status != "pending" || created.Action != "modify" || created.Kind != "agents-md" {
		t.Fatalf("created = %+v", created)
	}
	if created.BaseSHA256 == "" || created.Source != "job:weekly" {
		t.Fatalf("created metadata = %+v", created)
	}

	code, out, _ = runCLI(t, "list", "--json")
	if code != 0 || !strings.Contains(out, `"title": "Add line three"`) {
		t.Fatalf("list: exit=%d %s", code, out)
	}

	code, out, _ = runCLI(t, "show", "1", "--json")
	if code != 0 {
		t.Fatalf("show exit=%d %s", code, out)
	}
	var shown struct {
		Proposal proposalJSON `json:"proposal"`
		Events   []struct {
			Kind string `json:"kind"`
		} `json:"events"`
	}
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatal(err)
	}
	if shown.Proposal.Diff != modifyAGENTS || len(shown.Events) != 1 || shown.Events[0].Kind != "created" {
		t.Fatalf("shown = %+v", shown)
	}

	code, out, errOut = runCLI(t, "approve", "1", "--json")
	if code != 0 {
		t.Fatalf("approve exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	applied := decodeProposal(t, out)
	if applied.Status != "applied" {
		t.Fatalf("applied = %+v", applied)
	}
	data, _ := os.ReadFile(target)
	if string(data) != "line one\nline two\nline three\n" {
		t.Fatalf("target content = %q", data)
	}

	code, out, _ = runCLI(t, "approve", "1", "--json")
	if code == 0 || !strings.Contains(out, "only pending") {
		t.Fatalf("second approve should fail: exit=%d %s", code, out)
	}

	_, out, _ = runCLI(t, "list", "--json")
	if strings.Contains(out, "Add line three") {
		t.Fatalf("pending list should be empty: %s", out)
	}
	_, out, _ = runCLI(t, "list", "--status", "applied", "--json")
	if !strings.Contains(out, "Add line three") {
		t.Fatalf("applied list missing proposal: %s", out)
	}
	_, out, _ = runCLI(t, "status", "--json")
	var counts struct {
		Pending  int `json:"pending"`
		Applied  int `json:"applied"`
		Rejected int `json:"rejected"`
	}
	if err := json.Unmarshal([]byte(out), &counts); err != nil {
		t.Fatal(err)
	}
	if counts.Pending != 0 || counts.Applied != 1 || counts.Rejected != 0 {
		t.Fatalf("counts = %+v", counts)
	}
}

func TestCreateSkillRejectReopen(t *testing.T) {
	dir := setupEnv(t)
	target := filepath.Join(dir, "skills", "demo", "SKILL.md")
	diffPath := writeDiff(t, dir, "create.diff", createSkill)

	code, out, errOut := runCLI(t, "add", "--title", "New demo skill", "--kind", "skill",
		"--target", target, "--diff-file", diffPath, "--json")
	if code != 0 {
		t.Fatalf("add exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	created := decodeProposal(t, out)
	if created.Action != "create" || created.Kind != "skill" {
		t.Fatalf("created = %+v", created)
	}

	code, out, errOut = runCLI(t, "approve", "1", "--json")
	if code != 0 {
		t.Fatalf("approve exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	data, err := os.ReadFile(target)
	if err != nil || !strings.HasPrefix(string(data), "---\nname: demo\n") {
		t.Fatalf("skill content = %q, %v", data, err)
	}

	// Second proposal for a different skill: reject, list, reopen.
	otherTarget := filepath.Join(dir, "skills", "other", "SKILL.md")
	if code, out, errOut := runCLI(t, "add", "--title", "Another skill", "--kind", "skill",
		"--target", otherTarget, "--diff-file", diffPath, "--json"); code != 0 {
		t.Fatalf("add 2 exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	code, out, _ = runCLI(t, "reject", "2", "--reason", "not useful", "--json")
	if code != 0 {
		t.Fatalf("reject exit=%d %s", code, out)
	}
	rejected := decodeProposal(t, out)
	if rejected.Status != "rejected" {
		t.Fatalf("rejected = %+v", rejected)
	}
	_, out, _ = runCLI(t, "list", "--status", "rejected", "--json")
	if !strings.Contains(out, "Another skill") {
		t.Fatalf("rejected list: %s", out)
	}
	code, out, _ = runCLI(t, "reopen", "2", "--json")
	if code != 0 {
		t.Fatalf("reopen exit=%d %s", code, out)
	}
	reopened := decodeProposal(t, out)
	if reopened.Status != "pending" {
		t.Fatalf("reopened = %+v", reopened)
	}
	_, out, _ = runCLI(t, "list", "--json")
	if !strings.Contains(out, "Another skill") {
		t.Fatalf("pending list after reopen: %s", out)
	}
}

func TestAddRejectsInvalidDiff(t *testing.T) {
	dir := setupEnv(t)
	target := filepath.Join(dir, "AGENTS.md")
	if err := os.WriteFile(target, []byte("line one\nline two\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	mismatch := writeDiff(t, dir, "mismatch.diff", strings.ReplaceAll(modifyAGENTS, "AGENTS.md", "OTHER.md"))
	code, out, _ := runCLI(t, "add", "--title", "x", "--kind", "agents-md", "--target", target, "--diff-file", mismatch, "--json")
	if code == 0 || !strings.Contains(out, "names") {
		t.Fatalf("mismatch should fail: exit=%d %s", code, out)
	}

	garbage := writeDiff(t, dir, "garbage.diff", "not a diff\n")
	code, out, _ = runCLI(t, "add", "--title", "x", "--kind", "agents-md", "--target", target, "--diff-file", garbage, "--json")
	if code == 0 || !strings.Contains(out, "unified diff") {
		t.Fatalf("garbage should fail: exit=%d %s", code, out)
	}

	stale := writeDiff(t, dir, "stale.diff", strings.ReplaceAll(modifyAGENTS, " line two", " line TWO"))
	code, out, _ = runCLI(t, "add", "--title", "x", "--kind", "agents-md", "--target", target, "--diff-file", stale, "--json")
	if code == 0 || !strings.Contains(out, "does not apply") {
		t.Fatalf("stale diff should fail: exit=%d %s", code, out)
	}

	code, out, _ = runCLI(t, "add", "--title", "x", "--kind", "bogus", "--target", target, "--diff-file", stale, "--json")
	if code == 0 || !strings.Contains(out, "--kind") {
		t.Fatalf("bad kind should fail: exit=%d %s", code, out)
	}
}

func TestApproveNoApply(t *testing.T) {
	dir := setupEnv(t)
	target := filepath.Join(dir, "AGENTS.md")
	if err := os.WriteFile(target, []byte("line one\nline two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	diffPath := writeDiff(t, dir, "change.diff", modifyAGENTS)
	if code, out, errOut := runCLI(t, "add", "--title", "Add line three", "--kind", "agents-md",
		"--target", target, "--diff-file", diffPath, "--json"); code != 0 {
		t.Fatalf("add exit=%d stderr=%s stdout=%s", code, errOut, out)
	}

	code, out, errOut := runCLI(t, "approve", "1", "--no-apply", "--json")
	if code != 0 {
		t.Fatalf("approve --no-apply exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	approved := decodeProposal(t, out)
	if approved.Status != "approved" {
		t.Fatalf("approved = %+v", approved)
	}
	data, _ := os.ReadFile(target)
	if string(data) != "line one\nline two\n" {
		t.Fatalf("--no-apply must not touch the target, content = %q", data)
	}

	if code, _, _ := runCLI(t, "approve", "1", "--no-apply", "--json"); code == 0 {
		t.Fatal("approve --no-apply on an approved proposal must fail")
	}
	_, out, _ = runCLI(t, "list", "--status", "approved", "--json")
	if !strings.Contains(out, "Add line three") {
		t.Fatalf("approved list: %s", out)
	}
	_, out, _ = runCLI(t, "status", "--json")
	var counts struct {
		Pending  int `json:"pending"`
		Approved int `json:"approved"`
		Applied  int `json:"applied"`
		Rejected int `json:"rejected"`
	}
	if err := json.Unmarshal([]byte(out), &counts); err != nil {
		t.Fatal(err)
	}
	if counts.Pending != 0 || counts.Approved != 1 || counts.Applied != 0 || counts.Rejected != 0 {
		t.Fatalf("counts = %+v", counts)
	}

	// An approved proposal can still be applied later.
	code, out, errOut = runCLI(t, "approve", "1", "--json")
	if code != 0 {
		t.Fatalf("approve exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	if applied := decodeProposal(t, out); applied.Status != "applied" {
		t.Fatalf("applied = %+v", applied)
	}
	data, _ = os.ReadFile(target)
	if string(data) != "line one\nline two\nline three\n" {
		t.Fatalf("target content = %q", data)
	}
}

func TestApproveDetectsChangedTarget(t *testing.T) {
	dir := setupEnv(t)
	target := filepath.Join(dir, "AGENTS.md")
	if err := os.WriteFile(target, []byte("line one\nline two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	diffPath := writeDiff(t, dir, "change.diff", modifyAGENTS)
	if code, out, errOut := runCLI(t, "add", "--title", "Add line three", "--kind", "agents-md",
		"--target", target, "--diff-file", diffPath, "--json"); code != 0 {
		t.Fatalf("add exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	// Change a line the diff relies on as context, so the patch cannot apply.
	if err := os.WriteFile(target, []byte("line one\nLINE TWO CHANGED\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLI(t, "approve", "1", "--json")
	if code == 0 || !strings.Contains(out, "no longer applies") {
		t.Fatalf("approve should detect drift: exit=%d %s", code, out)
	}
	_, out, _ = runCLI(t, "list", "--json")
	if !strings.Contains(out, "Add line three") {
		t.Fatalf("proposal should stay pending: %s", out)
	}
}

func TestApproveStillAppliesAfterHarmlessDrift(t *testing.T) {
	dir := setupEnv(t)
	target := filepath.Join(dir, "AGENTS.md")
	if err := os.WriteFile(target, []byte("line one\nline two\nline three\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A diff that rewrites line one while keeping the rest as context.
	rewrite := `diff --git a/AGENTS.md b/AGENTS.md
--- a/AGENTS.md
+++ b/AGENTS.md
@@ -1,3 +1,3 @@
-line one
+line 1
 line two
 line three
`
	diffPath := writeDiff(t, dir, "rewrite.diff", rewrite)
	if code, out, errOut := runCLI(t, "add", "--title", "Reword line one", "--kind", "agents-md",
		"--target", target, "--diff-file", diffPath, "--json"); code != 0 {
		t.Fatalf("add exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	// Drift: append a line the diff does not care about. The base hash changes
	// but the diff still applies cleanly, so approve must succeed.
	if err := os.WriteFile(target, []byte("line one\nline two\nline three\nextra\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLI(t, "approve", "1", "--json")
	if code != 0 {
		t.Fatalf("approve exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	data, _ := os.ReadFile(target)
	if string(data) != "line 1\nline two\nline three\nextra\n" {
		t.Fatalf("content = %q", data)
	}
}

func TestUnknownCommandJSON(t *testing.T) {
	setupEnv(t)
	code, out, _ := runCLI(t, "--json", "bogus")
	if code != 1 || !strings.Contains(out, `"success":false`) {
		t.Fatalf("exit=%d out=%s", code, out)
	}
}
