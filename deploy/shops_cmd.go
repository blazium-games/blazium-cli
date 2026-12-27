package deploy

import (
	"os"

	"github.com/blazium-games/blazium-cli/deploy/config"
	"github.com/blazium-games/blazium-cli/deploy/stores"
	"github.com/spf13/cobra"
)

const dryRunTool = "Show the command without starting it"

func snapCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.SnapInput
	cmd := uploadCommand(opts, configPath, "upload <game.snap>", "Upload a snap with snapcraft (default: does not release it to a channel)",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.File, in.Credentials = file, s.Snap.Credentials
			in.Tool, in.Progress = os.Getenv("BLAZIUM_SNAPCRAFT"), cmd.ErrOrStderr()
			return stores.Snap(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Release, "release", "", "Channels that get the snap when its check is done, such as edge or beta,edge. Everyone gets stable")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, dryRunTool)
	return cmd
}

func xboxCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.XboxInput
	cmd := uploadCommand(opts, configPath, "upload <game.msixvc|game.xvc>", "Upload a package to a branch in Partner Center with Microsoft's Package Uploader (does not publish it)",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.Package, in.Product = file, config.FirstNonEmpty(in.Product, s.Xbox.Product)
			in.Tenant, in.ClientID, in.Secret = s.Xbox.TenantID, s.Xbox.ClientID, s.Xbox.ClientSecret
			in.Tool, in.Progress = os.Getenv("BLAZIUM_PACKAGE_UPLOADER"), cmd.ErrOrStderr()
			return stores.Xbox(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Product, "product", "", "Store ID, such as 9NBLGGH4R315, or the product id in digits")
	cmd.Flags().StringVar(&in.Branch, "branch", "", "Branch that gets the package, such as Main")
	cmd.Flags().StringVar(&in.Flight, "flight", "", "Package flight that gets the package, in place of a branch")
	cmd.Flags().StringVar(&in.Market, "market-group", "", "Market group (default: the tool's own, which is default)")
	cmd.Flags().StringVar(&in.EKB, "ekb", "", "EKB file from makepkg. An .xvc needs it")
	cmd.Flags().StringVar(&in.SubVal, "subval", "", "Validation file from makepkg. An .xvc needs it")
	cmd.Flags().StringVar(&in.Symbols, "symbols", "", "ZIP file with symbols")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, dryRunTool)
	return cmd
}

func gumroadCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.GumroadInput
	cmd := uploadCommand(opts, configPath, "upload <dir|game.zip>", "Upload a Web build with Gumroad's own CLI (default: not live), or a file for buyers",
		func(cmd *cobra.Command, path string, s *config.StoresConfig) (any, error) {
			in.Path, in.Product, in.Token = path, config.FirstNonEmpty(in.Product, s.Gumroad.Product), s.Gumroad.Token
			in.Tool, in.Progress = os.Getenv("BLAZIUM_GUMROAD_CLI"), cmd.ErrOrStderr()
			return stores.Gumroad(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Product, "product", "", "Id of the product, or the last part of its address")
	cmd.Flags().BoolVar(&in.Promote, "promote", false, "Make the Web build live at once")
	cmd.Flags().BoolVar(&in.Download, "download", false, "Add the file to the downloads of the product. Buyers get it at once")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, dryRunTool)
	return cmd
}

func fourthwallCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.FourthwallInput
	cmd := uploadCommand(opts, configPath, "upload <file>", "Add a file to a digital product. Buyers of a public product get it at once",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.File, in.Product = file, config.FirstNonEmpty(in.Product, s.Fourthwall.Product)
			in.Username, in.Password = s.Fourthwall.Username, s.Fourthwall.Password
			return stores.Fourthwall(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Product, "product", "", "Id of the digital product")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Check the file and settings without contacting Fourthwall")
	return cmd
}

func indieGalaCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.IndieGalaInput
	cmd := uploadCommand(opts, configPath, "upload <dir>", "Upload a build with IndieGala's galaK (does not enable it for players)",
		func(cmd *cobra.Command, dir string, s *config.StoresConfig) (any, error) {
			in.Dir, in.Email, in.Token = dir, s.IndieGala.Email, s.IndieGala.Token
			in.Tool, in.Progress = os.Getenv("BLAZIUM_GALAK"), cmd.ErrOrStderr()
			return stores.IndieGala(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.System, "os", "", "win or lin (default: the choice of galaK)")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, dryRunTool)
	return cmd
}

func gameJoltCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.GameJoltInput
	cmd := uploadCommand(opts, configPath, "upload <game.zip>", "Add a build to a release with Game Jolt's gjpush. Players may get it at once",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.File, in.Token = file, s.GameJolt.Token
			in.Game, in.Package = config.FirstNonEmpty(in.Game, s.GameJolt.Game), config.FirstNonEmpty(in.Package, s.GameJolt.Package)
			in.Tool, in.Progress = os.Getenv("BLAZIUM_GJPUSH"), cmd.ErrOrStderr()
			return stores.GameJolt(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Game, "game", "", "Number of the game")
	cmd.Flags().StringVar(&in.Package, "package", "", "Number of the package")
	cmd.Flags().StringVar(&in.Version, "version", "", "Version of the release, such as 1.2.0")
	cmd.Flags().BoolVar(&in.Browser, "browser", false, "The ZIP file is a Web build")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, dryRunTool)
	return cmd
}

func oppoCommand(opts Options, configPath *string) *cobra.Command {
	var in stores.OppoInput
	cmd := uploadCommand(opts, configPath, "upload <game.apk>", "Upload an APK to OPPO's server (default: no version uses it yet)",
		func(cmd *cobra.Command, file string, s *config.StoresConfig) (any, error) {
			in.APK, in.Package = file, config.FirstNonEmpty(in.Package, s.Oppo.Package)
			in.ClientID, in.ClientSecret = s.Oppo.ClientID, s.Oppo.ClientSecret
			return stores.Oppo(cmd.Context(), in)
		})
	cmd.Flags().StringVar(&in.Package, "package", "", "Android package name, such as com.example.game")
	cmd.Flags().StringVar(&in.VersionCode, "version-code", "", "Version code of the APK")
	cmd.Flags().StringVar(&in.Details, "details", "", "JSON file with the texts, pictures and contacts that OPPO wants with each version")
	cmd.Flags().BoolVar(&in.Submit, "submit", false, "Send the version to review. online_type in the details decides when players get it")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "Check the files and settings without contacting OPPO")
	return cmd
}
