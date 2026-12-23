package codemode

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/blazium-games/blazium-cli/output"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Options wires shared CLI flags into codemode commands.
type Options struct {
	Version        string
	Format         *string
	ResolveSession func(instanceFlag string) (endpoint string, token string)
}

type commonFlags struct {
	endpoint   string
	token      string
	instance   string
	cachePath  string
	timeout    time.Duration
	readOnly   bool
	noEval     bool
	allowQuit  bool
	allowTools []string
	denyTools  []string
}

func bindCommonFlagsTo(flags *pflag.FlagSet, f *commonFlags) {
	flags.StringVar(&f.endpoint, "url", os.Getenv("BLAZIUM_MCP_URL"), "Blazium JustAMCP HTTP endpoint (default http://127.0.0.1:6506/mcp)")
	flags.StringVar(&f.token, "token", os.Getenv("BLAZIUM_MCP_TOKEN"), "Optional bearer token for JustAMCP HTTP auth")
	flags.StringVar(&f.instance, "instance", "", "Target Blazium instance ID or project path")
	flags.StringVar(&f.cachePath, "cache-path", DefaultCachePath(), "Offline MCP catalog cache path")
	flags.DurationVar(&f.timeout, "timeout", 30*time.Second, "Per-request / script execution timeout")
	flags.BoolVar(&f.readOnly, "read-only", false, "Restrict execution strictly to read-only tools")
	flags.BoolVar(&f.noEval, "no-eval", false, "Block expression evaluation tools (debug_eval / eval)")
	flags.BoolVar(&f.allowQuit, "allow-quit", false, "Permit editor quit tools")
	flags.StringSliceVar(&f.allowTools, "allow-tool", nil, "Allowlist glob patterns for tool names")
	flags.StringSliceVar(&f.denyTools, "deny-tool", nil, "Denylist glob patterns for tool names")
}

func bindCommonFlags(cmd *cobra.Command, f *commonFlags) {
	bindCommonFlagsTo(cmd.Flags(), f)
}

func bindCommonPersistentFlags(cmd *cobra.Command, f *commonFlags) {
	bindCommonFlagsTo(cmd.PersistentFlags(), f)
}

func (f *commonFlags) buildClient(opts Options) *MCPClient {
	cfg := DefaultClientConfig()
	if opts.ResolveSession != nil && f.endpoint == "" {
		ep, tok := opts.ResolveSession(f.instance)
		if ep != "" {
			cfg.Endpoint = ep
		}
		if tok != "" && f.token == "" {
			cfg.Token = tok
		}
	}
	if f.endpoint != "" {
		cfg.Endpoint = f.endpoint
	}
	if f.token != "" {
		cfg.Token = f.token
	}
	if f.timeout > 0 {
		cfg.Timeout = f.timeout
	}
	if f.cachePath != "" {
		cfg.CachePath = f.cachePath
	}
	cfg.Policy = Policy{
		ReadOnly:   f.readOnly,
		NoEval:     f.noEval,
		AllowQuit:  f.allowQuit,
		AllowTools: f.allowTools,
		DenyTools:  f.denyTools,
	}
	return NewMCPClient(cfg)
}

// AddCommands registers `mcp`, `js`, and `api` top-level commands on rootCmd.
func AddCommands(rootCmd *cobra.Command, opts Options) {
	rootCmd.AddCommand(newMCPCommand(opts))
	rootCmd.AddCommand(newJSCommand(opts))
	rootCmd.AddCommand(newAPICommand(opts))
}

func newMCPCommand(opts Options) *cobra.Command {
	var f commonFlags
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run the Blazium Code-Mode MCP server over stdio (3-tool surface)",
		Long: `Starts a standards-compliant stdio Model Context Protocol (MCP) server exposing
the 3-tool Blazium Code-Mode interface:
  - blazium_search   Search tools offline or live by keyword/namespace
  - blazium_inspect  Inspect exact tool schemas and JS call signatures
  - blazium_execute  Run JavaScript against blazium.<namespace>.<method>(args)

Connects lazily to the running Blazium Editor JustAMCP HTTP endpoint so startup
never blocks even when the editor is closed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client := f.buildClient(opts)
			srv := NewStdioServer(client, opts.Version)
			return srv.Serve(cmd.Context(), os.Stdin, os.Stdout)
		},
	}
	bindCommonFlags(cmd, &f)
	return cmd
}

func newJSCommand(opts Options) *cobra.Command {
	var f commonFlags
	var filePath string
	var useStdin bool
	cmd := &cobra.Command{
		Use:   "js [code]",
		Short: "Execute JavaScript against a running Blazium Editor via Code-Mode",
		Long: `Evaluates JavaScript in the embedded pure-Go goja runtime with full access to
blazium.<namespace>.<method>(args), blazium.call(name, args), and console.log.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var code string
			switch {
			case filePath != "":
				b, err := os.ReadFile(filePath)
				if err != nil {
					return fmt.Errorf("read script file: %w", err)
				}
				code = string(b)
			case useStdin:
				b, err := io.ReadAll(os.Stdin)
				if err != nil {
					return fmt.Errorf("read stdin: %w", err)
				}
				code = string(b)
			case len(args) == 1:
				code = args[0]
			default:
				return fmt.Errorf("provide inline JS code, --file <path>, or --stdin")
			}

			client := f.buildClient(opts)
			rt := NewRuntime(client)
			res, err := rt.Execute(cmd.Context(), code, f.timeout)
			if err != nil {
				return err
			}
			format := "human"
			if opts.Format != nil {
				format = *opts.Format
			}
			return output.Write(format, res)
		},
	}
	bindCommonFlags(cmd, &f)
	cmd.Flags().StringVarP(&filePath, "file", "f", "", "Read JavaScript program from a file")
	cmd.Flags().BoolVar(&useStdin, "stdin", false, "Read JavaScript program from stdin")
	return cmd
}

func newAPICommand(opts Options) *cobra.Command {
	var f commonFlags
	apiCmd := &cobra.Command{
		Use:   "api",
		Short: "Search, inspect, and invoke Blazium MCP tools directly",
	}
	bindCommonPersistentFlags(apiCmd, &f)

	formatOf := func() string {
		if opts.Format != nil {
			return *opts.Format
		}
		return "human"
	}

	var searchNS string
	var searchRO bool
	var searchLimit int
	searchCmd := &cobra.Command{
		Use:   "search [query]",
		Short: "Search the Blazium tool catalog",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			q := ""
			if len(args) == 1 {
				q = args[0]
			}
			client := f.buildClient(opts)
			results := client.Catalog.Search(q, searchNS, searchRO, searchLimit)
			return output.Write(formatOf(), map[string]any{
				"count":   len(results),
				"results": results,
				"catalog": client.Catalog.Meta(),
			})
		},
	}
	searchCmd.Flags().StringVar(&searchNS, "namespace", "", "Filter by namespace")
	searchCmd.Flags().BoolVar(&searchRO, "read-only-only", false, "Return only read-only tools")
	searchCmd.Flags().IntVar(&searchLimit, "limit", 25, "Maximum results")

	inspectCmd := &cobra.Command{
		Use:   "inspect <tool>",
		Short: "Inspect a tool's input schema and JS signature",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client := f.buildClient(opts)
			info, ok := client.Catalog.Inspect(args[0])
			if !ok {
				if err := client.EnsureConnected(cmd.Context()); err == nil {
					info, ok = client.Catalog.Inspect(args[0])
				} else if isAccessError(err) {
					return err
				}
			}
			if !ok {
				return fmt.Errorf("validation: tool %q not found in catalog", args[0])
			}
			return output.Write(formatOf(), info)
		},
	}

	var callArgsJSON string
	callCmd := &cobra.Command{
		Use:   "call <tool>",
		Short: "Invoke a single Blazium MCP tool with JSON arguments",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			argMap := map[string]any{}
			if strings.TrimSpace(callArgsJSON) != "" {
				if err := json.Unmarshal([]byte(callArgsJSON), &argMap); err != nil {
					return fmt.Errorf("validation: invalid --args JSON: %w", err)
				}
			}
			client := f.buildClient(opts)
			res, err := client.CallTool(cmd.Context(), args[0], argMap)
			if err != nil {
				return err
			}
			return output.Write(formatOf(), res)
		},
	}
	callCmd.Flags().StringVar(&callArgsJSON, "args", "{}", "JSON object of tool arguments")

	nsCmd := &cobra.Command{
		Use:   "namespaces",
		Short: "List available Blazium tool namespaces",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client := f.buildClient(opts)
			return output.Write(formatOf(), map[string]any{
				"namespaces": client.Catalog.Namespaces(),
				"catalog":    client.Catalog.Meta(),
			})
		},
	}

	refreshCmd := &cobra.Command{
		Use:   "refresh",
		Short: "Sync the local offline catalog cache from a running editor",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client := f.buildClient(opts)
			ctx, cancel := context.WithTimeout(cmd.Context(), f.timeout)
			defer cancel()
			if err := client.EnsureConnected(ctx); err != nil {
				return err
			}
			if err := client.RefreshCatalog(ctx); err != nil {
				return err
			}
			return output.Write(formatOf(), client.Catalog.Meta())
		},
	}

	apiCmd.AddCommand(searchCmd, inspectCmd, callCmd, nsCmd, refreshCmd)
	return apiCmd
}
