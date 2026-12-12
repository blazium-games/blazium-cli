package acp

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/blazium-games/blazium-cli/output"
	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/spf13/cobra"
)

// Options wires CLI global formatting and session discovery into ACP commands.
type Options struct {
	Format         *string
	ResolveSession func(instanceFlag string) (endpoint string, token string)
}

// AddCommands registers `acp` (`proxy`, `run`, `presets`, `manifest`) and top-level alias `agent`.
func AddCommands(rootCmd *cobra.Command, opts Options) {
	acpCmd := &cobra.Command{
		Use:   "acp",
		Short: "Agent Client Protocol (ACP) transparent proxy and headless runner",
		Long: `Bridge any ACP IDE/editor or headless CI pipeline to any ACP agent with automatic
Blazium Code-Mode MCP injection, modes, slash commands, and workspace security.`,
	}

	runCmd := newRunCommand("run", opts)
	acpCmd.AddCommand(
		newProxyCommand(opts),
		runCmd,
		newPresetsCommand(opts),
		newManifestCommand(opts),
	)
	rootCmd.AddCommand(acpCmd)

	// Top-level convenience alias: `blazium-cli agent ...`
	agentCmd := newRunCommand("agent", opts)
	agentCmd.Short = "Run a headless ACP coding agent against this Blazium project (alias for 'acp run')"
	rootCmd.AddCommand(agentCmd)
}

func newProxyCommand(opts Options) *cobra.Command {
	var (
		cwd          string
		instance     string
		mcpURL       string
		mcpToken     string
		manifestPath string
		policyStr    string
		readOnly     bool
		noEval       bool
		allowQuit    bool
		noInjectMCP  bool
	)
	cmd := &cobra.Command{
		Use:   "proxy -- <agent-command> [agent-args...]",
		Short: "Transparent ACP middleware proxy injecting Blazium MCP, modes, and security policy",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			policy, err := ParsePermissionPolicy(policyStr)
			if err != nil {
				return err
			}
			if cwd == "" {
				cwd, _ = os.Getwd()
			}
			ep, tok := mcpURL, mcpToken
			if opts.ResolveSession != nil && ep == "" {
				ep, tok = opts.ResolveSession(instance)
			}
			cfg := ProxyConfig{
				WorkspaceRoot:  cwd,
				MCPEndpoint:    ep,
				MCPToken:       tok,
				Policy:         policy,
				ReadOnly:       readOnly,
				NoEval:         noEval,
				AllowQuit:      allowQuit,
				Manifest:       LoadManifest(manifestPath, cwd),
				InjectCodeMode: !noInjectMCP,
			}
			return RunProxyProcess(cmd.Context(), cfg, args[0], args[1:], os.Stdin, os.Stdout)
		},
	}
	cmd.Flags().StringVar(&cwd, "cwd", "", "Workspace root directory (defaults to current working directory)")
	cmd.Flags().StringVar(&instance, "instance", "", "Target Blazium instance ID or project path")
	cmd.Flags().StringVar(&mcpURL, "url", os.Getenv("BLAZIUM_MCP_URL"), "Blazium JustAMCP HTTP endpoint")
	cmd.Flags().StringVar(&mcpToken, "token", os.Getenv("BLAZIUM_MCP_TOKEN"), "Optional bearer token for JustAMCP HTTP auth")
	cmd.Flags().StringVar(&manifestPath, "manifest", "", "Path to acp/manifest.json")
	cmd.Flags().StringVar(&policyStr, "policy", "auto-safe", "Permission policy: auto-safe, auto-all, read-only, deny-all")
	cmd.Flags().BoolVar(&readOnly, "read-only", false, "Enforce read-only mode on proxy & injected MCP")
	cmd.Flags().BoolVar(&noEval, "no-eval", false, "Block expression eval tools in injected MCP")
	cmd.Flags().BoolVar(&allowQuit, "allow-quit", false, "Permit editor quit tools in injected MCP")
	cmd.Flags().BoolVar(&noInjectMCP, "no-inject-mcp", false, "Disable automatic Blazium Code-Mode MCP injection")
	return cmd
}

func newRunCommand(use string, opts Options) *cobra.Command {
	var (
		preset       string
		customCmd    string
		customArgs   []string
		cwd          string
		instance     string
		mcpURL       string
		mcpToken     string
		manifestPath string
		policyStr    string
		mode         string
		promptText   string
		readOnly     bool
		noEval       bool
		allowQuit    bool
		noInjectMCP  bool
		autowork     bool
		checkCmd     string
		maxIters     int
		timeout      time.Duration
	)
	cmd := &cobra.Command{
		Use:   use + " [prompt]",
		Short: "Run a headless ACP client against an agent preset with Blazium MCP & autowork support",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && promptText == "" {
				promptText = args[0]
			}
			if strings.TrimSpace(promptText) == "" {
				return fmt.Errorf("validation: provide a prompt as positional argument or via --prompt")
			}
			policy, err := ParsePermissionPolicy(policyStr)
			if err != nil {
				return err
			}
			if cwd == "" {
				cwd, _ = os.Getwd()
			}
			absCwd, err := filepath.Abs(cwd)
			if err == nil {
				cwd = absCwd
			}
			bin, binArgs, err := ResolvePreset(preset, customCmd, customArgs)
			if err != nil {
				return err
			}

			ep, tok := mcpURL, mcpToken
			if opts.ResolveSession != nil && ep == "" {
				ep, tok = opts.ResolveSession(instance)
			}

			runCtx := cmd.Context()
			var cancel context.CancelFunc
			if timeout > 0 {
				runCtx, cancel = context.WithTimeout(runCtx, timeout)
				defer cancel()
			}

			proc := exec.CommandContext(runCtx, bin, binArgs...)
			proc.Dir = cwd
			proc.Env = FilterEnv(os.Environ(), nil)
			proc.Stderr = os.Stderr

			childIn, err := proc.StdinPipe()
			if err != nil {
				return fmt.Errorf("create stdin pipe: %w", err)
			}
			childOut, err := proc.StdoutPipe()
			if err != nil {
				return fmt.Errorf("create stdout pipe: %w", err)
			}
			if err := proc.Start(); err != nil {
				return fmt.Errorf("start ACP agent %q: %w", bin, err)
			}
			defer func() {
				_ = childIn.Close()
				if proc.Process != nil {
					_ = proc.Process.Kill()
				}
				_ = proc.Wait()
			}()

			format := "human"
			if opts.Format != nil {
				format = *opts.Format
			}
			var streamOut *os.File
			if strings.ToLower(format) == "human" {
				streamOut = os.Stdout
			}

			client := NewHeadlessClient(RunnerConfig{
				WorkspaceRoot:  cwd,
				MCPEndpoint:    ep,
				MCPToken:       tok,
				Policy:         policy,
				Mode:           mode,
				ReadOnly:       readOnly,
				NoEval:         noEval,
				AllowQuit:      allowQuit,
				InjectCodeMode: !noInjectMCP,
				Manifest:       LoadManifest(manifestPath, cwd),
				OutputWriter:   streamOut,
			})
			conn := acpsdk.NewClientSideConnection(client, childIn, childOut)

			var check AutoworkCheck
			iters := 1
			if autowork {
				iters = maxIters
				if iters <= 0 {
					iters = 3
				}
				if strings.TrimSpace(checkCmd) != "" {
					fields := strings.Fields(checkCmd)
					check = func(ctx context.Context, iter int) (bool, string) {
						c := exec.CommandContext(ctx, fields[0], fields[1:]...)
						c.Dir = cwd
						c.Env = FilterEnv(os.Environ(), nil)
						out, runErr := c.CombinedOutput()
						return runErr == nil, string(out)
					}
				}
			}

			res, err := RunSession(runCtx, client, conn, promptText, iters, check)
			if err != nil {
				return err
			}
			if strings.ToLower(format) == "human" {
				fmt.Fprintln(os.Stdout)
				return nil
			}
			return output.Write(format, res)
		},
	}

	cmd.Flags().StringVar(&preset, "preset", "claude", "ACP agent preset: claude, codex, opencode, gemini, custom")
	cmd.Flags().StringVar(&customCmd, "command", "", "Custom ACP agent binary (overrides --preset)")
	cmd.Flags().StringSliceVar(&customArgs, "args", nil, "Extra arguments passed to the ACP agent")
	cmd.Flags().StringVar(&cwd, "cwd", "", "Workspace root directory")
	cmd.Flags().StringVar(&instance, "instance", "", "Target Blazium instance ID or project path")
	cmd.Flags().StringVar(&mcpURL, "url", os.Getenv("BLAZIUM_MCP_URL"), "Blazium JustAMCP HTTP endpoint")
	cmd.Flags().StringVar(&mcpToken, "token", os.Getenv("BLAZIUM_MCP_TOKEN"), "Optional bearer token for JustAMCP HTTP auth")
	cmd.Flags().StringVar(&manifestPath, "manifest", "", "Path to acp/manifest.json")
	cmd.Flags().StringVar(&policyStr, "policy", "auto-safe", "Permission policy: auto-safe, auto-all, read-only, deny-all")
	cmd.Flags().StringVar(&mode, "mode", "", "Initial ACP session mode (e.g. code, architect, verify, readonly)")
	cmd.Flags().StringVarP(&promptText, "prompt", "p", "", "Prompt text to send to the ACP agent")
	cmd.Flags().BoolVar(&readOnly, "read-only", false, "Enforce read-only mode on fs/*, terminal/*, and MCP")
	cmd.Flags().BoolVar(&noEval, "no-eval", false, "Block eval tools in injected MCP")
	cmd.Flags().BoolVar(&allowQuit, "allow-quit", false, "Allow editor quit tools in injected MCP")
	cmd.Flags().BoolVar(&noInjectMCP, "no-inject-mcp", false, "Disable automatic Blazium Code-Mode MCP injection")
	cmd.Flags().BoolVar(&autowork, "autowork", false, "Enable CI verification & fix loop until --check-cmd passes")
	cmd.Flags().StringVar(&checkCmd, "check-cmd", "", "Verification command executed between --autowork iterations")
	cmd.Flags().IntVar(&maxIters, "max-iters", 3, "Maximum iterations in --autowork mode")
	cmd.Flags().DurationVar(&timeout, "timeout", 15*time.Minute, "Overall ACP run timeout")
	return cmd
}

func newPresetsCommand(opts Options) *cobra.Command {
	return &cobra.Command{
		Use:   "presets",
		Short: "List built-in ACP agent launch presets",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			format := "human"
			if opts.Format != nil {
				format = *opts.Format
			}
			return output.Write(format, map[string]any{"presets": BuiltinPresets()})
		},
	}
}

func newManifestCommand(opts Options) *cobra.Command {
	var manifestPath string
	cmd := &cobra.Command{
		Use:   "manifest",
		Short: "Print the effective Blazium ACP modes and slash commands manifest",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, _ := os.Getwd()
			m := LoadManifest(manifestPath, cwd)
			format := "human"
			if opts.Format != nil {
				format = *opts.Format
			}
			return output.Write(format, m)
		},
	}
	cmd.Flags().StringVar(&manifestPath, "manifest", "", "Optional path to acp/manifest.json")
	return cmd
}
