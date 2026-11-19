package model

// ZcodeModelInherit is the only ZCode model preset: every role omits the
// frontmatter `model:` key so the subagent follows the primary agent's model.
const ZcodeModelInherit = "inherit"

// ZcodeModelPresetInherit maps every ODD, Judgment Day, RDD, and general
// delegation role to ZcodeModelInherit. ZCode model ids are account/plan
// dependent (official plugins ship account-scoped ids such as
// "account:<plan>/GLM-5.3-Flash"), so no hardcoded alias table of specific
// ids exists: callers that want a concrete model store its literal id
// verbatim in the assignment map.
func ZcodeModelPresetInherit() map[string]string {
	return map[string]string{
		"orchestrator": ZcodeModelInherit,
		"odd-explorer": ZcodeModelInherit,
		"odd-worker":   ZcodeModelInherit,
		"odd-verify":   ZcodeModelInherit,
		"jd-judge-a":   ZcodeModelInherit,
		"jd-judge-b":   ZcodeModelInherit,
		"jd-fix-agent": ZcodeModelInherit,
		"risk":         ZcodeModelInherit,
		"readability":  ZcodeModelInherit,
		"reliability":  ZcodeModelInherit,
		"resilience":   ZcodeModelInherit,
		"refuter":      ZcodeModelInherit,
		"validator":    ZcodeModelInherit,
		"default":      ZcodeModelInherit,
	}
}

// ZcodeModelOptions lists the values the TUI ZCode model picker cycles
// through per role. "GLM-5.3-Flash" is the best-effort plain-name form of
// ZCode's GLM flash model; account-scoped ids (e.g.
// "account:<plan>/GLM-5.3-Flash") are also valid assignments, but the plain
// form is unverified, so it ships only as a convenience option and every
// other id flows through verbatim.
func ZcodeModelOptions() []string {
	return []string{ZcodeModelInherit, "GLM-5.3-Flash"}
}

// ZcodeNormalizedAssignments returns a copy of assignments with empty values
// normalized to ZcodeModelInherit (both mean "omit the frontmatter model
// key", and inherit is the canonical spelling). Nil input stays nil.
func ZcodeNormalizedAssignments(assignments map[string]string) map[string]string {
	if assignments == nil {
		return nil
	}
	out := make(map[string]string, len(assignments))
	for phase, id := range assignments {
		if id == "" {
			id = ZcodeModelInherit
		}
		out[phase] = id
	}
	return out
}
