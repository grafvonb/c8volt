// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"os"
	"strings"
	"testing"

	"github.com/grafvonb/c8volt/toolx"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

// TestResolveEffectiveLocalConfig separates consumed local settings from remote
// decoding while preserving the shared resolver's precedence and source data.
func TestResolveEffectiveLocalConfig(t *testing.T) {
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "C8VOLT_") {
			t.Setenv(key, "")
			require.NoError(t, os.Unsetenv(key))
		}
	}
	for _, remote := range []string{
		"auth: {mode: broken, cookie: {base_url: ':invalid'}, oauth2: {scopes: 123}}",
		"apis: {camunda_api: {base_url: {bad: true}}}",
		"http: {request_rate: bad, timeout: [], retry_max: bad}",
		"app: {process_instance_page_size: bad, backoff: {max_retries: bad, multiplier: bad}}",
	} {
		for _, source := range []string{"base", "selected", "inactive"} {
			t.Run(source+"/"+remote, func(t *testing.T) {
				content := remote
				if source != "base" {
					content = "profiles:\n  dev:\n    " + remote + "\n"
					if source == "selected" {
						content = "active_profile: dev\n" + content
					}
				}
				v := localConfigTestViper(t, content)
				before := v.AllSettings()
				cfg, err := resolveLocalConfigForTest(v)
				require.NoError(t, err)
				require.Equal(t, toolx.CurrentCamundaVersion, cfg.App.CamundaVersion)
				require.Zero(t, cfg.Auth)
				require.Zero(t, cfg.APIs)
				require.Zero(t, cfg.HTTP)
				require.Zero(t, cfg.App.Backoff)
				require.Zero(t, cfg.App.ProcessInstancePageSize)
				require.Equal(t, before, v.AllSettings(), "projection must not rewrite source settings")
				full, fullErr := ResolveEffectiveConfig(v, HasEnvConfigByKey, func(profile, key string) bool { return v.InConfig("profiles." + profile + "." + key) })
				if fullErr == nil {
					fullErr = full.Validate()
				}
				require.Error(t, fullErr, "full remote resolution/validation remains strict")
			})
		}
	}
	t.Run("remote environment", func(t *testing.T) {
		for _, key := range []string{"C8VOLT_HTTP_REQUEST_RATE", "C8VOLT_HTTP_TIMEOUT", "C8VOLT_APP_PROCESS_INSTANCE_PAGE_SIZE", "C8VOLT_APP_BACKOFF_MAX_RETRIES", "C8VOLT_AUTH_MODE"} {
			t.Setenv(key, "broken")
		}
		cfg, err := resolveLocalConfigForTest(localConfigTestViper(t, "{}"))
		require.NoError(t, err)
		require.Equal(t, toolx.CurrentCamundaVersion, cfg.App.CamundaVersion)
	})
	for _, tc := range []struct{ name, content, message string }{
		{"empty version", "app: {camunda_version: ''}", "version"},
		{"unsupported version", "app: {camunda_version: '9.0'}", "version"},
		{"empty profile version", "active_profile: dev\nprofiles: {dev: {app: {camunda_version: ''}}}", "version"},
		{"unknown profile", "active_profile: missing", "profile not found"},
		{"log level", "log: {level: broken}", "log.level"},
		{"log format", "log: {format: broken}", "log.format"},
		{"log boolean", "log: {with_source: broken}", "unmarshal"},
		{"automation", "app: {automation: broken}", "unmarshal"},
		{"exit policy", "app: {no_err_codes: broken}", "unmarshal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resolveLocalConfigForTest(localConfigTestViper(t, tc.content))
			require.ErrorContains(t, err, tc.message)
		})
	}
	for _, source := range []string{"default", "base", "profile", "env", "flag"} {
		t.Run("precedence/"+source, func(t *testing.T) {
			content := "{}"
			want := toolx.CurrentCamundaVersion
			if source != "default" {
				content = "app: {camunda_version: '88', automation: true, no_err_codes: true}\nlog: {level: WARNING, format: ' JSON ', with_source: true, with_request_body: true}"
				want = toolx.V88
			}
			if source == "profile" || source == "env" || source == "flag" {
				content += "\nactive_profile: dev\nprofiles: {dev: {app: {camunda_version: v89, automation: false, no_err_codes: false}, log: {level: broken}}}"
				want = toolx.V89
			}
			if source == "env" || source == "flag" {
				t.Setenv("C8VOLT_APP_CAMUNDA_VERSION", "v810")
				want = toolx.V810
			}
			v := localConfigTestViper(t, content)
			flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
			flags.String("version", string(toolx.CurrentCamundaVersion), "")
			require.NoError(t, v.BindPFlag("app.camunda_version", flags.Lookup("version")))
			if source == "flag" {
				require.NoError(t, flags.Parse([]string{"--version=8.8"}))
				want = toolx.V88
			}
			cfg, err := ResolveEffectiveLocalConfig(v, func(key string) bool {
				return key == "app.camunda_version" && flags.Lookup("version").Changed || HasEnvConfigByKey(key)
			}, func(profile, key string) bool { return v.InConfig("profiles." + profile + "." + key) })
			require.NoError(t, err)
			require.Equal(t, want, cfg.App.CamundaVersion)
			if source != "default" {
				require.Equal(t, Log{Level: "warn", Format: "json", WithSource: true, WithRequestBody: true}, cfg.Log)
			}
			require.Equal(t, source == "base", cfg.App.Automation)
			require.Equal(t, source == "base", cfg.App.NoErrCodes)
		})
	}
	for _, key := range []string{"C8VOLT_APP_CAMUNDA_VERSION"} {
		t.Run("explicit env/"+key, func(t *testing.T) {
			t.Setenv(key, "")
			_, err := resolveLocalConfigForTest(localConfigTestViper(t, "{}"))
			require.Error(t, err)
		})
	}
}

// localConfigTestViper creates a parsed test-owned source without disk lookup.
func localConfigTestViper(t *testing.T, content string) *viper.Viper {
	t.Helper()
	v := viper.New()
	v.SetConfigType("yaml")
	require.NoError(t, v.ReadConfig(strings.NewReader(content)))
	return v
}

// resolveLocalConfigForTest uses the same explicit-source callbacks as command bootstrap.
func resolveLocalConfigForTest(v *viper.Viper) (*Config, error) {
	return ResolveEffectiveLocalConfig(v, HasEnvConfigByKey, func(profile, key string) bool { return v.InConfig("profiles." + profile + "." + key) })
}

// TestResolveEffectiveLocalConfigProfileSources keeps profile identity/existence
// and consumed Boolean overrides consistent across flag, environment and file.
func TestResolveEffectiveLocalConfigProfileSources(t *testing.T) {
	for _, source := range []string{"environment", "flag"} {
		t.Run(source, func(t *testing.T) {
			t.Setenv("C8VOLT_ACTIVE_PROFILE", "env")
			t.Setenv("C8VOLT_APP_AUTOMATION", "false")
			t.Setenv("C8VOLT_APP_NO_ERR_CODES", "false")
			v := localConfigTestViper(t, "active_profile: base\nprofiles: {base: {app: {camunda_version: '8.8'}}, env: {app: {camunda_version: '8.9', automation: true, no_err_codes: true}}, flag: {app: {camunda_version: '8.10', automation: true, no_err_codes: true}}}")
			v.Set("config", "/test-owned/config.yaml")
			flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
			flags.String("profile", "", "")
			flags.Bool("automation", false, "")
			flags.Bool("no-err-codes", false, "")
			bindings := map[string]string{"active_profile": "profile", "app.automation": "automation", "app.no_err_codes": "no-err-codes"}
			for key, name := range bindings {
				require.NoError(t, v.BindPFlag(key, flags.Lookup(name)))
			}
			if source == "flag" {
				require.NoError(t, flags.Parse([]string{"--profile=flag", "--automation", "--no-err-codes"}))
			}
			cfg, err := ResolveEffectiveLocalConfig(v, func(key string) bool {
				name := bindings[key]
				return name != "" && flags.Lookup(name).Changed || HasEnvConfigByKey(key)
			}, func(profile, key string) bool { return v.InConfig("profiles." + profile + "." + key) })
			require.NoError(t, err)
			require.Equal(t, "/test-owned/config.yaml", cfg.Config)
			require.Len(t, cfg.Profiles, 3)
			wantProfile, wantVersion := "env", toolx.V89
			if source == "flag" {
				wantProfile, wantVersion = "flag", toolx.V810
			}
			require.Equal(t, wantProfile, cfg.ActiveProfile)
			require.Equal(t, wantVersion, cfg.App.CamundaVersion)
			require.Equal(t, source == "flag", cfg.App.Automation)
			require.Equal(t, source == "flag", cfg.App.NoErrCodes)
		})
	}
	t.Run("unknown environment profile", func(t *testing.T) {
		t.Setenv("C8VOLT_ACTIVE_PROFILE", "missing")
		_, err := resolveLocalConfigForTest(localConfigTestViper(t, "{}"))
		require.ErrorIs(t, err, ErrProfileNotFound)
	})
}
