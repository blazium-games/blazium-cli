package skill

import (
	"fmt"
	"github.com/blazium-games/blazium-cli/output"
	"github.com/spf13/cobra"
	"strings"
)

// Options wires global CLI format into skill commands.
type Options struct {
	Format *string
}

// NewCommand creates the `blazium-cli skill` command tree.
func NewCommand(opts Options) *cobra.Command {
	var ids []string
	for _, target := range AllAgents() {
		ids = append(ids, target.ID)
	}
	skillCmd := &cobra.Command{
		Use:   "skill",
		Short: "Install, verify, and configure Blazium AI agent skills, MCP, and ACP",
		Long:  fmt.Sprintf("Manage Blazium Engine skills, MCP connections and ACP IDE bridges for %d clients.\nClients: %s.\nUse skill list to see paths. A blank MCP path means this scope is unavailable.\nFor editor access, provide BLAZIUM_MCP_TOKEN in the client environment and use stdio.\nEditor setup: https://blazium.app/connectors\nStore and player OAuth: https://docs.blazium.games/docs/connectors", len(ids), strings.Join(ids, ", ")),
	}

	formatOf := func() string {
		if opts.Format != nil {
			return *opts.Format
		}
		return "human"
	}

	// list
	var listOpts InstallOptions
	listCmd := &cobra.Command{
		Use:   "list",
		Short: fmt.Sprintf("List %d coding clients with installation, drift, and MCP status", len(ids)),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			agents, err := ListAgents(listOpts)
			if err != nil {
				return err
			}
			return output.Write(formatOf(), map[string]any{
				"ok":        true,
				"scope":     listOpts.Scope,
				"interface": listOpts.Interface,
				"agents":    agents,
			})
		},
	}
	bindInstallFlags(listCmd, &listOpts)

	// install
	var installOpts InstallOptions
	var installAgent string
	installCmd := &cobra.Command{
		Use:   "install",
		Short: "Atomically install rendered Blazium skills for one or all coding agents",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			installed, err := InstallAgent(installAgent, installOpts)
			if err != nil {
				return err
			}
			return output.Write(formatOf(), map[string]any{
				"ok":        true,
				"scope":     installOpts.Scope,
				"interface": installOpts.Interface,
				"installed": installed,
			})
		},
	}
	bindInstallFlags(installCmd, &installOpts)
	installCmd.Flags().StringVar(&installAgent, "agent", "all", "Target agent ID (or 'all')")

	// remove
	var removeOpts InstallOptions
	var removeAgent string
	removeCmd := &cobra.Command{
		Use:   "remove",
		Short: "Remove installed Blazium skills for one or all coding agents",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			removed, err := RemoveAgent(removeAgent, removeOpts)
			if err != nil {
				return err
			}
			return output.Write(formatOf(), map[string]any{
				"ok":      true,
				"scope":   removeOpts.Scope,
				"removed": removed,
			})
		},
	}
	bindInstallFlags(removeCmd, &removeOpts)
	removeCmd.Flags().StringVar(&removeAgent, "agent", "all", "Target agent ID (or 'all')")

	// mcp-setup
	var mcpOpts InstallOptions
	var mcpAgent, mcpTransport, mcpURL string
	mcpSetupCmd := &cobra.Command{
		Use:   "mcp-setup",
		Short: "Surgically configure Blazium MCP (stdio Code-Mode or direct HTTP) for a coding agent",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := SetupMCP(mcpAgent, mcpTransport, mcpURL, mcpOpts)
			if err != nil {
				return err
			}
			return output.Write(formatOf(), res)
		},
	}
	bindInstallFlags(mcpSetupCmd, &mcpOpts)
	mcpSetupCmd.Flags().StringVar(&mcpAgent, "agent", "claude", "Target agent ID")
	mcpSetupCmd.Flags().StringVar(&mcpTransport, "transport", "stdio", "MCP transport: stdio (blazium-cli mcp) or http (direct JustAMCP)")
	mcpSetupCmd.Flags().StringVar(&mcpURL, "url", "http://127.0.0.1:6506/mcp", "HTTP endpoint URL when --transport=http")

	// mcp-remove
	var mcpRmOpts InstallOptions
	var mcpRmAgent string
	mcpRemoveCmd := &cobra.Command{
		Use:   "mcp-remove",
		Short: "Remove Blazium MCP configuration for a coding agent",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := RemoveMCP(mcpRmAgent, mcpRmOpts)
			if err != nil {
				return err
			}
			return output.Write(formatOf(), res)
		},
	}
	bindInstallFlags(mcpRemoveCmd, &mcpRmOpts)
	mcpRemoveCmd.Flags().StringVar(&mcpRmAgent, "agent", "claude", "Target agent ID")

	// acp-setup
	var acpOpts InstallOptions
	var acpIDE, acpAgent string
	acpSetupCmd := &cobra.Command{
		Use:   "acp-setup",
		Short: "Configure an ACP IDE (Zed, JetBrains, Neovim, VS Code, Blazium) to launch Blazium ACP proxy",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := SetupACP(acpIDE, acpAgent, acpOpts)
			if err != nil {
				return err
			}
			return output.Write(formatOf(), res)
		},
	}
	bindInstallFlags(acpSetupCmd, &acpOpts)
	acpSetupCmd.Flags().StringVar(&acpIDE, "ide", "zed", "Target ACP IDE: zed, jetbrains, neovim, vscode, blazium")
	acpSetupCmd.Flags().StringVar(&acpAgent, "agent", "claude", "Downstream ACP agent preset or executable")

	skillCmd.AddCommand(listCmd, installCmd, removeCmd, mcpSetupCmd, mcpRemoveCmd, acpSetupCmd)
	return skillCmd
}

func bindInstallFlags(cmd *cobra.Command, opts *InstallOptions) {
	cmd.Flags().StringVar(&opts.Scope, "scope", "project", "Target scope: project or global")
	cmd.Flags().StringVar(&opts.Interface, "interface", "mcp", "Skill interface rendering: mcp, cli, or direct")
	cmd.Flags().StringVar(&opts.ProjectDir, "project-dir", "", "Blazium project directory (defaults to current directory)")
	cmd.Flags().StringVar(&opts.SourceDir, "source", "", "Optional directory of source SKILL.md files to render")
}
