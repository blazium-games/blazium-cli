package deploy

import (
	"os"

	"github.com/blazium-games/blazium-cli/deploy/config"
	"github.com/blazium-games/blazium-cli/deploy/stores"
	"github.com/spf13/cobra"
)

func viverseCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.ViverseInput
	cmd := uploadCommand(opts, configPath, "upload <dir>", "Upload a Web build with VIVERSE's own CLI (does not send it to review)",
		func(cmd *cobra.Command, dir string, s *config.StoresConfig) (any, error) {
			in.Dir, in.App = dir, config.FirstNonEmpty(in.App, s.Viverse.AppID)
			in.Email, in.Password = s.Viverse.Email, s.Viverse.Password
			in.Tool, in.Progress = os.Getenv("BLAZIUM_VIVERSE_CLI"), cmd.ErrOrStderr()
			return stores.Viverse(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.App, "app-id", "", "Id of the app in VIVERSE Studio")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, dryRunTool)
	return cmd
}

func redditCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.RedditInput
	cmd := uploadCommand(opts, configPath, "upload <project dir>", "Upload a Devvit project that holds a Web build (default: a private version)",
		func(cmd *cobra.Command, dir string, s *config.StoresConfig) (any, error) {
			in.Dir, in.Token = dir, s.Reddit.Token
			in.Tool, in.Progress = os.Getenv("BLAZIUM_DEVVIT_CLI"), cmd.ErrOrStderr()
			return stores.Reddit(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Version, "version", "", "Version, such as 1.2.0 (default: the next one)")
	cmd.Flags().StringVar(&in.Bump, "bump", "", "Raise this part of the version: major, minor or patch")
	cmd.Flags().BoolVar(&in.Publish, "publish", false, "Send the version to Reddit's review, together with the source code of the project")
	cmd.Flags().BoolVar(&in.Public, "public", false, "With --publish: ask for a public listing")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, dryRunTool)
	return cmd
}

func facebookCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.FacebookInput
	cmd := uploadCommand(opts, configPath, "upload <bundle.zip>", "Upload a bundle to Web Hosting through the Graph API (does not push it to players)",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.Zip, in.App, in.Token = file, config.FirstNonEmpty(in.App, s.Facebook.AppID), s.Facebook.Token
			return stores.Facebook(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.App, "app-id", "", "Number of the app in Meta's App Dashboard")
	cmd.Flags().StringVar(&in.Comment, "comment", "", "What this bundle is, such as \"Version 1.2.0\"")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Check the file and settings without contacting Meta")
	return cmd
}

func telegramCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.TelegramInput
	cmd := uploadCommand(opts, configPath, "set-url <https address>", "Point the menu button of your bot at a game on your own server (uploads nothing)",
		func(cmd *cobra.Command, address string, s *config.StoresConfig) (any, error) {
			in.URL, in.Token = address, s.Telegram.Token
			return stores.Telegram(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Text, "text", "Play", "Words on the button")
	cmd.Flags().StringVar(&in.Chat, "chat-id", "", "Change the button in this private chat only, for a test")
	cmd.Flags().BoolVar(&in.Live, "production", false, "Change the button for every player")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Check the settings without contacting Telegram")
	return cmd
}

func lineCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.LineInput
	cmd := uploadCommand(opts, configPath, "set-url <https address>", "Point a LIFF app at a game on your own server (uploads nothing)",
		func(cmd *cobra.Command, address string, s *config.StoresConfig) (any, error) {
			in.URL, in.App = address, config.FirstNonEmpty(in.App, s.Line.LiffID)
			in.ChannelID, in.ChannelSecret = s.Line.ChannelID, s.Line.ChannelSecret
			return stores.Line(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.App, "liff-id", "", "LIFF ID, such as 1234567890-AbcdEfgh")
	cmd.Flags().BoolVar(&in.Live, "production", false, "Confirm the change. Everyone who opens this LIFF app gets the new address at once")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Check the settings without contacting LINE")
	return cmd
}
