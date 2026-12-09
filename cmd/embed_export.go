// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/grafvonb/c8volt/c8volt/ferrors"
	"github.com/grafvonb/c8volt/config"
	"github.com/grafvonb/c8volt/embedded"
	"github.com/grafvonb/c8volt/toolx/logging"
	"github.com/spf13/cobra"
)

var (
	flagEmbedExportFileNames []string // may contain exact names or globs
	flagEmbedExportOut       string
	flagEmbedExportAll       bool
)

var embedExportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export bundled BPMN fixtures to local files",
	Long: "Export bundled BPMN fixtures to local files.\n\n" +
		"Use --all for the configured Camunda version, or repeat --file with exact names or quoted globs.\n" +
		"Runs locally without authentication or a gateway connection; remote-only settings are ignored.\n" +
		"Configuration must still be readable, with a valid profile, Camunda version, and logging settings.",
	Example: `  c8volt embed export --all --out ./fixtures
  c8volt embed export --file 'processdefinitions/C810_*.bpmn' --out ./fixtures
  c8volt embed export --file processdefinitions/<embedded-process>.bpmn --out ./fixtures`,
	Aliases:    []string{"exp", "extract"},
	SuggestFor: []string{"exprot", "exrpot", "exract", "extrat"},
	Run: func(cmd *cobra.Command, args []string) {
		log, _ := logging.FromContext(cmd.Context())
		cfg, err := config.FromContext(cmd.Context())
		if err != nil {
			handleBootstrapError(cmd, err)
		}
		all, err := embedded.List()
		if err != nil {
			ferrors.HandleAndExit(log, cfg.App.NoErrCodes, err)
		}
		// index for case-insensitive exact lookups: lower -> canonical
		index := make(map[string]string, len(all))
		for _, a := range all {
			index[strings.ToLower(a)] = a
		}
		var toExport []string
		switch {
		case flagEmbedExportAll:
			toExport = embeddedFilesForCamundaVersion(all, cfg.App.CamundaVersion)
			if len(toExport) == 0 {
				ferrors.HandleAndExit(log, cfg.App.NoErrCodes, localPreconditionError(fmt.Errorf("no exportable embedded files found for Camunda version %q", cfg.App.CamundaVersion.String())))
			}
		case len(flagEmbedExportFileNames) == 0:
			ferrors.HandleAndExit(log, cfg.App.NoErrCodes, missingDependentFlagsf("either --all or at least one --file is required"))
		default:
			seen := make(map[string]struct{})
			matchFound := false
			for _, f := range flagEmbedExportFileNames {
				if embedExportContainsGlob(f) {
					pat := strings.ToLower(f) // case-insensitive
					for _, cand := range all {
						ok, err := path.Match(pat, strings.ToLower(cand))
						if err != nil {
							ferrors.HandleAndExit(log, cfg.App.NoErrCodes, invalidFlagValuef("invalid pattern %q: %v", f, err))
						}
						if ok {
							if _, dup := seen[cand]; !dup {
								seen[cand] = struct{}{}
								toExport = append(toExport, cand)
								matchFound = true
							}
						}
					}
				} else {
					// exact, case-insensitive
					if canon, ok := index[strings.ToLower(f)]; ok {
						if _, dup := seen[canon]; !dup {
							seen[canon] = struct{}{}
							toExport = append(toExport, canon)
						}
					} else {
						ferrors.HandleAndExit(log, cfg.App.NoErrCodes, invalidFlagValuef("embedded file %q not found (case-insensitive); run 'embed list' to see all files", f))
					}
				}
			}
			if embedExportAllAreGlobs(flagEmbedExportFileNames) && !matchFound {
				ferrors.HandleAndExit(log, cfg.App.NoErrCodes, invalidFlagValuef("pattern(s) %v matched no embedded files; have you forgotten to quote them in the shell, or provide a pattern for folder like '*/*.bpmn'?", flagEmbedExportFileNames))
			}
		}
		sort.Strings(toExport)
		outBase := flagEmbedExportOut
		if outBase == "" {
			outBase = "."
		}
		var exported int
		for _, vpath := range toExport {
			data, err := fs.ReadFile(embedded.FS, vpath)
			if err != nil {
				ferrors.HandleAndExit(log, cfg.App.NoErrCodes, fmt.Errorf("read embedded %q: %w", vpath, err))
			}
			dst := filepath.Clean(filepath.Join(outBase, vpath))
			dir := filepath.Dir(dst)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				ferrors.HandleAndExit(log, cfg.App.NoErrCodes, fmt.Errorf("create dir %q: %w", dir, err))
			}
			if !flagForce {
				if info, err := os.Stat(dst); err == nil && info.Mode().IsRegular() {
					ferrors.HandleAndExit(log, cfg.App.NoErrCodes, fmt.Errorf("destination file %q exists; use --force to overwrite", dst))
				}
			}
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				ferrors.HandleAndExit(log, cfg.App.NoErrCodes, fmt.Errorf("write %q: %w", dst, err))
			}
			log.Debug(fmt.Sprintf("exported %q > %q", vpath, dst))
			exported++
		}
		log.Info(fmt.Sprintf("exported %d embedded resource(s) to %q", exported, filepath.Clean(outBase)))
	},
}

func init() {
	embedCmd.AddCommand(embedExportCmd)
	embedExportCmd.Flags().StringSliceVarP(&flagEmbedExportFileNames, "file", "f", nil, "embedded file(s) or a glob pattern to export (repeatable, quote patterns in the shell like zsh)")
	embedExportCmd.Flags().StringVarP(&flagEmbedExportOut, "out", "o", ".", "output base directory")
	embedExportCmd.Flags().BoolVar(&flagForce, "force", false, "overwrite if destination file exists")
	embedExportCmd.Flags().BoolVar(&flagEmbedExportAll, "all", false, "export all embedded files for the configured Camunda version")
}

func embedExportContainsGlob(s string) bool {
	return strings.ContainsAny(s, "*?[")
}

func embedExportAllAreGlobs(items []string) bool {
	if len(items) == 0 {
		return false
	}
	for _, it := range items {
		if !embedExportContainsGlob(it) {
			return false
		}
	}
	return true
}
