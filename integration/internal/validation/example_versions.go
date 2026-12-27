// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package validation

import "strings"

// ExampleVersionSkipReason identifies documented commands that require a newer
// Camunda minor than the selected integration profile. Keep this limited to
// capabilities whose absence is an expected adapter result, not command errors.
func ExampleVersionSkipReason(commandPath string, args []string, selectedMinor string) string {
	if (selectedMinor != "8.8" && selectedMinor != "8.9") || exampleHasFlag(args, "--help") {
		return ""
	}
	capability := ""
	switch commandPath {
	case "suspend process-instance":
		capability = "process-instance suspension"
	case "resume process-instance":
		capability = "process-instance resumption"
	case "get process-instance", "update process-instance":
		if exampleHasFlag(args, "--bid") {
			capability = "business-ID selection"
		} else if commandPath == "update process-instance" && exampleHasFlag(args, "--set-bid") {
			capability = "business-ID assignment"
		}
	case "run process-instance":
		if exampleHasFlag(args, "--set-bid") {
			capability = "business-ID assignment"
		}
	}
	if capability == "" {
		return ""
	}
	return capability + " requires Camunda 8.10; selected profile is " + selectedMinor
}

func exampleHasFlag(args []string, name string) bool {
	for _, arg := range args {
		if arg == name || strings.HasPrefix(arg, name+"=") {
			return true
		}
	}
	return false
}
