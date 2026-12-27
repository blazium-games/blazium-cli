package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// FileNames searched when walking up from cwd.
var FileNames = []string{"blazium-deploy.yml", "blazium-deploy.yaml"}

// Config is the project deploy YAML after expansion.
type Config struct {
	Steam    SteamConfig  `yaml:"steam"`
	Itch     ItchConfig   `yaml:"itch"`
	Games    GamesConfig  `yaml:"games"`
	Stores   StoresConfig `yaml:",inline"`
	Path     string       `yaml:"-"`
	envNames []string     `yaml:"-"`
}

type SteamConfig struct {
	AppID          string       `yaml:"app_id"`
	Description    string       `yaml:"description"`
	Username       string       `yaml:"username"`
	Password       string       `yaml:"password"`
	SharedSecret   string       `yaml:"shared_secret"`
	APIKey         string       `yaml:"api_key"`
	SteamID        string       `yaml:"steam_id"`
	ConfigVDF      string       `yaml:"config_vdf"`
	RefreshToken   string       `yaml:"refresh_token"`
	AccountName    string       `yaml:"account_name"`
	PublisherKey   string       `yaml:"publisher_key"`
	Branch         string       `yaml:"branch"`
	BranchPassword string       `yaml:"branch_password"`
	Depots         []SteamDepot `yaml:"depots"`
}

type SteamDepot struct {
	ID   string `yaml:"id"`
	Path string `yaml:"path"`
}

type ItchConfig struct {
	Target    string          `yaml:"target"`
	APIKey    string          `yaml:"api_key"`
	CacheDir  string          `yaml:"cache_dir"`
	SteamSync []SteamSyncItem `yaml:"steam_sync"`
}

type SteamSyncItem struct {
	App    string            `yaml:"app"`
	Target string            `yaml:"target"`
	Branch string            `yaml:"branch"`
	Skip   []string          `yaml:"skip"`
	Map    map[string]string `yaml:"map"`
}

// StoresConfig holds the stores that need only a few settings.
type StoresConfig struct {
	GooglePlay struct {
		Package        string `yaml:"package"`
		ServiceAccount string `yaml:"service_account"`
		Track          string `yaml:"track"`
	} `yaml:"google_play"`
	Meta struct {
		AppID     string `yaml:"app_id"`
		AppSecret string `yaml:"app_secret"`
		Channel   string `yaml:"channel"`
		AgeGroup  string `yaml:"age_group"`
	} `yaml:"meta"`
	Poki struct {
		Game string `yaml:"game"`
	} `yaml:"poki"`
	SideQuest struct {
		Webhook string `yaml:"webhook"`
	} `yaml:"sidequest"`
	AppStore struct {
		AppID    string `yaml:"app_id"`
		Key      string `yaml:"key"`
		KeyID    string `yaml:"key_id"`
		IssuerID string `yaml:"issuer_id"`
	} `yaml:"app_store"`
	Epic struct {
		Organization string `yaml:"organization_id"`
		Product      string `yaml:"product_id"`
		Artifact     string `yaml:"artifact_id"`
		ClientID     string `yaml:"client_id"`
		ClientSecret string `yaml:"client_secret"`
	} `yaml:"epic"`
	GOG struct {
		Username       string `yaml:"username"`
		Password       string `yaml:"password"`
		BranchPassword string `yaml:"branch_password"`
	} `yaml:"gog"`
	Microsoft struct {
		AppID         string `yaml:"app_id"`
		IdentityName  string `yaml:"identity_name"`
		Publisher     string `yaml:"publisher"`
		PublisherName string `yaml:"publisher_name"`
	} `yaml:"microsoft_store"`
	Galaxy struct {
		ContentID string `yaml:"content_id"`
		Account   string `yaml:"account"`
		Key       string `yaml:"key"`
	} `yaml:"galaxy_store"`
	AppGallery struct {
		AppID          string `yaml:"app_id"`
		ServiceAccount string `yaml:"service_account"`
	} `yaml:"appgallery"`
	Amazon struct {
		AppID        string `yaml:"app_id"`
		ClientID     string `yaml:"client_id"`
		ClientSecret string `yaml:"client_secret"`
	} `yaml:"amazon"`
	Nexus struct {
		FileID string `yaml:"file_id"`
		Key    string `yaml:"key"`
	} `yaml:"nexus_mods"`
	Stove struct {
		Game         string `yaml:"game"`
		User         string `yaml:"user"`
		Password     string `yaml:"password"`
		CallerDetail string `yaml:"caller_detail"`
	} `yaml:"stove"`
	Aptoide struct {
		Key string `yaml:"key"`
	} `yaml:"aptoide"`
	Snap struct {
		Credentials string `yaml:"credentials"`
	} `yaml:"snap"`
	Xbox struct {
		Product      string `yaml:"product"`
		TenantID     string `yaml:"tenant_id"`
		ClientID     string `yaml:"client_id"`
		ClientSecret string `yaml:"client_secret"`
	} `yaml:"xbox"`
	Gumroad struct {
		Product string `yaml:"product"`
		Token   string `yaml:"token"`
	} `yaml:"gumroad"`
	Fourthwall struct {
		Product  string `yaml:"product"`
		Username string `yaml:"username"`
		Password string `yaml:"password"`
	} `yaml:"fourthwall"`
	IndieGala struct {
		Email string `yaml:"email"`
		Token string `yaml:"token"`
	} `yaml:"indiegala"`
	GameJolt struct {
		Game    string `yaml:"game"`
		Package string `yaml:"package"`
		Token   string `yaml:"token"`
	} `yaml:"game_jolt"`
	Viverse struct {
		AppID    string `yaml:"app_id"`
		Email    string `yaml:"email"`
		Password string `yaml:"password"`
	} `yaml:"viverse"`
	Reddit struct {
		Token string `yaml:"token"`
	} `yaml:"reddit"`
	Facebook struct {
		AppID string `yaml:"app_id"`
		Token string `yaml:"token"`
	} `yaml:"facebook_instant"`
	Telegram struct {
		Token string `yaml:"bot_token"`
	} `yaml:"telegram"`
	Line struct {
		LiffID        string `yaml:"liff_id"`
		ChannelID     string `yaml:"channel_id"`
		ChannelSecret string `yaml:"channel_secret"`
	} `yaml:"line"`
	WeChat struct {
		AppID string `yaml:"app_id"`
		Key   string `yaml:"key"`
	} `yaml:"wechat"`
	Douyin struct {
		AppID string `yaml:"app_id"`
		Token string `yaml:"token"`
	} `yaml:"douyin"`
	TikTok struct {
		ClientKey string `yaml:"client_key"`
		Email     string `yaml:"email"`
		Password  string `yaml:"password"`
	} `yaml:"tiktok"`
	Meituan struct {
		AppID     string `yaml:"app_id"`
		AppSecret string `yaml:"app_secret"`
	} `yaml:"meituan"`
	Alipay struct {
		AppID       string `yaml:"app_id"`
		IdentityKey string `yaml:"identity_key"`
	} `yaml:"alipay"`
	Bilibili struct {
		User  string `yaml:"user"`
		Token string `yaml:"token"`
	} `yaml:"bilibili"`
	Zalo struct {
		AppID string `yaml:"app_id"`
		Token string `yaml:"token"`
	} `yaml:"zalo"`
	Oppo struct {
		Package      string `yaml:"package"`
		ClientID     string `yaml:"client_id"`
		ClientSecret string `yaml:"client_secret"`
	} `yaml:"oppo"`
}

type GamesConfig struct {
	AccessToken string `yaml:"access_token"`
	SecretKey   string `yaml:"secret_key"`
	APIURL      string `yaml:"api_url"`
	UploadURL   string `yaml:"upload_url"`
}

// Find walks from start (or cwd) toward root for a deploy YAML.
func Find(start string) (string, error) {
	dir := start
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		dir = wd
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		for _, name := range FileNames {
			p := filepath.Join(dir, name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no blazium-deploy.yml found (walked from %s)", start)
		}
		dir = parent
	}
}

// LoadFile parses path, expands ${ENV}, then fills empty fields from BLAZIUM_* env.
func LoadFile(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var node any
	if err := yaml.Unmarshal(raw, &node); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	var names []string
	collectEnvRefs(node, &names)
	expanded, err := ExpandAny(node)
	if err != nil {
		return nil, err
	}
	out, err := yaml.Marshal(expanded)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := yaml.Unmarshal(out, &cfg); err != nil {
		return nil, err
	}
	cfg.Path = path
	applyEnvDefaults(&cfg, &names)
	cfg.envNames = uniqSorted(names)
	return &cfg, nil
}

// LoadOptional returns nil,nil when no file exists.
func LoadOptional(start string) (*Config, error) {
	p, err := Find(start)
	if err != nil {
		return nil, nil
	}
	return LoadFile(p)
}

// FromEnv returns the settings of a project without a deploy YAML.
func FromEnv() *Config {
	var cfg Config
	applyEnvDefaults(&cfg, nil)
	return &cfg
}

func applyEnvDefaults(cfg *Config, names *[]string) {
	set := func(dst *string, env string) {
		if strings.TrimSpace(*dst) != "" {
			return
		}
		if names != nil {
			*names = append(*names, env)
		}
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			*dst = v
		}
	}
	set(&cfg.Steam.AppID, "BLAZIUM_STEAM_APP_ID")
	set(&cfg.Steam.Username, "BLAZIUM_STEAM_USERNAME")
	set(&cfg.Steam.Password, "BLAZIUM_STEAM_PASSWORD")
	set(&cfg.Steam.SharedSecret, "BLAZIUM_STEAM_SHARED_SECRET")
	set(&cfg.Steam.APIKey, "BLAZIUM_STEAM_API_KEY")
	set(&cfg.Steam.SteamID, "BLAZIUM_STEAM_ID")
	set(&cfg.Steam.ConfigVDF, "BLAZIUM_STEAM_CONFIG_VDF")
	set(&cfg.Steam.RefreshToken, "BLAZIUM_STEAM_REFRESH_TOKEN")
	set(&cfg.Steam.AccountName, "BLAZIUM_STEAM_ACCOUNT_NAME")
	set(&cfg.Steam.PublisherKey, "BLAZIUM_STEAM_PUBLISHER_KEY")
	set(&cfg.Steam.BranchPassword, "BLAZIUM_STEAM_BRANCH_PASSWORD")
	set(&cfg.Steam.Branch, "BLAZIUM_STEAM_BRANCH")
	if cfg.Steam.Description == "" {
		set(&cfg.Steam.Description, "BLAZIUM_GAME_VERSION")
	}
	set(&cfg.Itch.APIKey, "BLAZIUM_BUTLER_API_KEY")
	set(&cfg.Games.AccessToken, "BLAZIUM_ACCESS_TOKEN")
	set(&cfg.Games.SecretKey, "BLAZIUM_SECRET_KEY")
	set(&cfg.Games.APIURL, "BLAZIUM_API_URL")
	set(&cfg.Games.UploadURL, "BLAZIUM_UPLOAD_URL")
	set(&cfg.Stores.GooglePlay.Package, "BLAZIUM_GOOGLE_PLAY_PACKAGE")
	set(&cfg.Stores.GooglePlay.ServiceAccount, "BLAZIUM_GOOGLE_PLAY_SERVICE_ACCOUNT")
	set(&cfg.Stores.Meta.AppID, "BLAZIUM_META_APP_ID")
	set(&cfg.Stores.Meta.AppSecret, "BLAZIUM_META_APP_SECRET")
	set(&cfg.Stores.Poki.Game, "BLAZIUM_POKI_GAME_ID")
	set(&cfg.Stores.SideQuest.Webhook, "BLAZIUM_SIDEQUEST_WEBHOOK")
	set(&cfg.Stores.AppStore.AppID, "BLAZIUM_APP_STORE_APP_ID")
	set(&cfg.Stores.AppStore.Key, "BLAZIUM_APP_STORE_KEY")
	set(&cfg.Stores.AppStore.KeyID, "BLAZIUM_APP_STORE_KEY_ID")
	set(&cfg.Stores.AppStore.IssuerID, "BLAZIUM_APP_STORE_ISSUER_ID")
	set(&cfg.Stores.Epic.Organization, "BLAZIUM_EPIC_ORGANIZATION_ID")
	set(&cfg.Stores.Epic.Product, "BLAZIUM_EPIC_PRODUCT_ID")
	set(&cfg.Stores.Epic.Artifact, "BLAZIUM_EPIC_ARTIFACT_ID")
	set(&cfg.Stores.Epic.ClientID, "BLAZIUM_EPIC_CLIENT_ID")
	set(&cfg.Stores.Epic.ClientSecret, "BLAZIUM_EPIC_CLIENT_SECRET")
	set(&cfg.Stores.GOG.Username, "BLAZIUM_GOG_USERNAME")
	set(&cfg.Stores.GOG.Password, "BLAZIUM_GOG_PASSWORD")
	set(&cfg.Stores.GOG.BranchPassword, "BLAZIUM_GOG_BRANCH_PASSWORD")
	set(&cfg.Stores.Microsoft.AppID, "BLAZIUM_MICROSOFT_STORE_APP_ID")
	set(&cfg.Stores.Microsoft.IdentityName, "BLAZIUM_MICROSOFT_STORE_IDENTITY_NAME")
	set(&cfg.Stores.Microsoft.Publisher, "BLAZIUM_MICROSOFT_STORE_PUBLISHER")
	set(&cfg.Stores.Microsoft.PublisherName, "BLAZIUM_MICROSOFT_STORE_PUBLISHER_NAME")
	set(&cfg.Stores.Galaxy.ContentID, "BLAZIUM_GALAXY_STORE_CONTENT_ID")
	set(&cfg.Stores.Galaxy.Account, "BLAZIUM_GALAXY_STORE_ACCOUNT")
	set(&cfg.Stores.Galaxy.Key, "BLAZIUM_GALAXY_STORE_KEY")
	set(&cfg.Stores.AppGallery.AppID, "BLAZIUM_APPGALLERY_APP_ID")
	set(&cfg.Stores.AppGallery.ServiceAccount, "BLAZIUM_APPGALLERY_SERVICE_ACCOUNT")
	set(&cfg.Stores.Amazon.AppID, "BLAZIUM_AMAZON_APP_ID")
	set(&cfg.Stores.Amazon.ClientID, "BLAZIUM_AMAZON_CLIENT_ID")
	set(&cfg.Stores.Amazon.ClientSecret, "BLAZIUM_AMAZON_CLIENT_SECRET")
	set(&cfg.Stores.Nexus.FileID, "BLAZIUM_NEXUS_FILE_ID")
	set(&cfg.Stores.Nexus.Key, "BLAZIUM_NEXUS_API_KEY")
	set(&cfg.Stores.Stove.Game, "BLAZIUM_STOVE_GAME")
	set(&cfg.Stores.Stove.User, "BLAZIUM_STOVE_USER")
	set(&cfg.Stores.Stove.Password, "BLAZIUM_STOVE_PASSWORD")
	set(&cfg.Stores.Stove.CallerDetail, "BLAZIUM_STOVE_CALLER_DETAIL")
	set(&cfg.Stores.Aptoide.Key, "BLAZIUM_APTOIDE_API_KEY")
	set(&cfg.Stores.Snap.Credentials, "BLAZIUM_SNAPCRAFT_CREDENTIALS")
	set(&cfg.Stores.Xbox.Product, "BLAZIUM_XBOX_PRODUCT")
	set(&cfg.Stores.Xbox.TenantID, "BLAZIUM_XBOX_TENANT_ID")
	set(&cfg.Stores.Xbox.ClientID, "BLAZIUM_XBOX_CLIENT_ID")
	set(&cfg.Stores.Xbox.ClientSecret, "BLAZIUM_XBOX_CLIENT_SECRET")
	set(&cfg.Stores.Gumroad.Product, "BLAZIUM_GUMROAD_PRODUCT")
	set(&cfg.Stores.Gumroad.Token, "BLAZIUM_GUMROAD_TOKEN")
	set(&cfg.Stores.Fourthwall.Product, "BLAZIUM_FOURTHWALL_PRODUCT")
	set(&cfg.Stores.Fourthwall.Username, "BLAZIUM_FOURTHWALL_USERNAME")
	set(&cfg.Stores.Fourthwall.Password, "BLAZIUM_FOURTHWALL_PASSWORD")
	set(&cfg.Stores.IndieGala.Email, "BLAZIUM_INDIEGALA_EMAIL")
	set(&cfg.Stores.IndieGala.Token, "BLAZIUM_INDIEGALA_TOKEN")
	set(&cfg.Stores.GameJolt.Game, "BLAZIUM_GAMEJOLT_GAME")
	set(&cfg.Stores.GameJolt.Package, "BLAZIUM_GAMEJOLT_PACKAGE")
	set(&cfg.Stores.GameJolt.Token, "BLAZIUM_GAMEJOLT_TOKEN")
	set(&cfg.Stores.Viverse.AppID, "BLAZIUM_VIVERSE_APP_ID")
	set(&cfg.Stores.Viverse.Email, "BLAZIUM_VIVERSE_EMAIL")
	set(&cfg.Stores.Viverse.Password, "BLAZIUM_VIVERSE_PASSWORD")
	set(&cfg.Stores.Reddit.Token, "BLAZIUM_REDDIT_TOKEN")
	set(&cfg.Stores.Facebook.AppID, "BLAZIUM_FACEBOOK_APP_ID")
	set(&cfg.Stores.Facebook.Token, "BLAZIUM_FACEBOOK_TOKEN")
	set(&cfg.Stores.Telegram.Token, "BLAZIUM_TELEGRAM_BOT_TOKEN")
	set(&cfg.Stores.Line.LiffID, "BLAZIUM_LINE_LIFF_ID")
	set(&cfg.Stores.Line.ChannelID, "BLAZIUM_LINE_CHANNEL_ID")
	set(&cfg.Stores.Line.ChannelSecret, "BLAZIUM_LINE_CHANNEL_SECRET")
	set(&cfg.Stores.WeChat.AppID, "BLAZIUM_WECHAT_APP_ID")
	set(&cfg.Stores.WeChat.Key, "BLAZIUM_WECHAT_KEY")
	set(&cfg.Stores.Douyin.AppID, "BLAZIUM_DOUYIN_APP_ID")
	set(&cfg.Stores.Douyin.Token, "BLAZIUM_DOUYIN_TOKEN")
	set(&cfg.Stores.TikTok.ClientKey, "BLAZIUM_TIKTOK_CLIENT_KEY")
	set(&cfg.Stores.TikTok.Email, "BLAZIUM_TIKTOK_EMAIL")
	set(&cfg.Stores.TikTok.Password, "BLAZIUM_TIKTOK_PASSWORD")
	set(&cfg.Stores.Meituan.AppID, "BLAZIUM_MEITUAN_APP_ID")
	set(&cfg.Stores.Meituan.AppSecret, "BLAZIUM_MEITUAN_APP_SECRET")
	set(&cfg.Stores.Alipay.AppID, "BLAZIUM_ALIPAY_APP_ID")
	set(&cfg.Stores.Alipay.IdentityKey, "BLAZIUM_ALIPAY_IDENTITY_KEY")
	set(&cfg.Stores.Bilibili.User, "BLAZIUM_BILIBILI_USER")
	set(&cfg.Stores.Bilibili.Token, "BLAZIUM_BILIBILI_TOKEN")
	set(&cfg.Stores.Zalo.AppID, "BLAZIUM_ZALO_APP_ID")
	set(&cfg.Stores.Zalo.Token, "BLAZIUM_ZALO_TOKEN")
	set(&cfg.Stores.Oppo.Package, "BLAZIUM_OPPO_PACKAGE")
	set(&cfg.Stores.Oppo.ClientID, "BLAZIUM_OPPO_CLIENT_ID")
	set(&cfg.Stores.Oppo.ClientSecret, "BLAZIUM_OPPO_CLIENT_SECRET")
}

// FirstNonEmpty returns the first non-empty string.
func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ApplyItchEnv copies BLAZIUM_BUTLER_API_KEY onto BUTLER_API_KEY when unset.
func ApplyItchEnv(apiKey string) {
	if os.Getenv("BUTLER_API_KEY") == "" && apiKey != "" {
		_ = os.Setenv("BUTLER_API_KEY", apiKey)
	}
	if os.Getenv("BUTLER_API_KEY") == "" && os.Getenv("BLAZIUM_BUTLER_API_KEY") != "" {
		_ = os.Setenv("BUTLER_API_KEY", os.Getenv("BLAZIUM_BUTLER_API_KEY"))
	}
}

// ApplySteamSyncEnv maps BLAZIUM_STEAM_* onto butler steam-sync names.
func ApplySteamSyncEnv(cfg *Config) {
	pairs := [][2]string{
		{"BUTLER_STEAM_REFRESH_TOKEN", FirstNonEmpty(cfgSteam(cfg).RefreshToken, os.Getenv("BLAZIUM_STEAM_REFRESH_TOKEN"))},
		{"BUTLER_STEAM_ACCOUNT_NAME", FirstNonEmpty(cfgSteam(cfg).AccountName, os.Getenv("BLAZIUM_STEAM_ACCOUNT_NAME"))},
		{"BUTLER_STEAM_PUBLISHER_KEY", FirstNonEmpty(cfgSteam(cfg).PublisherKey, os.Getenv("BLAZIUM_STEAM_PUBLISHER_KEY"))},
		{"BUTLER_STEAM_BRANCH_PASSWORD", FirstNonEmpty(cfgSteam(cfg).BranchPassword, os.Getenv("BLAZIUM_STEAM_BRANCH_PASSWORD"))},
	}
	for _, p := range pairs {
		if os.Getenv(p[0]) == "" && p[1] != "" {
			_ = os.Setenv(p[0], p[1])
		}
	}
}

func cfgSteam(cfg *Config) SteamConfig {
	if cfg == nil {
		return SteamConfig{}
	}
	return cfg.Steam
}

// Redacted returns a copy safe for logs/JSON.
func (c *Config) Redacted() map[string]any {
	if c == nil {
		return map[string]any{}
	}
	return map[string]any{
		"path": c.Path,
		"steam": map[string]any{
			"app_id":          c.Steam.AppID,
			"description":     c.Steam.Description,
			"username":        redactIfSet(c.Steam.Username),
			"password":        redactIfSet(c.Steam.Password),
			"shared_secret":   redactIfSet(c.Steam.SharedSecret),
			"api_key":         redactIfSet(c.Steam.APIKey),
			"steam_id":        c.Steam.SteamID,
			"refresh_token":   redactIfSet(c.Steam.RefreshToken),
			"config_vdf":      redactIfSet(c.Steam.ConfigVDF),
			"publisher_key":   redactIfSet(c.Steam.PublisherKey),
			"account_name":    redactIfSet(c.Steam.AccountName),
			"branch":          c.Steam.Branch,
			"branch_password": redactIfSet(c.Steam.BranchPassword),
			"depots":          c.Steam.Depots,
		},
		"itch": map[string]any{
			"target":     c.Itch.Target,
			"api_key":    redactIfSet(c.Itch.APIKey),
			"cache_dir":  c.Itch.CacheDir,
			"steam_sync": c.Itch.SteamSync,
		},
		"games": map[string]any{
			"access_token": redactIfSet(c.Games.AccessToken),
			"secret_key":   redactIfSet(c.Games.SecretKey),
			"api_url":      c.Games.APIURL,
			"upload_url":   c.Games.UploadURL,
		},
		"google_play": map[string]any{
			"package":         c.Stores.GooglePlay.Package,
			"service_account": redactIfSet(c.Stores.GooglePlay.ServiceAccount),
			"track":           c.Stores.GooglePlay.Track,
		},
		"meta": map[string]any{
			"app_id":     c.Stores.Meta.AppID,
			"app_secret": redactIfSet(c.Stores.Meta.AppSecret),
			"channel":    c.Stores.Meta.Channel,
			"age_group":  c.Stores.Meta.AgeGroup,
		},
		"poki":      map[string]any{"game": c.Stores.Poki.Game},
		"sidequest": map[string]any{"webhook": redactIfSet(c.Stores.SideQuest.Webhook)},
		"app_store": map[string]any{
			"app_id":    c.Stores.AppStore.AppID,
			"key":       redactIfSet(c.Stores.AppStore.Key),
			"key_id":    redactIfSet(c.Stores.AppStore.KeyID),
			"issuer_id": redactIfSet(c.Stores.AppStore.IssuerID),
		},
		"epic": map[string]any{
			"organization_id": c.Stores.Epic.Organization,
			"product_id":      c.Stores.Epic.Product,
			"artifact_id":     c.Stores.Epic.Artifact,
			"client_id":       redactIfSet(c.Stores.Epic.ClientID),
			"client_secret":   redactIfSet(c.Stores.Epic.ClientSecret),
		},
		"gog": map[string]any{
			"username":        redactIfSet(c.Stores.GOG.Username),
			"password":        redactIfSet(c.Stores.GOG.Password),
			"branch_password": redactIfSet(c.Stores.GOG.BranchPassword),
		},
		"microsoft_store": map[string]any{
			"app_id":         c.Stores.Microsoft.AppID,
			"identity_name":  c.Stores.Microsoft.IdentityName,
			"publisher":      c.Stores.Microsoft.Publisher,
			"publisher_name": c.Stores.Microsoft.PublisherName,
		},
		"galaxy_store": map[string]any{
			"content_id": c.Stores.Galaxy.ContentID,
			"account":    redactIfSet(c.Stores.Galaxy.Account),
			"key":        redactIfSet(c.Stores.Galaxy.Key),
		},
		"appgallery": map[string]any{
			"app_id":          c.Stores.AppGallery.AppID,
			"service_account": redactIfSet(c.Stores.AppGallery.ServiceAccount),
		},
		"amazon": map[string]any{
			"app_id":        c.Stores.Amazon.AppID,
			"client_id":     redactIfSet(c.Stores.Amazon.ClientID),
			"client_secret": redactIfSet(c.Stores.Amazon.ClientSecret),
		},
		"nexus_mods": map[string]any{"file_id": c.Stores.Nexus.FileID, "key": redactIfSet(c.Stores.Nexus.Key)},
		"stove": map[string]any{
			"game":          c.Stores.Stove.Game,
			"user":          redactIfSet(c.Stores.Stove.User),
			"password":      redactIfSet(c.Stores.Stove.Password),
			"caller_detail": redactIfSet(c.Stores.Stove.CallerDetail),
		},
		"aptoide": map[string]any{"key": redactIfSet(c.Stores.Aptoide.Key)},
		"snap": map[string]any{
			"credentials": redactIfSet(c.Stores.Snap.Credentials),
		},
		"xbox": map[string]any{
			"product":       c.Stores.Xbox.Product,
			"tenant_id":     c.Stores.Xbox.TenantID,
			"client_id":     c.Stores.Xbox.ClientID,
			"client_secret": redactIfSet(c.Stores.Xbox.ClientSecret),
		},
		"gumroad": map[string]any{
			"product": c.Stores.Gumroad.Product,
			"token":   redactIfSet(c.Stores.Gumroad.Token),
		},
		"fourthwall": map[string]any{
			"product":  c.Stores.Fourthwall.Product,
			"username": redactIfSet(c.Stores.Fourthwall.Username),
			"password": redactIfSet(c.Stores.Fourthwall.Password),
		},
		"indiegala": map[string]any{
			"email": redactIfSet(c.Stores.IndieGala.Email),
			"token": redactIfSet(c.Stores.IndieGala.Token),
		},
		"game_jolt": map[string]any{
			"game":    c.Stores.GameJolt.Game,
			"package": c.Stores.GameJolt.Package,
			"token":   redactIfSet(c.Stores.GameJolt.Token),
		},
		"viverse": map[string]any{
			"app_id":   c.Stores.Viverse.AppID,
			"email":    redactIfSet(c.Stores.Viverse.Email),
			"password": redactIfSet(c.Stores.Viverse.Password),
		},
		"reddit": map[string]any{
			"token": redactIfSet(c.Stores.Reddit.Token),
		},
		"facebook_instant": map[string]any{
			"app_id": c.Stores.Facebook.AppID,
			"token":  redactIfSet(c.Stores.Facebook.Token),
		},
		"telegram": map[string]any{
			"bot_token": redactIfSet(c.Stores.Telegram.Token),
		},
		"line": map[string]any{
			"liff_id":        c.Stores.Line.LiffID,
			"channel_id":     c.Stores.Line.ChannelID,
			"channel_secret": redactIfSet(c.Stores.Line.ChannelSecret),
		},
		"wechat": map[string]any{
			"app_id": c.Stores.WeChat.AppID,
			"key":    redactIfSet(c.Stores.WeChat.Key),
		},
		"douyin": map[string]any{
			"app_id": c.Stores.Douyin.AppID,
			"token":  redactIfSet(c.Stores.Douyin.Token),
		},
		"tiktok": map[string]any{
			"client_key": c.Stores.TikTok.ClientKey,
			"email":      redactIfSet(c.Stores.TikTok.Email),
			"password":   redactIfSet(c.Stores.TikTok.Password),
		},
		"meituan": map[string]any{
			"app_id":     c.Stores.Meituan.AppID,
			"app_secret": redactIfSet(c.Stores.Meituan.AppSecret),
		},
		"alipay": map[string]any{
			"app_id":       c.Stores.Alipay.AppID,
			"identity_key": redactIfSet(c.Stores.Alipay.IdentityKey),
		},
		"bilibili": map[string]any{
			"user":  c.Stores.Bilibili.User,
			"token": redactIfSet(c.Stores.Bilibili.Token),
		},
		"zalo": map[string]any{
			"app_id": c.Stores.Zalo.AppID,
			"token":  redactIfSet(c.Stores.Zalo.Token),
		},
		"oppo": map[string]any{
			"package":       c.Stores.Oppo.Package,
			"client_id":     c.Stores.Oppo.ClientID,
			"client_secret": redactIfSet(c.Stores.Oppo.ClientSecret),
		},
	}
}

func redactIfSet(v string) string {
	if strings.TrimSpace(v) == "" {
		return ""
	}
	return "(set)"
}

var knownEnvNames = []string{
	"BLAZIUM_STEAM_APP_ID",
	"BLAZIUM_STEAM_USERNAME",
	"BLAZIUM_STEAM_PASSWORD",
	"BLAZIUM_STEAM_SHARED_SECRET",
	"BLAZIUM_STEAM_API_KEY",
	"BLAZIUM_STEAM_ID",
	"BLAZIUM_STEAM_CONFIG_VDF",
	"BLAZIUM_STEAM_REFRESH_TOKEN",
	"BLAZIUM_STEAM_ACCOUNT_NAME",
	"BLAZIUM_STEAM_PUBLISHER_KEY",
	"BLAZIUM_STEAM_BRANCH_PASSWORD",
	"BLAZIUM_STEAM_BRANCH",
	"BLAZIUM_GAME_VERSION",
	"BLAZIUM_BUTLER_API_KEY",
	"BLAZIUM_ACCESS_TOKEN",
	"BLAZIUM_SECRET_KEY",
	"BLAZIUM_API_URL",
	"BLAZIUM_UPLOAD_URL",
	"BLAZIUM_GOOGLE_PLAY_PACKAGE",
	"BLAZIUM_GOOGLE_PLAY_SERVICE_ACCOUNT",
	"BLAZIUM_META_APP_ID",
	"BLAZIUM_META_APP_SECRET",
	"BLAZIUM_OVR_PLATFORM_UTIL",
	"BLAZIUM_POKI_GAME_ID",
	"BLAZIUM_POKI_CLI",
	"BLAZIUM_NIMBLEFOX_CLI",
	"BLAZIUM_SIDEQUEST_WEBHOOK",
	"BLAZIUM_APP_STORE_APP_ID",
	"BLAZIUM_APP_STORE_KEY",
	"BLAZIUM_APP_STORE_KEY_ID",
	"BLAZIUM_APP_STORE_ISSUER_ID",
	"BLAZIUM_EPIC_ORGANIZATION_ID",
	"BLAZIUM_EPIC_PRODUCT_ID",
	"BLAZIUM_EPIC_ARTIFACT_ID",
	"BLAZIUM_EPIC_CLIENT_ID",
	"BLAZIUM_EPIC_CLIENT_SECRET",
	"BLAZIUM_EPIC_BUILDPATCHTOOL",
	"BLAZIUM_GOG_USERNAME",
	"BLAZIUM_GOG_PASSWORD",
	"BLAZIUM_GOG_BRANCH_PASSWORD",
	"BLAZIUM_GOG_PIPELINE_BUILDER",
	"BLAZIUM_MICROSOFT_STORE_APP_ID",
	"BLAZIUM_MICROSOFT_STORE_IDENTITY_NAME",
	"BLAZIUM_MICROSOFT_STORE_PUBLISHER",
	"BLAZIUM_MICROSOFT_STORE_PUBLISHER_NAME",
	"BLAZIUM_MSSTORE_CLI",
	"BLAZIUM_MAKEAPPX",
	"BLAZIUM_GALAXY_STORE_CONTENT_ID",
	"BLAZIUM_GALAXY_STORE_ACCOUNT",
	"BLAZIUM_GALAXY_STORE_KEY",
	"BLAZIUM_APPGALLERY_APP_ID",
	"BLAZIUM_APPGALLERY_SERVICE_ACCOUNT",
	"BLAZIUM_AMAZON_APP_ID",
	"BLAZIUM_AMAZON_CLIENT_ID",
	"BLAZIUM_AMAZON_CLIENT_SECRET",
	"BLAZIUM_NEXUS_FILE_ID",
	"BLAZIUM_NEXUS_API_KEY",
	"BLAZIUM_STOVE_GAME",
	"BLAZIUM_STOVE_USER",
	"BLAZIUM_STOVE_PASSWORD",
	"BLAZIUM_STOVE_CALLER_DETAIL",
	"BLAZIUM_STOVE_UPLOADER",
	"BLAZIUM_SNAPCRAFT_CREDENTIALS",
	"BLAZIUM_SNAPCRAFT",
	"BLAZIUM_XBOX_PRODUCT",
	"BLAZIUM_XBOX_TENANT_ID",
	"BLAZIUM_XBOX_CLIENT_ID",
	"BLAZIUM_XBOX_CLIENT_SECRET",
	"BLAZIUM_PACKAGE_UPLOADER",
	"BLAZIUM_GUMROAD_PRODUCT",
	"BLAZIUM_GUMROAD_TOKEN",
	"BLAZIUM_GUMROAD_CLI",
	"BLAZIUM_FOURTHWALL_PRODUCT",
	"BLAZIUM_FOURTHWALL_USERNAME",
	"BLAZIUM_FOURTHWALL_PASSWORD",
	"BLAZIUM_INDIEGALA_EMAIL",
	"BLAZIUM_INDIEGALA_TOKEN",
	"BLAZIUM_GALAK",
	"BLAZIUM_GAMEJOLT_GAME",
	"BLAZIUM_GAMEJOLT_PACKAGE",
	"BLAZIUM_GAMEJOLT_TOKEN",
	"BLAZIUM_GJPUSH",
	"BLAZIUM_VIVERSE_APP_ID",
	"BLAZIUM_VIVERSE_EMAIL",
	"BLAZIUM_VIVERSE_PASSWORD",
	"BLAZIUM_VIVERSE_CLI",
	"BLAZIUM_REDDIT_TOKEN",
	"BLAZIUM_DEVVIT_CLI",
	"BLAZIUM_FACEBOOK_APP_ID",
	"BLAZIUM_FACEBOOK_TOKEN",
	"BLAZIUM_TELEGRAM_BOT_TOKEN",
	"BLAZIUM_LINE_LIFF_ID",
	"BLAZIUM_LINE_CHANNEL_ID",
	"BLAZIUM_LINE_CHANNEL_SECRET",
	"BLAZIUM_WECHAT_APP_ID",
	"BLAZIUM_WECHAT_KEY",
	"BLAZIUM_WECHAT_CLI",
	"BLAZIUM_DOUYIN_APP_ID",
	"BLAZIUM_DOUYIN_TOKEN",
	"BLAZIUM_DOUYIN_CLI",
	"BLAZIUM_TIKTOK_CLIENT_KEY",
	"BLAZIUM_TIKTOK_EMAIL",
	"BLAZIUM_TIKTOK_PASSWORD",
	"BLAZIUM_TIKTOK_CLI",
	"BLAZIUM_MEITUAN_APP_ID",
	"BLAZIUM_MEITUAN_APP_SECRET",
	"BLAZIUM_MEITUAN_CLI",
	"BLAZIUM_ALIPAY_APP_ID",
	"BLAZIUM_ALIPAY_IDENTITY_KEY",
	"BLAZIUM_ALIPAY_CLI",
	"BLAZIUM_BILIBILI_USER",
	"BLAZIUM_BILIBILI_TOKEN",
	"BLAZIUM_BILIBILI_CLI",
	"BLAZIUM_ZALO_APP_ID",
	"BLAZIUM_ZALO_TOKEN",
	"BLAZIUM_ZALO_CLI",
	"BLAZIUM_OPPO_PACKAGE",
	"BLAZIUM_OPPO_CLIENT_ID",
	"BLAZIUM_OPPO_CLIENT_SECRET",
	"BLAZIUM_APTOIDE_API_KEY",
	"BUTLER_API_KEY",
	"BUTLER_STEAM_REFRESH_TOKEN",
	"BUTLER_STEAM_ACCOUNT_NAME",
	"BUTLER_STEAM_PUBLISHER_KEY",
	"BUTLER_STEAM_BRANCH_PASSWORD",
}

// EnvNamesUsed returns environment variable names referenced or currently set
// for deploy (values are never included).
func EnvNamesUsed(cfg *Config) []string {
	var names []string
	if cfg != nil {
		names = append(names, cfg.envNames...)
	}
	for _, n := range knownEnvNames {
		if strings.TrimSpace(os.Getenv(n)) != "" {
			names = append(names, n)
		}
	}
	return uniqSorted(names)
}

func uniqSorted(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, n := range in {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func collectEnvRefs(v any, dst *[]string) {
	switch t := v.(type) {
	case string:
		collectEnvRefsInString(t, dst)
	case map[string]any:
		for _, val := range t {
			collectEnvRefs(val, dst)
		}
	case []any:
		for _, val := range t {
			collectEnvRefs(val, dst)
		}
	}
}

func collectEnvRefsInString(s string, dst *[]string) {
	i := 0
	for i < len(s) {
		if s[i] != '$' {
			i++
			continue
		}
		if i+1 < len(s) && s[i+1] == '$' {
			i += 2
			continue
		}
		if i+1 < len(s) && s[i+1] == '{' {
			end := strings.IndexByte(s[i+2:], '}')
			if end < 0 {
				return
			}
			body := s[i+2 : i+2+end]
			name := body
			if j := strings.Index(body, ":-"); j >= 0 {
				name = body[:j]
			}
			if isEnvName(name) {
				*dst = append(*dst, name)
			}
			i += 3 + end
			continue
		}
		i++
	}
}
