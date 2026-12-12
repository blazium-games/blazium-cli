package remote

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ResolveInput captures inputs for the deterministic 6-step Blazium instance resolver.
type ResolveInput struct {
	ExplicitURL   string
	ExplicitID    string
	ExplicitPort  int
	ExplicitHost  string
	ExplicitToken string
	ProjectDir    string
	CWD           string
	Timeout       time.Duration
}

// ResolvedInstance describes a resolved Blazium editor instance and how it was selected.
type ResolvedInstance struct {
	InstanceID  string `json:"instance_id,omitempty"`
	ProjectPath string `json:"project_path,omitempty"`
	Host        string `json:"host"`
	RemotePort  int    `json:"remote_port,omitempty"`
	MCPPort     int    `json:"mcp_port,omitempty"`
	MCPEndpoint string `json:"mcp_endpoint"`
	Token       string `json:"token,omitempty"`
	PID         int    `json:"pid,omitempty"`
	Source      string `json:"source"` // step1_flag | step2_env | step3_active_file | step4_cwd_match | step5_single_live | step6_default_localhost
}

// ActiveInstanceFilePath returns the optional project-local active instance marker path.
func ActiveInstanceFilePath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		return ""
	}
	return filepath.Join(dir, ".blazium", "active-instance")
}

// SaveActiveInstance writes the active instance ID marker in dir/.blazium/active-instance.
func SaveActiveInstance(dir, instanceID string) error {
	p := ActiveInstanceFilePath(dir)
	if p == "" {
		return fmt.Errorf("validation: project directory is required")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(strings.ToUpper(strings.TrimSpace(instanceID))+"\n"), 0o644)
}

// ResolveInstanceDeterministic resolves the target Blazium instance using the deterministic 6-step order:
//  1. Explicit flag (--url / --instance / --port)
//  2. Environment variable (BLAZIUM_MCP_URL / BLAZIUM_INSTANCE / BLAZIUM_REMOTE_PORT)
//  3. Active instance file (.blazium/active-instance)
//  4. Live instance matching current working directory / project dir
//  5. Single live instance in cli.json registry
//  6. Localhost default (127.0.0.1:6506/mcp)
func ResolveInstanceDeterministic(in ResolveInput, live []RemoteInstance) (ResolvedInstance, error) {
	host := in.ExplicitHost
	if host == "" {
		host = envOr("BLAZIUM_REMOTE_HOST", "127.0.0.1")
	}

	// Step 1: Explicit flags
	if strings.TrimSpace(in.ExplicitURL) != "" {
		return ResolvedInstance{
			Host:        host,
			MCPEndpoint: strings.TrimSpace(in.ExplicitURL),
			Token:       in.ExplicitToken,
			Source:      "step1_flag",
		}, nil
	}
	if strings.TrimSpace(in.ExplicitID) != "" {
		if inst := FindLiveByID(live, in.ExplicitID); inst != nil {
			return resolvedFromInstance(*inst, "step1_flag"), nil
		}
		return ResolvedInstance{}, fmt.Errorf("no_instance: explicit instance %q not found among live instances", in.ExplicitID)
	}
	if in.ExplicitPort > 0 {
		return ResolvedInstance{
			Host:        host,
			RemotePort:  in.ExplicitPort,
			MCPPort:     in.ExplicitPort,
			MCPEndpoint: fmt.Sprintf("http://%s:%d/mcp", host, in.ExplicitPort),
			Token:       in.ExplicitToken,
			Source:      "step1_flag",
		}, nil
	}

	// Step 2: Environment variables
	if envURL := strings.TrimSpace(os.Getenv("BLAZIUM_MCP_URL")); envURL != "" {
		return ResolvedInstance{
			Host:        host,
			MCPEndpoint: envURL,
			Token:       envOr("BLAZIUM_MCP_TOKEN", os.Getenv("BLAZIUM_REMOTE_TOKEN")),
			Source:      "step2_env",
		}, nil
	}
	if envID := strings.TrimSpace(os.Getenv("BLAZIUM_INSTANCE")); envID != "" {
		if inst := FindLiveByID(live, envID); inst != nil {
			return resolvedFromInstance(*inst, "step2_env"), nil
		}
		return ResolvedInstance{}, fmt.Errorf("no_instance: BLAZIUM_INSTANCE=%q is not active", envID)
	}
	if envPortStr := strings.TrimSpace(os.Getenv("BLAZIUM_MCP_PORT")); envPortStr != "" {
		if p, err := strconv.Atoi(envPortStr); err == nil && p > 0 {
			return ResolvedInstance{
				Host:        host,
				MCPPort:     p,
				MCPEndpoint: fmt.Sprintf("http://%s:%d/mcp", host, p),
				Token:       envOr("BLAZIUM_MCP_TOKEN", os.Getenv("BLAZIUM_REMOTE_TOKEN")),
				Source:      "step2_env",
			}, nil
		}
	}

	// Step 3: Active instance marker file (.blazium/active-instance)
	searchDir := in.ProjectDir
	if searchDir == "" {
		searchDir = in.CWD
	}
	if searchDir == "" {
		searchDir, _ = os.Getwd()
	}
	if activePath := ActiveInstanceFilePath(searchDir); activePath != "" {
		if b, err := os.ReadFile(activePath); err == nil {
			id := strings.TrimSpace(string(b))
			if id != "" {
				if inst := FindLiveByID(live, id); inst != nil {
					return resolvedFromInstance(*inst, "step3_active_file"), nil
				}
			}
		}
	}

	// Step 4: Live instance matching CWD / project directory (walking ancestors)
	if searchDir != "" {
		absDir, err := filepath.Abs(searchDir)
		if err == nil {
			cur := absDir
			for {
				matches := FindLiveByProject(live, cur)
				if len(matches) > 0 {
					return resolvedFromInstance(matches[0], "step4_cwd_match"), nil
				}
				parent := filepath.Dir(cur)
				if parent == cur {
					break
				}
				cur = parent
			}
		}
	}

	// Step 5: Single live instance in registry
	if len(live) == 1 {
		return resolvedFromInstance(live[0], "step5_single_live"), nil
	}

	// Step 6: Default localhost JustAMCP port 6506
	return ResolvedInstance{
		Host:        host,
		MCPPort:     6506,
		RemotePort:  6508,
		MCPEndpoint: fmt.Sprintf("http://%s:6506/mcp", host),
		Token:       envOr("BLAZIUM_MCP_TOKEN", os.Getenv("BLAZIUM_REMOTE_TOKEN")),
		Source:      "step6_default_localhost",
	}, nil
}

func resolvedFromInstance(inst RemoteInstance, source string) ResolvedInstance {
	host := inst.Host
	if host == "" {
		host = "127.0.0.1"
	}
	mcpPort := inst.MCPPort
	if mcpPort <= 0 {
		mcpPort = 6506
	}
	return ResolvedInstance{
		InstanceID:  inst.ID,
		ProjectPath: inst.ProjectPath,
		Host:        host,
		RemotePort:  inst.RemotePort,
		MCPPort:     mcpPort,
		MCPEndpoint: fmt.Sprintf("http://%s:%d/mcp", host, mcpPort),
		Token:       inst.RemoteToken,
		PID:         inst.PID,
		Source:      source,
	}
}
