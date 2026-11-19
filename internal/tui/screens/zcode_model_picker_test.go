package screens

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestRenderZcodeModelPicker_ShowsRequestedCopy(t *testing.T) {
	state := NewZcodeModelPickerState()
	out := RenderZcodeModelPicker(state, 0)

	if !strings.Contains(out, "ZCode Model Assignments") {
		t.Fatalf("expected title 'ZCode Model Assignments' in output, got:\n%s", out)
	}
	if !strings.Contains(out, "Choose how ZCode models are assigned to ODD and review roles") {
		t.Fatalf("expected ZCode subtitle in output, got:\n%s", out)
	}
	for _, want := range []string{"inherit", "custom"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected preset %q in output, got:\n%s", want, out)
		}
	}
}

func TestHandleZcodeModelPickerNav_SelectsInheritPreset(t *testing.T) {
	state := NewZcodeModelPickerState()

	handled, assignments := HandleZcodeModelPickerNav("enter", &state, 0)

	if !handled {
		t.Fatal("expected enter on preset to be handled")
	}
	if assignments == nil {
		t.Fatal("expected preset selection to return assignments")
	}
	for _, role := range []string{"odd-explorer", "jd-judge-a", "jd-fix-agent", "default"} {
		if got := assignments[role]; got != model.ZcodeModelInherit {
			t.Fatalf("assignment %q = %q, want %q", role, got, model.ZcodeModelInherit)
		}
	}
	for key := range assignments {
		if strings.HasPrefix(key, "sdd-") {
			t.Fatalf("preset exposes retired role %q", key)
		}
	}
}

func TestZcodeCustomRowsContainOnlyActiveRoles(t *testing.T) {
	state := NewZcodeModelPickerState()
	HandleZcodeModelPickerNav("enter", &state, 1)
	out := RenderZcodeModelPicker(state, 0)
	for _, want := range []string{"ODD Explorer", "ODD Worker", "RDD Risk", "RDD Validator"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing active role %q", want)
		}
	}
	if strings.Contains(strings.ToLower(out), "sdd") {
		t.Fatal("retired SDD role in ZCode custom picker")
	}
}

func TestHandleZcodeModelPickerNav_CustomCyclesAcrossZcodeOptions(t *testing.T) {
	state := NewZcodeModelPickerState()

	handled, assignments := HandleZcodeModelPickerNav("enter", &state, 1)
	if !handled || assignments != nil || !state.InCustomMode {
		t.Fatalf("expected custom preset to enter custom mode, handled=%v assignments=%v inCustom=%v", handled, assignments, state.InCustomMode)
	}

	handled, assignments = HandleZcodeModelPickerNav("enter", &state, 0)
	if !handled || assignments != nil {
		t.Fatalf("expected phase cycle to be handled without confirming, handled=%v assignments=%v", handled, assignments)
	}
	if got := state.CustomAssignments["odd-explorer"]; got != "GLM-5.3-Flash" {
		t.Fatalf("first cycle from inherit should become GLM-5.3-Flash, got %q", got)
	}

	handled, _ = HandleZcodeModelPickerNav("enter", &state, 0)
	if !handled {
		t.Fatal("expected cycle to be handled")
	}
	if got := state.CustomAssignments["odd-explorer"]; got != model.ZcodeModelInherit {
		t.Fatalf("cycled assignment = %q, want %q", got, model.ZcodeModelInherit)
	}
}

func TestNewZcodeModelPickerStateFromAssignments(t *testing.T) {
	if state := NewZcodeModelPickerStateFromAssignments(nil); state.Preset != ZcodePresetInherit {
		t.Fatalf("empty assignments preset = %q, want inherit", state.Preset)
	}
	if state := NewZcodeModelPickerStateFromAssignments(model.ZcodeModelPresetInherit()); state.Preset != ZcodePresetInherit {
		t.Fatalf("inherit preset assignments preset = %q, want inherit", state.Preset)
	}

	state := NewZcodeModelPickerStateFromAssignments(map[string]string{
		"jd-judge-a": "account:zai-start-plan/GLM-5.3-Flash",
		"default":    "",
	})
	if state.Preset != ZcodePresetCustom {
		t.Fatalf("mixed assignments preset = %q, want custom", state.Preset)
	}
	if got := state.CustomAssignments["jd-judge-a"]; got != "account:zai-start-plan/GLM-5.3-Flash" {
		t.Fatalf("literal id assignment = %q, want verbatim", got)
	}
	if got := state.CustomAssignments["default"]; got != model.ZcodeModelInherit {
		t.Fatalf("empty assignment = %q, want normalized to %q", got, model.ZcodeModelInherit)
	}
}
