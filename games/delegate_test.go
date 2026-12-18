package games

import (
	"testing"
)

func TestResolveChauffeurOverride(t *testing.T) {
	t.Setenv("BLAZIUM_CHAUFFEUR_BIN", "/custom/path/chauffeur")
	bin, err := resolveChauffeur()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if bin != "/custom/path/chauffeur" {
		t.Fatalf("got %q, want /custom/path/chauffeur", bin)
	}
}

func TestNewCommandDelegatesFlags(t *testing.T) {
	cmd := NewCommand(Options{})
	if !cmd.DisableFlagParsing {
		t.Fatal("expected DisableFlagParsing to be true so all flags pass through to chauffeur")
	}
	if cmd.Use != "games [chauffeur args...]" {
		t.Fatalf("unexpected Use: %q", cmd.Use)
	}
}
