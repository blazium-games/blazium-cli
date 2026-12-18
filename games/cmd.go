package games

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

// Options configures games Cobra commands.
type Options struct {
	Format *string
}

// resolveChauffeur locates the chauffeur binary (Blazium Games platform CLI).
// Set BLAZIUM_CHAUFFEUR_BIN to override discovery.
func resolveChauffeur() (string, error) {
	if override := strings.TrimSpace(os.Getenv("BLAZIUM_CHAUFFEUR_BIN")); override != "" {
		return override, nil
	}
	if p, err := exec.LookPath("chauffeur"); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("chauffeur (Blazium Games platform CLI) was not found on PATH; install it from https://github.com/blazium-games/games_cli or set BLAZIUM_CHAUFFEUR_BIN")
}

// NewCommand returns `blazium-cli games`, which delegates all Blazium Games
// platform commands directly to `chauffeur` so platform logic lives in one place.
func NewCommand(opts Options) *cobra.Command {
	_ = opts
	cmd := &cobra.Command{
		Use:     "games [chauffeur args...]",
		Aliases: []string{"chauffeur"},
		Short:   "Delegate Blazium Games platform commands to chauffeur",
		Long: `Blazium Games platform CLI integration.

blazium-cli focuses on the Blazium Engine; all Blazium Games platform commands
(builds, chunked uploads, analytics convert/sync, crashes, bugs, media, SAPI,
lobby, items, etc.) are owned by chauffeur (blazium.games/games_cli) and
delegated directly with all flags, arguments, and environment variables intact.`,
		DisableFlagParsing: true,
		SilenceUsage:       true,
		RunE: func(cmd *cobra.Command, args []string) error {
			bin, err := resolveChauffeur()
			if err != nil {
				return err
			}
			c := exec.Command(bin, args...)
			c.Stdin = cmd.InOrStdin()
			c.Stdout = cmd.OutOrStdout()
			c.Stderr = cmd.ErrOrStderr()
			c.Env = os.Environ()
			if err := c.Run(); err != nil {
				var exitErr *exec.ExitError
				if errors.As(err, &exitErr) {
					return fmt.Errorf("chauffeur exited with code %d", exitErr.ExitCode())
				}
				return fmt.Errorf("failed to run chauffeur: %w", err)
			}
			return nil
		},
	}
	return cmd
}
