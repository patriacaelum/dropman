package main

import (
	"strings"
	"testing"
)

func TestSettingsTooltipsPresent(t *testing.T) {
	if len(SettingsFieldKeys) != 12 {
		t.Fatalf("got %d settings fields", len(SettingsFieldKeys))
	}
	seen := map[string]struct{}{}
	for _, key := range SettingsFieldKeys {
		tip := SettingsTooltip(key)
		if strings.TrimSpace(tip) == "" {
			t.Fatalf("missing tooltip for %s", key)
		}
		if _, ok := seen[key]; ok {
			t.Fatalf("duplicate settings key %s", key)
		}
		seen[key] = struct{}{}
	}
}

func TestAPITokenTooltipScopes(t *testing.T) {
	tip := SettingsTooltip(settingAPIToken)
	for _, scope := range []string{
		"droplet:create",
		"droplet:read",
		"droplet:delete",
		"block_storage:create",
		"block_storage:read",
		"sizes:read",
		"regions:read",
		"image:read",
		"snapshot:read",
		"actions:read",
		"vpc:read",
		"ssh_key:read",
	} {
		if !strings.Contains(tip, scope) {
			t.Fatalf("API token tooltip missing scope %s", scope)
		}
	}
	if !strings.Contains(strings.ToLower(tip), "required") {
		t.Fatal("API token tooltip should say it is required")
	}
}
