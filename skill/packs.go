package skill

// CDN pack manifests and MCP endpoints for multi-pack Blazium AI setup.
const (
	EngineSkillsManifestURL   = "https://cdn.blazium.online/skills/skills.json"
	SubagentsManifestURL      = "https://cdn.blazium.online/subagents/subagents.json"
	GamesSkillsManifestURL    = "https://cdn.blazium.app/games-skills/skills.json"
	EngineJustAMCPEndpoint    = "http://127.0.0.1:6506/mcp"
	GamesDeveloperMCPEndpoint = "https://mcp.blazium.games/developer"
)

// PackDescriptor identifies one installable Blazium AI pack.
type PackDescriptor struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ManifestURL string `json:"manifest_url"`
	Description string `json:"description"`
}

// DefaultPacks returns the full Blazium AI pack catalog (engine skills, subagents, Games skills).
func DefaultPacks() []PackDescriptor {
	return []PackDescriptor{
		{
			ID:          "blazium-skills",
			Name:        "Blazium Engine Skills",
			ManifestURL: EngineSkillsManifestURL,
			Description: "GDScript, C#, shaders, exports, and JustAMCP skills for Blazium Engine",
		},
		{
			ID:          "blazium-subagents",
			Name:        "Blazium Subagents",
			ManifestURL: SubagentsManifestURL,
			Description: "Specialized review, debugging, and build subagents for Claude, Cursor, Codex, and Grok",
		},
		{
			ID:          "blazium-games-skills",
			Name:        "Blazium Games Platform Skills",
			ManifestURL: GamesSkillsManifestURL,
			Description: "Publishing, chauffeur, Scripted API, crashes, and store operations skills",
		},
	}
}
