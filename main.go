package main

import (
	_ "embed"
	"os"
	"strings"

	"github.com/blazium-games/blazium-cli/acp"
	"github.com/blazium-games/blazium-cli/codemode"
	"github.com/blazium-games/blazium-cli/deploy"
	"github.com/blazium-games/blazium-cli/doctor"
	"github.com/blazium-games/blazium-cli/games"
	"github.com/blazium-games/blazium-cli/hub"
	"github.com/blazium-games/blazium-cli/output"
	"github.com/blazium-games/blazium-cli/remote"
	"github.com/blazium-games/blazium-cli/skill"
	upd "github.com/blazium-games/blazium-cli/update"
	"github.com/blazium-games/blazium-cli/upgrade"

	"github.com/spf13/cobra"
)

// BlaziumGamesAppID is the registered Blazium Games application UID for Blazium CLI.
const BlaziumGamesAppID = "d19f6bd0-78ee-4e6b-83f3-c95a890b0d9b"

//go:embed data/cliBuild.txt
var CLIBUILD string

//go:embed data/defaultEngineBuild.txt
var DEFAULTBUILD string

func main() {
	remote.ClearUnexpandedEditorEnv()
	var format string
	var quiet bool
	var jsonFlag bool
	version := strings.TrimSpace(CLIBUILD)

	rootCmd := &cobra.Command{
		Use:     "blazium-cli <command>",
		Short:   "Blazium CLI — install editors, manage projects, remote control, deploy",
		Version: version,
		Long: `Command-line interface for Blazium editors and projects.

Hub commands:
  install, uninstall, editors, install-path, templates, open, load, run, project-manager, projects, upgrade, update

Templates:
  templates list|download|path  (individual files, platform sets, runtime, full .tpz)

Updates:
  update check|apply  (cli, hub, crash_reporter, toolchain, editor, templates check; apply cli/hub/crash_reporter/toolchain)

Info:
  version  (print CLI build version; also --version)

Remote control (running editor):
  remote status|list|exec|eval|logs|debugger|failed-run|autowork|instances|config|enable|doctor

Deploy (stores):
  deploy tools|steam|itch|google-play|app-store|epic|gog|microsoft-store|
         galaxy-store|appgallery|amazon|nexus-mods|stove|aptoide|altstore|meta|poki|
         nimble-fox|sidequest|snap|xbox|gumroad|fourthwall|indiegala|game-jolt|
         viverse|reddit|facebook-instant|telegram|line|wechat|douyin|tiktok|meituan|
         alipay|bilibili|zalo|oppo

Games service (formerly chauffeur):
  games build|addfiles|genbuild|addchangelog|setfiles

Configuration:
  Editors/projects: %APPDATA%\blazium\hub.json (Windows) or ~/.config/blazium/hub.json
  CLI prefs:        %APPDATA%\blazium\cli.json / ~/.config/blazium/cli.json`,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			output.ResetErrorWritten()
			resolved, jsonQuiet := output.ResolveFormat(format, jsonFlag)
			format = resolved
			if jsonQuiet {
				quiet = true
			}
			output.Quiet = quiet
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	rootCmd.PersistentFlags().StringVar(&format, "format", "human", "Output format: human, json, tsv, table, or markdown")
	rootCmd.PersistentFlags().BoolVar(&jsonFlag, "json", false, "Emit JSON on stdout (shorthand for --format json; implies --quiet)")
	rootCmd.PersistentFlags().BoolVar(&quiet, "quiet", false, "Suppress warnings and non-fatal notices")

	resolveMCPSession := func(instanceFlag string) (string, string) {
		cfg, _, _ := remote.PruneDeadInstances(nil)
		cwd, _ := os.Getwd()
		res, err := remote.ResolveInstanceDeterministic(remote.ResolveInput{
			ExplicitID: instanceFlag,
			CWD:        cwd,
		}, cfg.Remote.Instances)
		if err != nil {
			return "", ""
		}
		return res.MCPEndpoint, res.Token
	}

	hub.AddCommands(rootCmd, hub.Options{
		DefaultRelease: strings.TrimSpace(DEFAULTBUILD),
		Format:         &format,
		Quiet:          &quiet,
	})
	codemode.AddCommands(rootCmd, codemode.Options{
		Version:        version,
		Format:         &format,
		ResolveSession: resolveMCPSession,
	})
	acp.AddCommands(rootCmd, acp.Options{
		Format:         &format,
		ResolveSession: resolveMCPSession,
	})
	rootCmd.AddCommand(skill.NewCommand(skill.Options{
		Format: &format,
	}))
	doctor.AddCommands(rootCmd, doctor.Options{
		Format: &format,
	})
	rootCmd.AddCommand(upgrade.NewCommand(upgrade.Options{
		CurrentVersion: version,
		Format:         &format,
	}))
	rootCmd.AddCommand(upd.NewCommand(upd.Options{
		CLIVersion: version,
		Format:     &format,
	}))
	rootCmd.AddCommand(remote.NewCommand(remote.Options{
		Format: &format,
		Quiet:  &quiet,
	}))
	rootCmd.AddCommand(deploy.NewCommand(deploy.Options{
		Format: &format,
	}))
	rootCmd.AddCommand(games.NewCommand(games.Options{
		Format: &format,
	}))
	rootCmd.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print blazium-cli version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return output.Write(format, map[string]any{"version": version})
		},
	})

	if err := rootCmd.Execute(); err != nil {
		if !output.ErrorWritten() {
			output.ErrorJSON(format, err)
		}
		os.Exit(output.ExitCodeForError(err))
	}
}
