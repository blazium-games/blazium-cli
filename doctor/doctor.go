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
}

// Report is the structured output of `blazium-cli doctor`.
type Report struct {
	OK         bool                     `json:"ok"`
	ProjectDir string                   `json:"project_dir"`
	Checks     []CheckResult            `json:"checks"`
	Instances  []remote.RemoteInstance  `json:"instances"`
	Resolved   remote.ResolvedInstance  `json:"resolved_instance"`
	Skills     []skill.AgentStatus      `json:"skills,omitempty"`
}

// RunDiagnostics runs the full Blazium platform health audit:
// editors, runtime ACLs / config permissions, project config, skill drift,
// MCP/ACP binaries & config, and live instance ping.
func RunDiagnostics(ctx context.Context, projectDir string, checkLive bool) Report {
	if strings.TrimSpace(projectDir) == "" {
		projectDir, _ = os.Getwd()
	}
	if abs, err := filepath.Abs(projectDir); err == nil {
		projectDir = abs
	}

	var checks []CheckResult
	allOK := true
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

	// 1. Installed Blazium editors
	if hubFile, err := hub.Load(); err != nil {
		add("editors", "warn", "Could not read hub.json: "+err.Error(), "Run `blazium-cli install` to install a Blazium editor.")
	} else if len(hubFile.Editors) == 0 {
		add("editors", "warn", "No Blazium editors registered in hub.json", "Run `blazium-cli install` to install a Blazium editor.")
	} else {
		add("editors", "ok", fmt.Sprintf("%d Blazium editor(s) installed", len(hubFile.Editors)), "")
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

	// 4. Skill drift across all 11 coding agents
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
			add("skills", "ok", fmt.Sprintf("installed=%d outdated=%d mcp_configured=%d (11 agents tracked)", installed, outdated, mcpWired), "")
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
		add("acp_agents", "warn", "No built-in ACP agent CLI found on PATH", "Install claude-code-acp, codex-acp, opencode, or gemini, or pass --command to `blazium-cli acp run`.")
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
		} else {
			add("mcp_live_ping", "warn", fmt.Sprintf("No live JustAMCP at %s (%s)", resolved.MCPEndpoint, resolved.Source), "Start the editor with `blazium-cli open <project>` or `blazium-cli load <project> --headless --wait`.")
		}
	}

	return Report{
		OK:         allOK,
		ProjectDir: projectDir,
		Checks:     checks,
		Instances:  live,
		Resolved:   resolved,
		Skills:     skillsList,
	}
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
	doctorCmd := &cobra.Command{
		Use:   "doctor",
		Short: "Diagnose Blazium editors, ACLs, project config, skill drift, MCP, and ACP health",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			rep := RunDiagnostics(cmd.Context(), projectDir, !noPing)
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
				return fmt.Errorf("no_instance: editor unreachable at %s (%s): %w", resolved.MCPEndpoint, resolved.Source, mcpErr)
			}

			return output.Write(formatOf(), map[string]any{
				"ok":           true,
				"mcp_ok":       mcpErr == nil,
				"remote_ok":    remoteOK,
				"endpoint":     resolved.MCPEndpoint,
				"instance_id":  resolved.InstanceID,
				"source":       resolved.Source,
				"latency_ms":   time.Since(start).Milliseconds(),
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
