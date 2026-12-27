package deploy

import (
	"context"
	"os"

	"github.com/blazium-games/blazium-cli/deploy/config"
	"github.com/blazium-games/blazium-cli/deploy/stores"
	"github.com/spf13/cobra"
)

// miniGame is what differs between the commands for mini games.
type miniGame struct {
	short    string
	appFlag  string
	appText  string
	tool     string // Variable with the path of an installed tool.
	version  bool   // False: the platform counts, or reads it from the project.
	run      func(context.Context, stores.MiniGameInput) (*stores.ToolResult, error)
	settings func(*config.StoresConfig) (app, email, secret string)
}

func miniGameCommand(opts Options, configPath *string, game miniGame) *cobra.Command {
	in := &stores.MiniGameInput{Robot: 1}
	cmd := uploadCommand(opts, configPath, "upload <dir>", game.short,
		func(cmd *cobra.Command, dir string, s *config.StoresConfig) (any, error) {
			app, email, secret := game.settings(s)
			in.Dir, in.App, in.Email, in.Secret = dir, config.FirstNonEmpty(in.App, app), email, secret
			in.Tool, in.Progress = os.Getenv(game.tool), cmd.ErrOrStderr()
			return game.run(cmd.Context(), *in)
		})
	cmd.Flags().StringVar(&in.App, game.appFlag, "", game.appText)
	if game.version {
		cmd.Flags().StringVar(&in.Version, "version", "", "Version, such as 1.2.0")
	}
	cmd.Flags().StringVar(&in.Notes, "notes", "", "One line about this version")
	switch game.tool {
	case "BLAZIUM_WECHAT_CLI":
		cmd.Flags().IntVar(&in.Robot, "robot", 1, "Number of the upload robot, 1 to 30. Each one keeps its own development version")
	case "BLAZIUM_DOUYIN_CLI":
		cmd.Flags().StringVar(&in.Channel, "channel", "", "Number of a test channel (default: the standard one)")
	}
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, dryRunTool)
	return cmd
}

func weChatCommand(opts Options, configPath *string) *cobra.Command {
	return miniGameCommand(opts, configPath, miniGame{
		short:   "Upload a mini game project with WeChat's miniprogram-ci (a development version)",
		appFlag: "app-id", appText: "AppID of the mini game", tool: "BLAZIUM_WECHAT_CLI", version: true, run: stores.WeChat,
		settings: func(s *config.StoresConfig) (string, string, string) { return s.WeChat.AppID, "", s.WeChat.Key },
	})
}

func douyinCommand(opts Options, configPath *string) *cobra.Command {
	return miniGameCommand(opts, configPath, miniGame{
		short:   "Upload a mini game project with Douyin's tma (a test version)",
		appFlag: "app-id", appText: "AppID of the mini game, the same as in project.config.json", tool: "BLAZIUM_DOUYIN_CLI", version: true, run: stores.Douyin,
		settings: func(s *config.StoresConfig) (string, string, string) { return s.Douyin.AppID, "", s.Douyin.Token },
	})
}

func tikTokCommand(opts Options, configPath *string) *cobra.Command {
	return miniGameCommand(opts, configPath, miniGame{
		short:   "Upload a mini game project with TikTok's ttmg (does not send it to review)",
		appFlag: "client-key", appText: "Client key of the mini game", tool: "BLAZIUM_TIKTOK_CLI", run: stores.TikTok,
		settings: func(s *config.StoresConfig) (string, string, string) {
			return s.TikTok.ClientKey, s.TikTok.Email, s.TikTok.Password
		},
	})
}

func meituanCommand(opts Options, configPath *string) *cobra.Command {
	return miniGameCommand(opts, configPath, miniGame{
		short:   "Upload a mini game project with Meituan's mgc (a development version)",
		appFlag: "app-id", appText: "AppID of the mini game", tool: "BLAZIUM_MEITUAN_CLI", run: stores.Meituan,
		settings: func(s *config.StoresConfig) (string, string, string) {
			return s.Meituan.AppID, "", s.Meituan.AppSecret
		},
	})
}

func alipayCommand(opts Options, configPath *string) *cobra.Command {
	return miniGameCommand(opts, configPath, miniGame{
		short:   "Upload a mini game project with Alipay's minidev (a development version)",
		appFlag: "app-id", appText: "AppID of the mini game", tool: "BLAZIUM_ALIPAY_CLI", version: true, run: stores.Alipay,
		settings: func(s *config.StoresConfig) (string, string, string) {
			return s.Alipay.AppID, "", s.Alipay.IdentityKey
		},
	})
}

func bilibiliCommand(opts Options, configPath *string) *cobra.Command {
	return miniGameCommand(opts, configPath, miniGame{
		short:   "Upload a mini game project with Bilibili's bili-sgame-cli (a development version)",
		appFlag: "user", appText: "Number of your Bilibili account", tool: "BLAZIUM_BILIBILI_CLI", run: stores.Bilibili,
		settings: func(s *config.StoresConfig) (string, string, string) {
			return s.Bilibili.User, "", s.Bilibili.Token
		},
	})
}

func zaloCommand(opts Options, configPath *string) *cobra.Command {
	return miniGameCommand(opts, configPath, miniGame{
		short:   "Upload a small mini app with Zalo's zmp (a development version, up to 3 MB for each file)",
		appFlag: "app-id", appText: "Number of the Mini App", tool: "BLAZIUM_ZALO_CLI", run: stores.Zalo,
		settings: func(s *config.StoresConfig) (string, string, string) { return s.Zalo.AppID, "", s.Zalo.Token },
	})
}
