package model

import (
	"slices"
	"testing"
)

func TestZcodeModelPresetInheritCoversAllRoles(t *testing.T) {
	preset := ZcodeModelPresetInherit()
	wantRoles := []string{
		"orchestrator",
		"odd-explorer",
		"odd-worker",
		"odd-verify",
		"jd-judge-a",
		"jd-judge-b",
		"jd-fix-agent",
		"risk",
		"readability",
		"reliability",
		"resilience",
		"refuter",
		"validator",
		"default",
	}
	if len(preset) != len(wantRoles) {
		t.Fatalf("preset covers %d roles, want %d: %v", len(preset), len(wantRoles), preset)
	}
	for _, role := range wantRoles {
		if got := preset[role]; got != ZcodeModelInherit {
			t.Fatalf("role %q = %q, want %q", role, got, ZcodeModelInherit)
		}
	}
}

func TestZcodeModelOptionsContainsInherit(t *testing.T) {
	options := ZcodeModelOptions()
	if !slices.Contains(options, ZcodeModelInherit) {
		t.Fatalf("options %v missing %q", options, ZcodeModelInherit)
	}
}

func TestZcodeNormalizedAssignments(t *testing.T) {
	if got := ZcodeNormalizedAssignments(nil); got != nil {
		t.Fatalf("nil input = %v, want nil", got)
	}
	got := ZcodeNormalizedAssignments(map[string]string{
		"default":    "",
		"jd-judge-a": ZcodeModelInherit,
		"jd-judge-b": "account:zai-start-plan/GLM-5.3-Flash",
	})
	want := map[string]string{
		"default":    ZcodeModelInherit,
		"jd-judge-a": ZcodeModelInherit,
		"jd-judge-b": "account:zai-start-plan/GLM-5.3-Flash",
	}
	for role, wantID := range want {
		if got[role] != wantID {
			t.Fatalf("role %q = %q, want %q", role, got[role], wantID)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("normalized map has %d entries, want %d", len(got), len(want))
	}
}
