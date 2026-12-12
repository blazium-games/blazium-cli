package doctor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/blazium-games/blazium-cli/output"
	"github.com/blazium-games/blazium-cli/remote"
)

func TestDeterministicSixStepInstanceResolution(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	instA := remote.RemoteInstance{ID: "AAA111", ProjectPath: dirA, Host: "127.0.0.1", MCPPort: 6511, RemotePort: 6512}
	instB := remote.RemoteInstance{ID: "BBB222", ProjectPath: dirB, Host: "127.0.0.1", MCPPort: 6521, RemotePort: 6522}
	live := []remote.RemoteInstance{instA, instB}

	// Step 1: Explicit URL wins over everything.
	r1, err := remote.ResolveInstanceDeterministic(remote.ResolveInput{ExplicitURL: "http://127.0.0.1:7777/mcp", CWD: dirA}, live)
	if err != nil || r1.Source != "step1_flag" || r1.MCPEndpoint != "http://127.0.0.1:7777/mcp" {
		t.Fatalf("step1 failed: %+v err=%v", r1, err)
	}

	// Step 2: Environment variable BLAZIUM_INSTANCE.
	t.Setenv("BLAZIUM_INSTANCE", "BBB222")
	r2, err := remote.ResolveInstanceDeterministic(remote.ResolveInput{CWD: dirA}, live)
	if err != nil || r2.Source != "step2_env" || r2.InstanceID != "BBB222" {
		t.Fatalf("step2 failed: %+v err=%v", r2, err)
	}
	t.Setenv("BLAZIUM_INSTANCE", "")

	// Step 3: Active instance file in project directory.
	if err := remote.SaveActiveInstance(dirA, "BBB222"); err != nil {
		t.Fatal(err)
	}
	r3, err := remote.ResolveInstanceDeterministic(remote.ResolveInput{CWD: dirA}, live)
	if err != nil || r3.Source != "step3_active_file" || r3.InstanceID != "BBB222" {
		t.Fatalf("step3 failed: %+v err=%v", r3, err)
	}

	// Step 4: CWD / nested subdirectory match.
	subDir := filepath.Join(dirB, "scripts", "player")
	_ = os.MkdirAll(subDir, 0o755)
	r4, err := remote.ResolveInstanceDeterministic(remote.ResolveInput{CWD: subDir}, live)
	if err != nil || r4.Source != "step4_cwd_match" || r4.InstanceID != "BBB222" {
		t.Fatalf("step4 failed: %+v err=%v", r4, err)
	}

	// Step 5: Single live instance fallback.
	otherDir := t.TempDir()
	r5, err := remote.ResolveInstanceDeterministic(remote.ResolveInput{CWD: otherDir}, []remote.RemoteInstance{instA})
	if err != nil || r5.Source != "step5_single_live" || r5.InstanceID != "AAA111" {
		t.Fatalf("step5 failed: %+v err=%v", r5, err)
	}

	// Step 6: Default localhost:6506 when no live instance matches.
	r6, err := remote.ResolveInstanceDeterministic(remote.ResolveInput{CWD: otherDir}, nil)
	if err != nil || r6.Source != "step6_default_localhost" || r6.MCPPort != 6506 {
		t.Fatalf("step6 failed: %+v err=%v", r6, err)
	}
}

func TestSemanticExitCodesAndDoctorReport(t *testing.T) {
	if code := output.ExitCodeForError(nil); code != output.ExitOK {
		t.Fatalf("nil err -> %d", code)
	}
	cases := map[string]int{
		"validation: bad arg":          output.ExitValidation,
		"no_instance: editor offline":  output.ExitNoInstance,
		"denied: read-only mode":       output.ExitDenied,
		"timeout: exceeded 5s":         output.ExitTimeoutOrCancelled,
		"cancelled: user aborted":      output.ExitTimeoutOrCancelled,
		"outcome_unknown: conn dropped": output.ExitOutcomeUnknown,
		"unsupported_headless: no gui": output.ExitUnsupportedHeadless,
	}
	for msg, want := range cases {
		if got := output.ExitCodeForError(errStr(msg)); got != want {
			t.Fatalf("ExitCodeForError(%q) = %d, want %d", msg, got, want)
		}
	}

	proj := t.TempDir()
	rep := RunDiagnostics(context.Background(), proj, false)
	if len(rep.Checks) < 4 {
		t.Fatalf("expected at least 4 diagnostic checks, got %d", len(rep.Checks))
	}
}

type errStr string

func (e errStr) Error() string { return string(e) }
