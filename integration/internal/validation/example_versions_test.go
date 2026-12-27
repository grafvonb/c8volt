// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package validation

import (
	"strings"
	"testing"
)

func TestExampleVersionSkipReason(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, path string
		args       []string
		capability string
	}{
		{"suspend preview", "suspend process-instance", []string{"--key", "123", "--dry-run"}, "process-instance suspension"},
		{"resume tree preview", "resume process-instance", []string{"--key", "123", "--tree", "--dry-run"}, "process-instance resumption"},
		{"get by business ID", "get process-instance", []string{"--bid", "ORDER-123", "--json"}, "business-ID selection"},
		{"update by business ID", "update process-instance", []string{"--bid=ORDER-123", "--dry-run"}, "business-ID selection"},
		{"assign business ID", "update process-instance", []string{"--key", "123", "--set-bid", "ORDER-123"}, "business-ID assignment"},
		{"create with business ID", "run process-instance", []string{"--set-bid=ORDER-123"}, "business-ID assignment"},
		{"ordinary get", "get process-instance", []string{"--key", "123"}, ""},
		{"ordinary update", "update process-instance", []string{"--key", "123", "--set-vars", `{}`}, ""},
		{"help remains runnable", "suspend process-instance", []string{"--help"}, ""},
		{"unrelated flag", "get process-instance", []string{"--bid-extra", "ORDER-123"}, ""},
		{"unrelated command", "get process-definition", []string{"--bid", "ORDER-123"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, minor := range []string{"8.8", "8.9", "8.10"} {
				got := ExampleVersionSkipReason(tc.path, tc.args, minor)
				if tc.capability == "" || minor == "8.10" {
					if got != "" {
						t.Fatalf("%s: unexpected skip: %q", minor, got)
					}
					continue
				}
				if !strings.Contains(got, tc.capability) || !strings.Contains(got, minor) {
					t.Fatalf("%s: skip reason = %q", minor, got)
				}
			}
		})
	}
}
