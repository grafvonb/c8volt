// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/grafvonb/c8volt/c8volt/ferrors"
	"github.com/grafvonb/c8volt/c8volt/resource"
	"github.com/grafvonb/c8volt/embedded"
	"github.com/spf13/cobra"
)

var (
	flagEmbedDeployFileNames []string
	flagEmbedDeployAll       bool
	flagEmbedDeployWithRun   bool
)

var embedDeployCmd = &cobra.Command{
	Use:   "deploy",
	Short: "Deploy bundled BPMN fixtures",
	Long: "Deploy bundled BPMN fixtures.\n\n" +
		"Use `--all` for the configured Camunda version, or pass one or more `--file` names from `embed list`. " +
		"Full embedded paths from `embed list --with-paths` also work. " +
		"Add --run to start one process instance per deployed process definition. " +
		"--all-tenants is not supported because deployment requires one destination tenant.",
	Example: `  c8volt embed deploy --all
  c8volt embed deploy --file C810_SimpleUserTask.bpmn`,
	Aliases: []string{"dep"},
	Run: func(cmd *cobra.Command, args []string) {
		cli, log, cfg, err := NewCli(cmd)
		if err != nil {
			handleNewCliError(cmd, log, cfg, err)
		}

		all, err := embedded.List()
		if err != nil {
			ferrors.HandleAndExit(log, cfg.App.NoErrCodes, err)
		}
		var toDeploy []string
		switch {
		case flagEmbedDeployAll:
			toDeploy = embeddedFilesForCamundaVersion(all, cfg.App.CamundaVersion)
			if len(toDeploy) == 0 {
				ferrors.HandleAndExit(log, cfg.App.NoErrCodes, localPreconditionError(fmt.Errorf("no deployable embedded files found for Camunda version %q", cfg.App.CamundaVersion.String())))
			}
		case len(flagEmbedDeployFileNames) == 0:
			ferrors.HandleAndExit(log, cfg.App.NoErrCodes, missingDependentFlagsf("either --all or at least one --file is required"))
		default:
			for _, f := range flagEmbedDeployFileNames {
				resolved := f
				if !strings.ContainsAny(f, `/\`) {
					resolved = "processdefinitions/" + f
				}
				if !slices.Contains(all, resolved) {
					ferrors.HandleAndExit(log, cfg.App.NoErrCodes, invalidFlagValuef("embedded file %q not found, run command 'embed list' to see all available embedded files, no deployment done", f))
				}
				toDeploy = append(toDeploy, resolved)
			}
		}

		var units []resource.DeploymentUnitData
		for _, f := range toDeploy {
			data, err := fs.ReadFile(embedded.FS, f)
			if err != nil {
				ferrors.HandleAndExit(log, cfg.App.NoErrCodes, fmt.Errorf("read embedded %q: %w", f, err))
			}
			log.Debug(fmt.Sprintf("deploying embedded resource %q; tenant %s", f, cfg.App.ViewTenant()))
			units = append(units, resource.DeploymentUnitData{Name: f, Data: data})
		}

		// TODO (Adam): currently only deployment of process definitions is supported, extend to other resource types as needed
		tenantCtx := attachCreationTenantContext(cmd, cfg)
		renderTenantContext(cmd, tenantCtx)
		opts := collectOptions()
		deployProgress := newProcessDefinitionDeploySemanticProgress(cmd)
		opts = appendProcessDefinitionDeployProgressOptions(cmd, opts, deployProgress)
		pdds, err := cli.DeployProcessDefinition(cmd.Context(), units, opts...)
		deployProgress.Close()
		if err != nil {
			ferrors.HandleAndExit(log, cfg.App.NoErrCodes, fmt.Errorf("deploying embedded resource(s): %w", err))
		}
		attachTenantContext(cmd, withTenantContextEvidence(tenantCtx, processDefinitionDeploymentTenantIDs(pdds), 0))
		err = listProcessDefinitionDeploymentsView(cmd, pdds)
		if err != nil {
			ferrors.HandleAndExit(log, cfg.App.NoErrCodes, fmt.Errorf("rendering process definition deployment view: %w", err))
		}
		log.Debug(fmt.Sprintf("embedded resources deployed; count %d, tenant %s", len(pdds), cfg.App.ViewTenant()))

		if flagEmbedDeployWithRun {
			log.Debug(fmt.Sprintf("running pi for deployed pd; tenant %s", cfg.App.ViewTenant()))
			datas, err := buildRunProcessInstanceDatasFromDeployments(pdds, units, cfg.App.TargetTenant())
			if err != nil {
				ferrors.HandleAndExit(log, cfg.App.NoErrCodes, err)
			}
			_, err = cli.CreateProcessInstances(cmd.Context(), datas, opts...)
			if err != nil {
				ferrors.HandleAndExit(log, cfg.App.NoErrCodes, fmt.Errorf("%w: running process instance(s)", err))
			}
		}
	},
}

func init() {
	embedCmd.AddCommand(embedDeployCmd)
	fs := embedDeployCmd.Flags()
	fs.BoolVar(&flagNoWait, "no-wait", false, "return after deployment is accepted")
	fs.StringSliceVarP(&flagEmbedDeployFileNames, "file", "f", nil, "embedded filename(s) from embed list or full embedded paths (repeatable)")
	fs.BoolVar(&flagEmbedDeployAll, "all", false, "deploy all embedded files for the configured Camunda version")
	embedDeployCmd.MarkFlagsMutuallyExclusive("file", "all")

	fs.BoolVar(&flagEmbedDeployWithRun, "run", false, "start one process instance per deployed process definition")

	setAllTenantsSupport(embedDeployCmd, AllTenantsSupportRejectedConcreteDestination)
}
