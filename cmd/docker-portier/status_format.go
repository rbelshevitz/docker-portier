package main

import "strings"

func parseDockerLabels(value string) map[string]string {
	labels := make(map[string]string)
	for _, item := range strings.Split(value, ",") {
		key, val, ok := strings.Cut(item, "=")
		if ok {
			labels[key] = val
		}
	}
	return labels
}

func projectStatusIcon(status string) string {
	if strings.HasPrefix(strings.ToLower(status), "running") {
		return "✓"
	}
	return "!"
}

func projectState(status string) string {
	if strings.HasPrefix(strings.ToLower(status), "running") {
		return "Running"
	}
	return "Stopped"
}

func containerStatusIcon(state string) string {
	if strings.EqualFold(state, "running") {
		return "✓"
	}
	return "!"
}

func stateLabel(state string) string {
	state = strings.ToLower(state)
	if state == "" {
		return "Unknown"
	}
	return strings.ToUpper(state[:1]) + state[1:]
}

func mountMode(mount nowMount) string {
	if mount.ReadOnly {
		return " (ro)"
	}
	return ""
}
