package deploy

import (
	"os"

	"github.com/blazium-games/blazium-cli/deploy/config"
	"github.com/blazium-games/blazium-cli/deploy/stores"
	"github.com/blazium-games/blazium-cli/output"
	"github.com/spf13/cobra"
)

func storeSettings(path string) (*config.Config, error) {
	cfg, err := loadConfig(path)
	if cfg == nil && err == nil {
		cfg = config.FromEnv()
	}
	return cfg, err
}

func storeCommands(opts Options, configPath *string) []*cobra.Command {
	group := func(use, short string, sub *cobra.Command) *cobra.Command {
		cmd := &cobra.Command{Use: use, Short: short}
		cmd.AddCommand(sub)
		return cmd
	}

	var play stores.PlayInput
	playCmd := &cobra.Command{
		Use:   "upload <game.aab>",
		Short: "Upload an app bundle and put it on a track (default: a draft on internal)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := storeSettings(*configPath)
			if err != nil {
				return err
			}
			in := play
			in.Bundle = args[0]
			in.Package = config.FirstNonEmpty(in.Package, cfg.Stores.GooglePlay.Package)
			in.Track = config.FirstNonEmpty(in.Track, cfg.Stores.GooglePlay.Track, "internal")
			in.ServiceAccount = cfg.Stores.GooglePlay.ServiceAccount
			res, err := stores.GooglePlay(cmd.Context(), in)
			if err != nil {
				return err
			}
			return output.Write(formatOf(opts), res)
		},
	}
	playCmd.Flags().StringVar(&play.Package, "package", "", "Android package name, such as com.example.game")
	playCmd.Flags().StringVar(&play.Track, "track", "", "internal, alpha, beta, production or a track of your own (default internal)")
	playCmd.Flags().StringVar(&play.Status, "status", "draft", "draft, completed (everyone on the track) or inProgress (staged)")
	playCmd.Flags().Float64Var(&play.UserFraction, "user-fraction", 0, "Share of players for --status inProgress, such as 0.1")
	playCmd.Flags().StringVar(&play.Name, "name", "", "Release name (default: the version name of the bundle)")
	playCmd.Flags().StringArrayVar(&play.Notes, "release-notes", nil, "Notes as <language>=<text>, such as en-US=New levels (repeatable)")
	playCmd.Flags().BoolVar(&play.CancelReview, "cancel-review", false, "Replace changes that Google is reviewing now")
	playCmd.Flags().BoolVar(&play.HoldReview, "hold-review", false, "Do not send the changes to review. Send them in Play Console")
	playCmd.Flags().BoolVar(&play.DryRun, "dry-run", false, "Check the bundle and settings without contacting Google")

	var meta stores.MetaInput
	metaCmd := &cobra.Command{
		Use:   "upload <game.apk>",
		Short: "Upload a Quest build to a release channel with ovr-platform-util",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := storeSettings(*configPath)
			if err != nil {
				return err
			}
			in := meta
			in.APK = args[0]
			in.AppID = config.FirstNonEmpty(in.AppID, cfg.Stores.Meta.AppID)
			in.Secret = cfg.Stores.Meta.AppSecret
			in.Channel = config.FirstNonEmpty(in.Channel, cfg.Stores.Meta.Channel)
			in.AgeGroup = config.FirstNonEmpty(in.AgeGroup, cfg.Stores.Meta.AgeGroup)
			in.Tool = os.Getenv("BLAZIUM_OVR_PLATFORM_UTIL")
			in.Progress = cmd.ErrOrStderr()
			res, err := stores.Meta(cmd.Context(), in)
			if err != nil {
				return err
			}
			return output.Write(formatOf(opts), res)
		},
	}
	metaCmd.Flags().StringVar(&meta.AppID, "app-id", "", "App id from Meta's dashboard")
	metaCmd.Flags().StringVar(&meta.Channel, "channel", "", "Release channel, such as alpha")
	metaCmd.Flags().StringVar(&meta.AgeGroup, "age-group", "", "TEENS_AND_ADULTS, MIXED_AGES or CHILDREN")
	metaCmd.Flags().StringVar(&meta.Notes, "notes", "", "Release notes")
	metaCmd.Flags().BoolVar(&meta.Draft, "draft", false, "Upload as a draft")
	metaCmd.Flags().BoolVar(&meta.Store, "production", false, "Allow the channel store, which players get")
	metaCmd.Flags().BoolVar(&meta.DryRun, "dry-run", false, "Show the command without starting it")

	var poki stores.PokiInput
	pokiCmd := &cobra.Command{
		Use:   "upload <dir>",
		Short: "Create a version from a Web build with Poki's official CLI (does not make it live)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := storeSettings(*configPath)
			if err != nil {
				return err
			}
			in := poki
			in.Dir = args[0]
			in.Game = config.FirstNonEmpty(in.Game, cfg.Stores.Poki.Game)
			in.Tool = os.Getenv("BLAZIUM_POKI_CLI")
			in.Progress = cmd.ErrOrStderr()
			res, err := stores.Poki(cmd.Context(), in)
			if err != nil {
				return err
			}
			return output.Write(formatOf(opts), res)
		},
	}
	pokiCmd.Flags().StringVar(&poki.Game, "game", "", "Game id from Poki for Developers")
	pokiCmd.Flags().StringVar(&poki.Label, "label", "", "Version label")
	pokiCmd.Flags().StringVar(&poki.Notes, "notes", "", "Version notes")
	pokiCmd.Flags().BoolVar(&poki.Wait, "wait", false, "Wait until Poki has processed the build")
	pokiCmd.Flags().BoolVar(&poki.DryRun, "dry-run", false, "Show the command without starting it")

	var quest stores.SideQuestInput
	questCmd := &cobra.Command{
		Use:   "notify",
		Short: "Tell SideQuest about a new version of a listing",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := storeSettings(*configPath)
			if err != nil {
				return err
			}
			in := quest
			in.Webhook = cfg.Stores.SideQuest.Webhook
			res, err := stores.SideQuest(cmd.Context(), in)
			if err != nil {
				return err
			}
			return output.Write(formatOf(opts), res)
		},
	}
	questCmd.Flags().StringVar(&quest.VersionCode, "version-code", "", "Version code of the APK")
	questCmd.Flags().StringVar(&quest.URL, "url", "", "https address of the new APK. It replaces the APK address of the listing")
	questCmd.Flags().BoolVar(&quest.DryRun, "dry-run", false, "Check the settings without contacting SideQuest")

	return []*cobra.Command{
		group("google-play", "Google Play uploads through the Play Developer API", playCmd),
		group("meta", "Meta Horizon Store uploads", metaCmd),
		group("poki", "Poki uploads", pokiCmd),
		group("sidequest", "SideQuest listing updates", questCmd),
	}
}
