package doctor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/blazium-games/blazium-cli/acp"
	"github.com/blazium-games/blazium-cli/codemode"
	"github.com/blazium-games/blazium-cli/hub"
	"github.com/blazium-games/blazium-cli/output"
	"github.com/blazium-games/blazium-cli/remote"
	"github.com/blazium-games/blazium-cli/skill"
	"github.com/spf13/cobra"
)

// Options wires shared CLI flags into doctor, list, ping, and activate commands.
type Options struct {
	Format *string
}

// CheckResult is one diagnostic item emitted by `blazium-cli doctor`.
type CheckResult struct {
	Name    string `json:"name"`
	Status  string `json:"status"` // ok | warn | fail
	Detail  string `json:"detail"`
	FixHint string `json:"fix_hint,omitempty"`
	Fixed   bool   `json:"fixed,omitempty"`
}

// Report is the structured output of `blazium-cli doctor`.
type Report struct {
	OK         bool                    `json:"ok"`
	ProjectDir string                  `json:"project_dir"`
	FixApplied bool                    `json:"fix_applied,omitempty"`
	Checks     []CheckResult           `json:"checks"`
	Instances  []remote.RemoteInstance `json:"instances"`
	Resolved   remote.ResolvedInstance `json:"resolved_instance"`
	Skills     []skill.AgentStatus     `json:"skills,omitempty"`
}

// RunDiagnostics runs the full Blazium platform health audit.
func RunDiagnostics(ctx context.Context, projectDir string, checkLive bool) Report {
	return RunDiagnosticsWithFix(ctx, projectDir, checkLive, false)
}

// RunDiagnosticsWithFix runs the full Blazium platform health audit and optionally repairs safe issues.
func RunDiagnosticsWithFix(ctx context.Context, projectDir string, checkLive bool, fix bool) Report {
	if strings.TrimSpace(projectDir) == "" {
		projectDir, _ = os.Getwd()
	}
	if abs, err := filepath.Abs(projectDir); err == nil {
		projectDir = abs
	}

	var checks []CheckResult
	allOK := true
	fixApplied := false
	add := func(name, status, detail, hint string) {
		if status == "fail" {
			allOK = false
		}
		checks = append(checks, CheckResult{
			Name:    name,
			Status:  status,
			Detail:  detail,
			FixHint: hint,
		})
	}
	addFixed := func(name, status, detail, hint string, fixed bool) {
		if status == "fail" {
			allOK = false
		}
		if fixed {
			fixApplied = true
		}
		checks = append(checks, CheckResult{
			Name:    name,
			Status:  status,
			Detail:  detail,
			FixHint: hint,
			Fixed:   fixed,
		})
	}

	// 1. Installed Blazium editors & dead registry entries
	hasCSharpProjects := false
	if hubFile, err := hub.Load(); err != nil {
		add("editors", "warn", "Could not read hub.json: "+err.Error(), "Run `blazium-cli install` to install a Blazium editor.")
	} else {
		deadEditors := 0
		var liveEditors []hub.Editor
		for _, ed := range hubFile.Editors {
			if _, stErr := os.Stat(ed.Path); stErr != nil {
				deadEditors++
			} else {
				liveEditors = append(liveEditors, ed)
			}
		}
		deadProjects := 0
		var liveProjects []hub.Project
		for _, p := range hubFile.Projects {
			meta := hub.InspectProjectMetadata(p.Path)
			if meta.MissingDir {
				deadProjects++
			} else {
				liveProjects = append(liveProjects, p)
				if meta.UsesCSharp {
					hasCSharpProjects = true
				}
			}
		}
		if fix && (deadEditors > 0 || deadProjects > 0) {
			hubFile.Editors = liveEditors
			hubFile.Projects = liveProjects
			if saveErr := hub.Save(hubFile); saveErr == nil {
				addFixed("registry_cleanup", "ok", fmt.Sprintf("Pruned %d dead editor(s) and %d missing project(s)", deadEditors, deadProjects), "", true)
			} else {
				add("registry_cleanup", "warn", "Failed to save cleaned hub.json: "+saveErr.Error(), "")
			}
		} else if deadEditors > 0 || deadProjects > 0 {
			add("registry_cleanup", "warn", fmt.Sprintf("Found %d missing editor path(s) and %d missing project folder(s)", deadEditors, deadProjects), "Run `blazium-cli doctor --fix` to prune stale entries.")
		} else {
			add("registry_cleanup", "ok", "All registered editors and projects exist on disk", "")
		}

		if len(hubFile.Editors) == 0 {
			add("editors", "warn", "No Blazium editors registered in hub.json", "Run `blazium-cli install` to install a Blazium editor.")
		} else {
			add("editors", "ok", fmt.Sprintf("%d Blazium editor(s) installed", len(hubFile.Editors)), "")
		}
	}

	// 1b. Developer tools: git, chauffeur, crash_reporter sidecar, .NET SDK (when C# projects exist)
	if gitPath, err := exec.LookPath("git"); err == nil {
		add("git", "ok", "git found at "+gitPath, "")
	} else {
		add("git", "warn", "git not found on PATH", "Install Git to enable project version control and Git clone in Hub.")
	}
	if chBin := strings.TrimSpace(os.Getenv("BLAZIUM_CHAUFFEUR_BIN")); chBin != "" && fileExists(chBin) {
		add("chauffeur", "ok", "chauffeur configured via BLAZIUM_CHAUFFEUR_BIN: "+chBin, "")
	} else if chPath, err := exec.LookPath("chauffeur"); err == nil {
		add("chauffeur", "ok", "chauffeur found at "+chPath, "")
	} else {
		add("chauffeur", "warn", "chauffeur (Blazium Games CLI) not found on PATH", "Install chauffeur from cdn.blazium.online or Hub Publish page to upload game builds.")
	}
	if crPath := hub.ResolveCrashReporterPath(""); crPath != "" {
		add("crash_reporter", "ok", "Crash reporter sidecar found at "+crPath, "")
	} else {
		add("crash_reporter", "warn", "Crash reporter sidecar not found", "Install via `blazium-cli update apply --product crash_reporter` or Editors -> Modify Components.")
	}
	if dotnetPath, err := exec.LookPath("dotnet"); err == nil {
		add("dotnet_sdk", "ok", ".NET SDK found at "+dotnetPath, "")
	} else if hasCSharpProjects {
		add("dotnet_sdk", "warn", "C# project(s) detected but `dotnet` SDK not found on PATH", "Install .NET 8 SDK to build C# / Mono Blazium projects.")
	}

	// 2. Runtime config directory / ACL writability check
	if cfgDir, err := os.UserConfigDir(); err == nil {
		blazDir := filepath.Join(cfgDir, "blazium")
		if mkErr := os.MkdirAll(blazDir, 0o755); mkErr != nil {
			add("runtime_acl", "fail", "Config directory not writable: "+mkErr.Error(), "Check permissions on "+blazDir)
		} else {
			probe := filepath.Join(blazDir, ".doctor-acl-probe")
			if wErr := os.WriteFile(probe, []byte("ok"), 0o600); wErr != nil {
				add("runtime_acl", "fail", "Cannot write to config directory: "+wErr.Error(), "Check ACL permissions on "+blazDir)
			} else {
				_ = os.Remove(probe)
				add("runtime_acl", "ok", "Config directory writable: "+blazDir, "")
			}
		}
	}

	// 3. Project configuration (project.godot / project.blazium)
	hasGodot := fileExists(filepath.Join(projectDir, "project.godot"))
	hasBlazium := fileExists(filepath.Join(projectDir, "project.blazium"))
	if hasGodot || hasBlazium {
		if prof, err := hub.LoadProjectProfile(projectDir); err == nil {
			add("project_config", "ok", fmt.Sprintf("Project %q (JustAMCP=%v, remote_control=%v)", prof.Name, prof.JustAMCP.Present, prof.RemoteControl.Present), "")
		} else {
			add("project_config", "warn", "Project file found but profile read failed: "+err.Error(), "")
		}
	} else {
		add("project_config", "warn", "No project.godot or project.blazium in "+projectDir, "Pass --project-dir <path> to audit a specific Blazium project.")
	}

	// 4. Skill drift across configured coding clients
	skillsList, err := skill.ListAgents(skill.InstallOptions{
		Scope:      "project",
		Interface:  "mcp",
		ProjectDir: projectDir,
	})
	if err != nil {
		add("skills", "warn", "Skill inspection error: "+err.Error(), "")
	} else {
		installed, drifted, outdated, mcpWired := 0, 0, 0, 0
		for _, a := range skillsList {
			switch a.Status {
			case "installed":
				installed++
			case "drifted":
				drifted++
			case "outdated":
				outdated++
			}
			if a.MCPConfigured {
				mcpWired++
			}
		}
		if drifted > 0 {
			add("skills", "warn", fmt.Sprintf("installed=%d drifted=%d outdated=%d mcp_configured=%d", installed, drifted, outdated, mcpWired), "Run `blazium-cli skill install` to reconcile drifted skills.")
		} else {
			add("skills", "ok", fmt.Sprintf("installed=%d outdated=%d mcp_configured=%d (%d agents tracked)", installed, outdated, mcpWired, len(skillsList)), "")
		}
	}

	// 5. ACP preset availability on PATH
	var foundACP []string
	for _, p := range acp.BuiltinPresets() {
		if p.Command == "" {
			continue
		}
		if _, err := exec.LookPath(p.Command); err == nil {
			foundACP = append(foundACP, p.Name)
		}
	}
	if len(foundACP) > 0 {
		add("acp_agents", "ok", "Available ACP agent presets on PATH: "+strings.Join(foundACP, ", "), "")
	} else {
		add("acp_agents", "warn", "No built-in ACP agent CLI found on PATH", "Install @agentclientprotocol/claude-agent-acp, codex-acp, opencode, or gemini, or pass --command to `blazium-cli acp run`.")
	}

	// 6. Live instances + deterministic 6-step resolution + live MCP/remote ping
	cliCfg, _, _ := remote.PruneDeadInstances(nil)
	live := cliCfg.Remote.Instances
	resolved, _ := remote.ResolveInstanceDeterministic(remote.ResolveInput{
		ProjectDir: projectDir,
		CWD:        projectDir,
	}, live)

	if checkLive {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		mcpCfg := codemode.DefaultClientConfig()
		mcpCfg.Endpoint = resolved.MCPEndpoint
		mcpCfg.Token = resolved.Token
		mcpCfg.Timeout = 2 * time.Second
		mcpCfg.MaxRetries = 0
		client := codemode.NewMCPClient(mcpCfg)
		if err := client.EnsureConnected(pingCtx); err == nil {
			add("mcp_live_ping", "ok", fmt.Sprintf("Live JustAMCP reachable at %s (%s)", resolved.MCPEndpoint, resolved.Source), "")
		} else if output.ExitCodeForError(err) == output.ExitDenied {
			add("mcp_live_ping", "warn", err.Error(), "Use the current editor’s MCP configuration for this session.")
		} else {
			add("mcp_live_ping", "warn", fmt.Sprintf("No live JustAMCP at %s (%s)", resolved.MCPEndpoint, resolved.Source), "Start the editor with `blazium-cli open <project>` or `blazium-cli load <project> --headless --wait`.")
		}
	}

	redactInstanceTokens(live, &resolved)
	return Report{
		OK:         allOK,
		ProjectDir: projectDir,
		FixApplied: fixApplied,
		Checks:     checks,
		Instances:  live,
		Resolved:   resolved,
		Skills:     skillsList,
	}
}

// Only sanitize the in-memory diagnostic view, after completing live checks.
// Never save the redacted view as the registry.
func redactInstanceTokens(instances []remote.RemoteInstance, resolved *remote.ResolvedInstance) {
	for i := range instances {
		instances[i].RemoteToken = ""
	}
	resolved.Token = ""
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// AddCommands registers top-level `doctor`, `list`, `ping`, and `activate` commands.
func AddCommands(rootCmd *cobra.Command, opts Options) {
	formatOf := func() string {
		if opts.Format != nil {
			return *opts.Format
		}
		return "human"
	}

	// doctor
	var projectDir string
	var noPing bool
	var doFix bool
	doctorCmd := &cobra.Command{
		Use:   "doctor",
		Short: "Diagnose Blazium editors, ACLs, project config, skill drift, MCP, and ACP health",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			rep := RunDiagnosticsWithFix(cmd.Context(), projectDir, !noPing, doFix)
			if err := output.Write(formatOf(), rep); err != nil {
				return err
			}
			if !rep.OK {
				return &output.ExitErrorWithCode{Code: output.ExitError, Err: fmt.Errorf("doctor reported failing checks")}
			}
			return nil
		},
	}
	doctorCmd.Flags().StringVar(&projectDir, "project-dir", "", "Project directory to audit (defaults to CWD)")
	doctorCmd.Flags().BoolVar(&noPing, "no-ping", false, "Skip live JustAMCP/remote network ping")
	doctorCmd.Flags().BoolVar(&doFix, "fix", false, "Automatically repair safe issues (prune missing editors/projects, clean stale locks)")

	// list (active Blazium editor instances)
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List active Blazium Editor instances and show deterministic target selection",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := remote.PruneDeadInstances(nil)
			if err != nil {
				return err
			}
			cwd, _ := os.Getwd()
			resolved, _ := remote.ResolveInstanceDeterministic(remote.ResolveInput{CWD: cwd}, cfg.Remote.Instances)
			redactInstanceTokens(cfg.Remote.Instances, &resolved)
			return output.Write(formatOf(), map[string]any{
				"count":     len(cfg.Remote.Instances),
				"instances": cfg.Remote.Instances,
				"resolved":  resolved,
			})
		},
	}

	// ping (live MCP / remote_control ping against deterministically resolved instance)
	var pingInstance, pingURL, pingToken string
	var pingTimeout time.Duration
	pingCmd := &cobra.Command{
		Use:   "ping",
		Short: "Ping a running Blazium Editor (JustAMCP and/or remote_control)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, _ := remote.PruneDeadInstances(nil)
			cwd, _ := os.Getwd()
			resolved, err := remote.ResolveInstanceDeterministic(remote.ResolveInput{
				ExplicitURL:   pingURL,
				ExplicitID:    pingInstance,
				ExplicitToken: pingToken,
				CWD:           cwd,
			}, cfg.Remote.Instances)
			if err != nil {
				return err
			}

			start := time.Now()
			ctx, cancel := context.WithTimeout(cmd.Context(), pingTimeout)
			defer cancel()

			mcpCfg := codemode.DefaultClientConfig()
			mcpCfg.Endpoint = resolved.MCPEndpoint
			mcpCfg.Token = resolved.Token
			mcpCfg.Timeout = pingTimeout
			mcpCfg.MaxRetries = 0
			mcpClient := codemode.NewMCPClient(mcpCfg)
			mcpErr := mcpClient.EnsureConnected(ctx)

			var remoteOK bool
			if resolved.RemotePort > 0 {
				rc := remote.NewClient(remote.Config{
					Host:    resolved.Host,
					Port:    resolved.RemotePort,
					Token:   resolved.Token,
					Timeout: pingTimeout,
				})
				if _, rErr := rc.Health(); rErr == nil {
					remoteOK = true
				}
			}

			if mcpErr != nil && !remoteOK {
				if output.ExitCodeForError(mcpErr) == output.ExitDenied {
					return mcpErr
				}
				return fmt.Errorf("no_instance: editor unreachable at %s (%s): %w", resolved.MCPEndpoint, resolved.Source, mcpErr)
			}

			return output.Write(formatOf(), map[string]any{
				"ok":          true,
				"mcp_ok":      mcpErr == nil,
				"remote_ok":   remoteOK,
				"endpoint":    resolved.MCPEndpoint,
				"instance_id": resolved.InstanceID,
				"source":      resolved.Source,
				"latency_ms":  time.Since(start).Milliseconds(),
			})
		},
	}
	pingCmd.Flags().StringVar(&pingInstance, "instance", "", "Target instance ID")
	pingCmd.Flags().StringVar(&pingURL, "url", "", "Explicit JustAMCP URL")
	pingCmd.Flags().StringVar(&pingToken, "token", "", "Optional bearer token")
	pingCmd.Flags().DurationVar(&pingTimeout, "timeout", 3*time.Second, "Ping timeout")

	// activate (pin active instance ID for this project workspace)
	var activateDir string
	activateCmd := &cobra.Command{
		Use:   "activate <instance-id>",
		Short: "Pin an active Blazium Editor instance ID in .blazium/active-instance",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := strings.ToUpper(strings.TrimSpace(args[0]))
			if activateDir == "" {
				activateDir, _ = os.Getwd()
			}
			cfg, _, _ := remote.PruneDeadInstances(nil)
			inst := remote.FindLiveByID(cfg.Remote.Instances, id)
			if inst == nil {
				return fmt.Errorf("no_instance: instance %q is not currently active", id)
			}
			if err := remote.SaveActiveInstance(activateDir, id); err != nil {
				return err
			}
			return output.Write(formatOf(), map[string]any{
				"ok":          true,
				"instance_id": id,
				"project_dir": activateDir,
				"marker_file": remote.ActiveInstanceFilePath(activateDir),
			})
		},
	}
	activateCmd.Flags().StringVar(&activateDir, "project-dir", "", "Directory where .blazium/active-instance is stored")

	rootCmd.AddCommand(doctorCmd, listCmd, pingCmd, activateCmd)
}
