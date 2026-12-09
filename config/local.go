// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"fmt"

	"github.com/grafvonb/c8volt/toolx"
	"github.com/spf13/viper"
)

// localAppConfig deliberately excludes remote paging, backoff and tenant fields
// so malformed remote values never enter the local decoder.
type localAppConfig struct {
	CamundaVersion toolx.CamundaVersion `mapstructure:"camunda_version"`
	Automation     bool                 `mapstructure:"automation"`
	NoErrCodes     bool                 `mapstructure:"no_err_codes"`
}

// app maps the consumed projection into the existing command-context model.
func (a localAppConfig) app() App {
	return App{CamundaVersion: a.CamundaVersion, Automation: a.Automation, NoErrCodes: a.NoErrCodes}
}

// ResolveEffectiveLocalConfig resolves only embedded-resource selection and
// reporting settings. Remote fields are not decoded, normalized or validated.
// Source binding, profile precedence and explicit-key semantics match the full
// resolver; the caller remains responsible for reading/parsing the source file.
func ResolveEffectiveLocalConfig(
	v *viper.Viper,
	hasHigherPrecedenceSource func(string) bool,
	isProfileKeyConfigured func(activeProfile string, key string) bool,
) (*Config, error) {
	v.AllowEmptyEnv(true)
	BindConfigEnvVars(v)
	var local struct {
		Config        string         `mapstructure:"config"`
		App           localAppConfig `mapstructure:"app"`
		Log           Log            `mapstructure:"log"`
		ActiveProfile string         `mapstructure:"active_profile"`
		Profiles      map[string]struct {
			App localAppConfig `mapstructure:"app"`
		} `mapstructure:"profiles"`
	}
	if err := v.Unmarshal(&local); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	base := &Config{Config: local.Config, App: local.App.app(), Log: local.Log, ActiveProfile: local.ActiveProfile}
	if local.Profiles != nil {
		base.Profiles = make(map[string]Profile, len(local.Profiles))
		for name, profile := range local.Profiles {
			base.Profiles[name] = Profile{App: profile.App.app()}
		}
	}
	cfg, err := base.withProfileOverlay(hasHigherPrecedenceSource, isProfileKeyConfigured)
	if err != nil {
		return nil, fmt.Errorf("apply profile: %w", err)
	}
	configured := newConfigKeyRegistry(v, cfg.ActiveProfile, hasHigherPrecedenceSource, isProfileKeyConfigured)
	if err := cfg.App.normalizeCamundaVersion(configured); err != nil {
		return nil, fmt.Errorf("normalize config: app: %w", err)
	}
	if cfg.App.CamundaVersion == "" {
		return nil, fmt.Errorf("app.camunda_version must not be empty")
	}
	cfg.Log.Normalize()
	if err := cfg.Log.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}
