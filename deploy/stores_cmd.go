package deploy

import (
	"fmt"
	"os"
	"strings"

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
	group := func(use, short string, sub ...*cobra.Command) *cobra.Command {
		cmd := &cobra.Command{Use: use, Short: short}
		cmd.AddCommand(sub...)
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
	playCmd.Flags().StringVar(&play.Track, "track", "", "internal, alpha, beta, production or a track of your own. A device type goes in front, such as tv:qa for internal tests on Android TV (default internal)")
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
		checkCommand(opts),
		group("google-play", "Google Play uploads through the Play Developer API", playCmd),
		group("meta", "Meta Horizon Store uploads", metaCmd),
		group("poki", "Poki uploads", pokiCmd),
		group("nimble-fox", "Nimble Fox uploads", nimbleFoxCommand(opts, configPath)),
		group("sidequest", "SideQuest listing updates", questCmd),
		group("app-store", "App Store and Mac App Store uploads through the App Store Connect API", appStoreCommand(opts, configPath)),
		group("epic", "Epic Games Store uploads", epicCommand(opts, configPath)),
		group("microsoft-store", "Microsoft Store uploads", microsoftCommand(opts, configPath), microsoftPackCommand(opts, configPath)),
		group("gog", "GOG uploads", gogCommand(opts, configPath)),
		group("galaxy-store", "Samsung Galaxy Store uploads", galaxyCommand(opts, configPath)),
		group("appgallery", "Huawei AppGallery uploads", appGalleryCommand(opts, configPath)),
		group("amazon", "Amazon Appstore uploads", amazonCommand(opts, configPath)),
		group("nexus-mods", "Nexus Mods uploads", nexusCommand(opts, configPath)),
		group("stove", "STOVE uploads", stoveCommand(opts, configPath)),
		group("aptoide", "Aptoide uploads", aptoideCommand(opts, configPath)),
		group("altstore", "The source file for AltStore, SideStore and Feather", altStoreCommand(opts, configPath)),
		group("snap", "Snap Store uploads", snapCommand(opts, configPath)),
		group("xbox", "Xbox and Xbox on PC package uploads", xboxCommand(opts, configPath)),
		group("gumroad", "Gumroad uploads", gumroadCommand(opts, configPath)),
		group("fourthwall", "Fourthwall uploads", fourthwallCommand(opts, configPath)),
		group("indiegala", "IndieGala uploads", indieGalaCommand(opts, configPath)),
		group("game-jolt", "Game Jolt uploads", gameJoltCommand(opts, configPath)),
		group("viverse", "VIVERSE uploads", viverseCommand(opts, configPath)),
		group("reddit", "Reddit game uploads (Devvit)", redditCommand(opts, configPath)),
		group("facebook-instant", "Facebook Instant Games uploads", facebookCommand(opts, configPath)),
		group("telegram", "The address that a Telegram bot opens", telegramCommand(opts, configPath)),
		group("line", "The address that a LINE app opens", lineCommand(opts, configPath)),
		group("wechat", "WeChat mini game uploads", weChatCommand(opts, configPath)),
		group("douyin", "Douyin mini game uploads", douyinCommand(opts, configPath)),
		group("tiktok", "TikTok mini game uploads", tikTokCommand(opts, configPath)),
		group("meituan", "Meituan mini game uploads", meituanCommand(opts, configPath)),
		group("alipay", "Alipay mini game uploads", alipayCommand(opts, configPath)),
		group("bilibili", "Bilibili mini game uploads", bilibiliCommand(opts, configPath)),
		group("zalo", "Zalo Mini App uploads", zaloCommand(opts, configPath)),
		group("oppo", "OPPO App Market uploads", oppoCommand(opts, configPath)),
	}
}

// checkCommand prints everything it finds, and fails when a store would refuse the build.
func checkCommand(opts Options) *cobra.Command {
	var target string
	cmd := &cobra.Command{
		Use:   "check <game.apk|game.aab>",
		Short: "Check an Android build for headsets or TVs before you upload it (contacts nobody)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			res, err := stores.CheckAndroid(args[0], target)
			if err != nil {
				return err
			}
			if err := output.Write(formatOf(opts), res); err != nil {
				return err
			}
			if !res.OK {
				return fmt.Errorf("validation: %s would refuse this build, problems: %d", target, len(res.Problems))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&target, "for", "", strings.Join(stores.AndroidTargets, ", "))
	_ = cmd.MarkFlagRequired("for")
	return cmd
}

// uploadCommand is a command that takes one file and the settings of a store.
func uploadCommand(opts Options, configPath *string, use, short string, run func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error)) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := storeSettings(*configPath)
			if err != nil {
				return err
			}
			res, err := run(cmd, args[0], &cfg.Stores)
			if err != nil {
				return err
			}
			return output.Write(formatOf(opts), res)
		},
	}
}

func appStoreCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.AppStoreInput
	cmd := uploadCommand(opts, configPath, "upload <game.ipa|game.pkg>", "Upload a signed build to App Store Connect and TestFlight (does not send it to review)",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.File, in.AppID = file, config.FirstNonEmpty(in.AppID, s.AppStore.AppID)
			in.Key, in.KeyID, in.IssuerID = s.AppStore.Key, s.AppStore.KeyID, s.AppStore.IssuerID
			in.Progress = cmd.ErrOrStderr()
			return stores.AppStore(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.AppID, "app-id", "", "Apple ID of the app, a number from App Information")
	cmd.Flags().StringVar(&in.Version, "version", "", "Version, such as 1.2.0. Only a .pkg needs it")
	cmd.Flags().StringVar(&in.Build, "build", "", "Build number. Only a .pkg needs it")
	cmd.Flags().BoolVar(&in.Wait, "wait", false, "Wait until Apple has processed the build")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Check the file and settings without contacting Apple")
	return cmd
}

func epicCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.EpicInput
	cmd := uploadCommand(opts, configPath, "upload <dir>", "Upload a desktop build with Epic's BuildPatch Tool (does not release it)",
		func(cmd *cobra.Command, dir string, s *config.StoresConfig) (any, error) {
			in.Dir, in.Organization = dir, config.FirstNonEmpty(in.Organization, s.Epic.Organization)
			in.Product, in.Artifact = config.FirstNonEmpty(in.Product, s.Epic.Product), config.FirstNonEmpty(in.Artifact, s.Epic.Artifact)
			in.ClientID, in.Secret = s.Epic.ClientID, s.Epic.ClientSecret
			in.Tool, in.Progress = os.Getenv("BLAZIUM_EPIC_BUILDPATCHTOOL"), cmd.ErrOrStderr()
			return stores.Epic(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Organization, "organization", "", "Organization id from the Developer Portal")
	cmd.Flags().StringVar(&in.Product, "product", "", "Product id from Product Settings")
	cmd.Flags().StringVar(&in.Artifact, "artifact", "", "Artifact id from Artifacts and Binaries")
	cmd.Flags().StringVar(&in.Version, "version", "", "Name of this build, new for every upload and platform, such as 1.2.0-windows")
	cmd.Flags().StringVar(&in.Launch, "launch", "", "Program inside the folder that players start, such as game.exe")
	cmd.Flags().StringVar(&in.LaunchArgs, "launch-args", "", "Arguments for that program")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Show the command without starting it")
	return cmd
}

func gogCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.GOGInput
	cmd := uploadCommand(opts, configPath, "upload <project.json>", "Upload a build with GOG's Pipeline Builder (does not release it)",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.Project, in.Username, in.Password, in.BranchPassword = file, s.GOG.Username, s.GOG.Password, s.GOG.BranchPassword
			in.Tool, in.Progress = os.Getenv("BLAZIUM_GOG_PIPELINE_BUILDER"), cmd.ErrOrStderr()
			return stores.GOG(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Version, "version", "", "Version of this build, such as 1.2.0 (default: the one in the project file)")
	cmd.Flags().StringVar(&in.Branch, "branch", "", "Private branch that gets the build, such as beta (default: none)")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Show the command without starting it")
	return cmd
}

func nimbleFoxCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.NimbleFoxInput
	cmd := uploadCommand(opts, configPath, "upload <dir>", "Upload a Web build with Nimble Fox's official CLI. It is released at once",
		func(cmd *cobra.Command, dir string, _ *config.StoresConfig) (any, error) {
			in.Dir, in.Tool, in.Progress = dir, os.Getenv("BLAZIUM_NIMBLEFOX_CLI"), cmd.ErrOrStderr()
			return stores.NimbleFox(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Title, "title", "", "Title of the game")
	cmd.Flags().StringVar(&in.Description, "description", "", "One sentence about the game")
	cmd.Flags().StringVar(&in.Visibility, "visibility", "", "private, unlisted or public. Nimble Fox reviews a public listing (default: as it is)")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Show the command without starting it")
	return cmd
}

func microsoftCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.MicrosoftInput
	cmd := uploadCommand(opts, configPath, "upload <game.msix>", "Upload an MSIX package with msstore. It replaces a draft that is open (default: stays a draft)",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.Package, in.AppID = file, config.FirstNonEmpty(in.AppID, s.Microsoft.AppID)
			in.Tool, in.Progress = os.Getenv("BLAZIUM_MSSTORE_CLI"), cmd.ErrOrStderr()
			return stores.Microsoft(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.AppID, "app-id", "", "Store ID from Partner Center, such as 9NBLGGH4R315")
	cmd.Flags().StringVar(&in.Flight, "flight", "", "Id of a package flight")
	cmd.Flags().Float64Var(&in.Rollout, "rollout", 0, "Percentage of players for a gradual rollout")
	cmd.Flags().BoolVar(&in.Submit, "submit", false, "Send the update to certification")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Show the command without starting it")
	return cmd
}

func galaxyCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.GalaxyInput
	cmd := uploadCommand(opts, configPath, "upload <game.apk|game.aab>", "Add a build to the update of an app (default: stays a draft)",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.File, in.ContentID = file, config.FirstNonEmpty(in.ContentID, s.Galaxy.ContentID)
			in.AccountID, in.Key = s.Galaxy.Account, s.Galaxy.Key
			return stores.GalaxyStore(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.ContentID, "content-id", "", "12 digits of the app in Seller Portal")
	cmd.Flags().BoolVar(&in.GMS, "google-services", false, "The game uses Google services (default: as in the newest build)")
	cmd.Flags().BoolVar(&in.Submit, "submit", false, "Send the update to review")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Check the file and settings without contacting Samsung")
	return cmd
}

func appGalleryCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.AppGalleryInput
	cmd := uploadCommand(opts, configPath, "upload <game.apk|game.aab>", "Upload the package of the next version (default: stays a draft)",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.File, in.AppID = file, config.FirstNonEmpty(in.AppID, s.AppGallery.AppID)
			in.ServiceAccount, in.Progress = s.AppGallery.ServiceAccount, cmd.ErrOrStderr()
			return stores.AppGallery(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.AppID, "app-id", "", "Number of the app in AppGallery Connect")
	cmd.Flags().BoolVar(&in.China, "mainland-china", false, "Distribute the package on the Chinese mainland")
	cmd.Flags().BoolVar(&in.Submit, "submit", false, "Send the version to review. Huawei needs some minutes before that")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Check the file and settings without contacting Huawei")
	return cmd
}

func nexusCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.NexusInput
	cmd := uploadCommand(opts, configPath, "upload <mod.zip>", "Add a version to a file on a mod page. Players can download it at once",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.File, in.FileID, in.Key = file, config.FirstNonEmpty(in.FileID, s.Nexus.FileID), s.Nexus.Key
			return stores.Nexus(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.FileID, "file-id", "", "Id of the file on the mod page, not of the mod")
	cmd.Flags().StringVar(&in.Version, "version", "", "Version, such as 1.2.0")
	cmd.Flags().StringVar(&in.Name, "name", "", "Name that players see (default: the name of the archive)")
	cmd.Flags().StringVar(&in.Description, "description", "", "What is new, up to 255 characters")
	cmd.Flags().StringVar(&in.Category, "category", "main", "main, optional or miscellaneous")
	cmd.Flags().BoolVar(&in.Archive, "archive-old", false, "Move the version before this one to the archived files")
	cmd.Flags().BoolVar(&in.ModVersion, "set-mod-version", false, "Show this version on the mod page too")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Check the file and settings without contacting Nexus Mods")
	return cmd
}

func stoveCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.StoveInput
	cmd := uploadCommand(opts, configPath, "upload <dir>", "Upload a Windows build with STOVE's CLI Uploader (does not send it to review)",
		func(cmd *cobra.Command, dir string, s *config.StoresConfig) (any, error) {
			in.Dir, in.Game = dir, config.FirstNonEmpty(in.Game, s.Stove.Game)
			in.User, in.Password, in.CallerDetail = s.Stove.User, s.Stove.Password, s.Stove.CallerDetail
			in.Tool, in.Progress = os.Getenv("BLAZIUM_STOVE_UPLOADER"), cmd.ErrOrStderr()
			return stores.Stove(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Game, "game", "", "Game id from STOVE Studio, such as GM-20A5-67F4E943_IND")
	cmd.Flags().StringVar(&in.Description, "description", "", "What this build is, up to 60 characters, such as \"Version 1.2.0\"")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Show the command without starting it")
	return cmd
}

func aptoideCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.AptoideInput
	cmd := uploadCommand(opts, configPath, "upload <game.apk>", "Upload a new version of an app (default: waits for your approval in the console)",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.APK, in.Key = file, s.Aptoide.Key
			return stores.Aptoide(cmd.Context(), in)
		})
	cmd.Flags().StringArrayVar(&in.OBBs, "obb", nil, "OBB file that belongs to the APK (repeatable)")
	cmd.Flags().StringArrayVar(&in.Notes, "release-notes", nil, "Notes as <language>=<text>, such as en=New levels (repeatable)")
	cmd.Flags().StringVar(&in.Billing, "billing", "none", "none, or aptoide-sdk when the game sells with Aptoide's SDK")
	cmd.Flags().BoolVar(&in.Submit, "submit", false, "Send the version to review")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Check the files and settings without contacting Aptoide")
	return cmd
}

func altStoreCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.AltStoreInput
	cmd := uploadCommand(opts, configPath, "source <game.ipa>", "Add a version to a source file, or make the file (contacts nobody)",
		func(_ *cobra.Command, file string, _ *config.StoresConfig) (any, error) {
			in.IPA = file
			return stores.AltStore(in)
		})
	cmd.Flags().StringVar(&in.Source, "source", "source.json", "The source file")
	cmd.Flags().StringVar(&in.URL, "url", "", "https address where players download this version")
	cmd.Flags().StringVar(&in.Name, "name", "", "Name of the source (default for a new source: the developer)")
	cmd.Flags().StringVar(&in.Developer, "developer", "", "Name of the developer. A new app needs it")
	cmd.Flags().StringVar(&in.Description, "description", "", "Text about the game. A new app needs it")
	cmd.Flags().StringVar(&in.Icon, "icon", "", "https address of the icon. A new app needs it")
	cmd.Flags().StringVar(&in.Category, "category", "", "Category of the app (default for a new app: games)")
	cmd.Flags().StringVar(&in.Notes, "notes", "", "What is new in this version")
	cmd.Flags().StringVar(&in.MarketplaceID, "marketplace-id", "", "AltStore PAL: Apple ID of the app, a number from App Store Connect")
	cmd.Flags().Int64Var(&in.Size, "size", 0, "AltStore PAL: bytes of one file in the folder variant of Apple's package")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Show what the source would say without writing it")
	return cmd
}

func amazonCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.AmazonInput
	cmd := uploadCommand(opts, configPath, "upload <game.apk>", "Replace the APK in the upcoming version of an app (default: stays a draft)",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.File, in.AppID = file, config.FirstNonEmpty(in.AppID, s.Amazon.AppID)
			in.ClientID, in.ClientSecret = s.Amazon.ClientID, s.Amazon.ClientSecret
			return stores.Amazon(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.AppID, "app-id", "", "Package name, or app id from the developer console")
	cmd.Flags().StringVar(&in.APK, "apk", "", "Id of the APK to replace, when the app has several")
	cmd.Flags().BoolVar(&in.UseOpen, "use-open", false, "Put the build into the upcoming version that is already open")
	cmd.Flags().BoolVar(&in.Submit, "submit", false, "Send the version to review")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Check the file and settings without contacting Amazon")
	return cmd
}

func microsoftPackCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.MSIXInput
	cmd := uploadCommand(opts, configPath, "pack <dir>", "Pack a Windows export as MSIX for the Microsoft Store (needs the Windows SDK, contacts nobody)",
		func(cmd *cobra.Command, dir string, s *config.StoresConfig) (any, error) {
			in.Dir, in.Name = dir, config.FirstNonEmpty(in.Name, s.Microsoft.IdentityName)
			in.Publisher = config.FirstNonEmpty(in.Publisher, s.Microsoft.Publisher)
			in.PublisherName = config.FirstNonEmpty(in.PublisherName, s.Microsoft.PublisherName)
			in.Tool, in.Progress = os.Getenv("BLAZIUM_MAKEAPPX"), cmd.ErrOrStderr()
			return stores.PackMSIX(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Launch, "launch", "", "Program inside the folder that players start, such as game.exe")
	cmd.Flags().StringVar(&in.Version, "version", "", "Version, such as 1.2.0. It must be higher than the one in the store")
	cmd.Flags().StringVar(&in.Logo, "logo", "", "Square PNG of at least 150x150 for the Start menu and taskbar")
	cmd.Flags().StringVar(&in.Title, "title", "", "Name of the game, as reserved in Partner Center")
	cmd.Flags().StringVar(&in.Name, "identity-name", "", "Package/Identity/Name from Product identity in Partner Center")
	cmd.Flags().StringVar(&in.Publisher, "publisher", "", "Package/Identity/Publisher from Product identity, starts with CN=")
	cmd.Flags().StringVar(&in.PublisherName, "publisher-name", "", "Package/Properties/PublisherDisplayName from Product identity")
	cmd.Flags().StringVar(&in.Arch, "arch", "x64", "x64, x86 or arm64")
	cmd.Flags().StringVar(&in.Out, "out", "game.msix", "File to write")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Check the files and settings without packing")
	return cmd
}
