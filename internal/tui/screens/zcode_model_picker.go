package screens

import (
	"fmt"
	"maps"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

type ZcodeModelPreset string

const (
	ZcodePresetInherit ZcodeModelPreset = "inherit"
	ZcodePresetCustom  ZcodeModelPreset = "custom"
)

var zcodePresetDescriptions = map[ZcodeModelPreset]string{
	ZcodePresetInherit: "Every role follows the primary agent's model (omit the frontmatter model key)",
	ZcodePresetCustom:  "Pick the ZCode model for ODD, JD, RDD, and general delegation roles individually",
}

var zcodePresetOrder = []ZcodeModelPreset{
	ZcodePresetInherit,
	ZcodePresetCustom,
}

var zcodePresetConstructors = map[ZcodeModelPreset]func() map[string]string{
	ZcodePresetInherit: model.ZcodeModelPresetInherit,
}

// zcodeModelOptionOrder is the cycle order of the custom per-role picker.
// ZCode model ids are account/plan dependent, so only inherit is preset and
// specific ids flow through verbatim; GLM-5.3-Flash is the best-effort
// plain-name convenience option.
var zcodeModelOptionOrder = model.ZcodeModelOptions()

// ZcodeModelPickerState holds navigation state for the ZCode model picker screen.
type ZcodeModelPickerState struct {
	Preset            ZcodeModelPreset
	CustomAssignments map[string]string
	InCustomMode      bool
}

func NewZcodeModelPickerState() ZcodeModelPickerState {
	return ZcodeModelPickerState{
		Preset:            ZcodePresetInherit,
		CustomAssignments: model.ZcodeModelPresetInherit(),
		InCustomMode:      false,
	}
}

func NewZcodeModelPickerStateFromAssignments(assignments map[string]string) ZcodeModelPickerState {
	if len(assignments) == 0 {
		return NewZcodeModelPickerState()
	}
	normalized := model.ZcodeNormalizedAssignments(assignments)
	for preset, constructor := range zcodePresetConstructors {
		if zcodeAssignmentsEqual(constructor(), normalized) {
			return ZcodeModelPickerState{
				Preset:            preset,
				CustomAssignments: normalized,
				InCustomMode:      false,
			}
		}
	}
	return ZcodeModelPickerState{
		Preset:            ZcodePresetCustom,
		CustomAssignments: normalized,
		InCustomMode:      false,
	}
}

func zcodeAssignmentsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func HandleZcodeModelPickerNav(
	key string,
	state *ZcodeModelPickerState,
	cursor int,
) (handled bool, assignments map[string]string) {
	if !state.InCustomMode {
		return handleZcodePresetNav(key, state, cursor)
	}
	return handleZcodeCustomPhaseNav(key, state, cursor)
}

func handleZcodePresetNav(
	key string,
	state *ZcodeModelPickerState,
	cursor int,
) (bool, map[string]string) {
	if key != "enter" {
		return false, nil
	}
	if cursor >= len(zcodePresetOrder) {
		return false, nil
	}

	selected := zcodePresetOrder[cursor]
	state.Preset = selected
	if selected == ZcodePresetCustom {
		state.InCustomMode = true
		if state.CustomAssignments == nil {
			state.CustomAssignments = model.ZcodeModelPresetInherit()
		}
		return true, nil
	}

	assignments := zcodePresetConstructors[selected]()
	// Keep previously installed keys intact without offering retired roles.
	for key, id := range state.CustomAssignments {
		if _, active := assignments[key]; !active {
			assignments[key] = id
		}
	}
	state.CustomAssignments = maps.Clone(assignments)
	return true, assignments
}

func handleZcodeCustomPhaseNav(
	key string,
	state *ZcodeModelPickerState,
	cursor int,
) (bool, map[string]string) {
	switch key {
	case "esc":
		state.InCustomMode = false
		return true, nil
	case "enter":
		if cursor < len(claudePhases) {
			phase := claudePhases[cursor]
			state.CustomAssignments[phase] = nextZcodeModel(state.CustomAssignments[phase])
			return true, nil
		}
		if cursor == len(claudePhases) {
			return true, maps.Clone(state.CustomAssignments)
		}
		state.InCustomMode = false
		return true, nil
	}
	return false, nil
}

func nextZcodeModel(current string) string {
	for i, id := range zcodeModelOptionOrder {
		if id == current {
			return zcodeModelOptionOrder[(i+1)%len(zcodeModelOptionOrder)]
		}
	}
	return model.ZcodeModelInherit
}

func ZcodeModelPickerOptionCount(state ZcodeModelPickerState) int {
	if state.InCustomMode {
		return len(claudePhases) + 2 // role rows + Confirm + Back
	}
	return len(zcodePresetOrder) + 1 // presets + Back
}

func RenderZcodeModelPicker(state ZcodeModelPickerState, cursor int) string {
	if state.InCustomMode {
		return renderZcodeCustomPhaseList(state, cursor)
	}
	return renderZcodePresetList(state, cursor)
}

func renderZcodePresetList(state ZcodeModelPickerState, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("ZCode Model Assignments"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Choose how ZCode models are assigned to ODD and review roles:"))
	b.WriteString("\n\n")

	for idx, preset := range zcodePresetOrder {
		isSelected := preset == state.Preset
		focused := idx == cursor
		b.WriteString(renderRadio(string(preset), isSelected, focused))
		b.WriteString(styles.SubtextStyle.Render("    "+zcodePresetDescriptions[preset]) + "\n")
	}

	b.WriteString("\n")
	b.WriteString(renderOptions([]string{"← Back"}, cursor-len(zcodePresetOrder)))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("j/k: navigate • enter: select • esc: back"))

	return b.String()
}

func renderZcodeCustomPhaseList(state ZcodeModelPickerState, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Custom ZCode Model Assignments"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Press enter on a role to cycle: inherit → GLM-5.3-Flash (any account-scoped id is also valid)"))
	b.WriteString("\n\n")

	for idx, phase := range claudePhases {
		focused := idx == cursor
		id := state.CustomAssignments[phase]
		if id == "" {
			id = model.ZcodeModelInherit
		}

		label := fmt.Sprintf("%-20s %s", claudePhaseLabels[phase], zcodeModelTag(id))

		if focused {
			b.WriteString(styles.SelectedStyle.Render(styles.Cursor+label) + "\n")
		} else {
			b.WriteString(styles.UnselectedStyle.Render("  "+label) + "\n")
		}
	}

	b.WriteString("\n")
	actionCursor := cursor - len(claudePhases)
	b.WriteString(renderOptions([]string{"Confirm", "← Back"}, actionCursor))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("j/k: navigate • enter: cycle/select • esc: back"))

	return b.String()
}

func zcodeModelTag(id string) string {
	switch id {
	case model.ZcodeModelInherit:
		return styles.SubtextStyle.Render("[inherit]")
	case "GLM-5.3-Flash":
		return styles.SuccessStyle.Render("[GLM-5.3-Flash]")
	default:
		return styles.SuccessStyle.Render("[" + id + "]")
	}
}
