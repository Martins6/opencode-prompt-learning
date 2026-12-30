package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "learning.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func sampleProposal() *Proposal {
	return &Proposal{
		Kind:       KindAgentsMD,
		Action:     ActionModify,
		Title:      "Add a testing rule",
		Rationale:  "Repeated correction",
		Location:   "/tmp/project",
		Target:     "/tmp/project/AGENTS.md",
		Diff:       "--- a/AGENTS.md\n+++ b/AGENTS.md\n@@ -1 +1 @@\n-a\n+b\n",
		BaseSHA256: "abc",
		Source:     "job:weekly",
	}
}

func TestCreateGetListCounts(t *testing.T) {
	s := openTestStore(t)

	first := sampleProposal()
	if err := s.Create(first); err != nil {
		t.Fatal(err)
	}
	if first.ID == 0 || first.Status != StatusPending {
		t.Fatalf("created = %+v", first)
	}
	second := sampleProposal()
	second.Kind = KindSkill
	second.Target = "/tmp/project/skills/foo/SKILL.md"
	second.Location = "/tmp/other"
	second.Action = ActionCreate
	if err := s.Create(second); err != nil {
		t.Fatal(err)
	}

	got, err := s.Get(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Add a testing rule" || got.Diff != first.Diff || got.BaseSHA256 != "abc" {
		t.Fatalf("Get = %+v", got)
	}

	all, err := s.List(ListFilter{Status: "all"})
	if err != nil || len(all) != 2 || all[0].ID != first.ID || all[1].ID != second.ID {
		t.Fatalf("List(all) = %v, %v", all, err)
	}
	skills, _ := s.List(ListFilter{Kind: KindSkill})
	if len(skills) != 1 || skills[0].ID != second.ID {
		t.Fatalf("List(kind) = %v", skills)
	}
	byLocation, _ := s.List(ListFilter{Location: "/tmp/project"})
	if len(byLocation) != 1 || byLocation[0].ID != first.ID {
		t.Fatalf("List(location) = %v", byLocation)
	}

	counts, err := s.Counts()
	if err != nil || counts.Pending != 2 || counts.Applied != 0 || counts.Rejected != 0 {
		t.Fatalf("Counts = %+v, %v", counts, err)
	}

	if _, err := s.Get(999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(999) err = %v", err)
	}
}

func TestTransitions(t *testing.T) {
	s := openTestStore(t)
	p := sampleProposal()
	if err := s.Create(p); err != nil {
		t.Fatal(err)
	}

	applied, err := s.MarkApplied(p.ID, "test")
	if err != nil {
		t.Fatal(err)
	}
	if applied.Status != StatusApplied || applied.AppliedAt == nil {
		t.Fatalf("applied = %+v", applied)
	}
	if _, err := s.MarkRejected(p.ID, "no"); err == nil {
		t.Fatal("rejecting an applied proposal must fail")
	}
	var transition *TransitionError
	if _, err := s.MarkApplied(p.ID, "again"); !errors.As(err, &transition) {
		t.Fatalf("second apply err = %v", err)
	}

	second := sampleProposal()
	if err := s.Create(second); err != nil {
		t.Fatal(err)
	}
	rejected, err := s.MarkRejected(second.ID, "not useful")
	if err != nil {
		t.Fatal(err)
	}
	if rejected.Status != StatusRejected || rejected.RejectedAt == nil || rejected.RejectReason != "not useful" {
		t.Fatalf("rejected = %+v", rejected)
	}
	reopened, err := s.Reopen(second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Status != StatusPending || reopened.RejectedAt != nil || reopened.RejectReason != "" {
		t.Fatalf("reopened = %+v", reopened)
	}

	events, err := s.Events(second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[0].Kind != "created" || events[1].Kind != "rejected" || events[2].Kind != "reopened" {
		t.Fatalf("events = %+v", events)
	}

	counts, _ := s.Counts()
	if counts.Pending != 1 || counts.Applied != 1 || counts.Rejected != 0 {
		t.Fatalf("counts = %+v", counts)
	}
}
