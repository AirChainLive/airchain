package cli

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func runRoot(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	root := newRoot("test")
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(args)
	err := root.Execute()
	return stdout.String(), stderr.String(), err
}

func TestRoot_HelpListsAllSixCommands(t *testing.T) {
	stdout, _, err := runRoot(t, "--help")
	if err != nil {
		t.Fatalf("help: %v", err)
	}
	for _, want := range []string{"validate", "inspect", "search", "pull", "publish", "login"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("--help output missing %q\n%s", want, stdout)
		}
	}
}

// TestPerCommand_HelpAndArgValidation drives `airchain <cmd> --help`
// for each registry-aware command — a baseline smoke test that the
// cobra wiring is intact even without registry I/O.
func TestPerCommand_HelpAndArgValidation(t *testing.T) {
	cases := []struct {
		cmd        string
		wantInHelp []string
	}{
		{"search", []string{"search", "registry", "--limit", "--offset", "--kind", "Node, Subchain or Airchain", "§4.6"}},
		{"pull", []string{"pull", "<publisher>", "--output"}},
		{"login", []string{"login", "Personal access token", "credentials.toml", "--registry names", "$AIRCHAIN_REGISTRY_URL names", "else https://airchain.live"}},
		{"publish", []string{"publish", "manifest", "--dry-run"}},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.cmd+"_help", func(t *testing.T) {
			stdout, _, err := runRoot(t, tc.cmd, "--help")
			if err != nil {
				t.Fatalf("%s --help: %v", tc.cmd, err)
			}
			for _, w := range tc.wantInHelp {
				if !strings.Contains(stdout, w) {
					t.Errorf("%s --help missing %q\n%s", tc.cmd, w, stdout)
				}
			}
		})
	}
}

func TestSearch_RequiresQuery(t *testing.T) {
	_, _, err := runRoot(t, "search")
	if err == nil {
		t.Fatal("expected error when search is called without a query")
	}
}

func TestPull_RequiresRef(t *testing.T) {
	_, _, err := runRoot(t, "pull")
	if err == nil {
		t.Fatal("expected error when pull is called without a ref")
	}
}

func TestPublish_RequiresPath(t *testing.T) {
	_, _, err := runRoot(t, "publish")
	if err == nil {
		t.Fatal("expected error when publish is called without a manifest path")
	}
}

// TestLogin_DeviceFlow_NotImplemented asserts the --device-flow
// branch returns exit-code 2 with a clear message (spec §3.2 covers
// only OAuth + PAT today; device flow is reserved).
func TestLogin_DeviceFlow_NotImplemented(t *testing.T) {
	_, _, err := runRoot(t, "login", "--device-flow")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if ee.Code != 2 {
		t.Errorf("expected exit code 2, got %d", ee.Code)
	}
	if !strings.Contains(ee.Error(), "device-flow") {
		t.Errorf("expected device-flow message, got %q", ee.Error())
	}
}

func TestValidate_HappyPath(t *testing.T) {
	abs, err := filepath.Abs("../../../catalog/example/test-pattern.manifest.airchain.yaml")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	stdout, _, err := runRoot(t, "validate", abs)
	if err != nil {
		t.Fatalf("validate failed: %v", err)
	}
	if !strings.Contains(stdout, "✓ valid") {
		t.Errorf("expected ✓ valid line, got: %s", stdout)
	}
}

func TestValidate_FailureExits1(t *testing.T) {
	abs, err := filepath.Abs("../../testdata/invalid/missing-name.yaml")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	_, stderr, err := runRoot(t, "validate", abs)
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if ee.Code != 1 {
		t.Errorf("expected exit code 1, got %d", ee.Code)
	}
	if !strings.Contains(stderr, "✗ invalid") {
		t.Errorf("expected ✗ invalid line in stderr, got: %s", stderr)
	}
}

func TestInspect_FilePath(t *testing.T) {
	abs, err := filepath.Abs("../../../catalog/example/file-record.manifest.airchain.yaml")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	stdout, _, err := runRoot(t, "inspect", abs)
	if err != nil {
		t.Fatalf("inspect failed: %v", err)
	}
	if !strings.Contains(stdout, "Record an MXL Flow to File") {
		t.Errorf("expected display name in inspect output, got: %s", stdout)
	}
}

func TestInspect_RefAgainstCatalogDir(t *testing.T) {
	cat, err := filepath.Abs("../../../catalog")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	stdout, _, err := runRoot(t, "inspect", "example/test-pattern", "--catalog-dir", cat)
	if err != nil {
		t.Fatalf("inspect ref failed: %v", err)
	}
	if !strings.Contains(stdout, "example/test-pattern") {
		t.Errorf("expected ref in inspect output, got: %s", stdout)
	}
}

func TestNewExit_FormatsMessage(t *testing.T) {
	e := NewExit(7, "boom %s", "alpha")
	if e.Code != 7 || e.Error() != "boom alpha" {
		t.Fatalf("unexpected ExitError: code=%d msg=%q", e.Code, e.Error())
	}
}

// TestValidate_ChainFileByKind asserts each kind is checked against its
// own schema.
func TestValidate_ChainFileByKind(t *testing.T) {
	for _, name := range []string{"studio-b.airchain", "source-conditioning.subchain.airchain.yaml"} {
		abs, err := filepath.Abs("../../../docs/spec/examples/" + name)
		if err != nil {
			t.Fatalf("abs: %v", err)
		}
		stdout, stderr, err := runRoot(t, "validate", abs)
		if err != nil {
			t.Fatalf("validate %s failed: %v\n%s", name, err, stderr)
		}
		if !strings.Contains(stdout, "✓ valid") {
			t.Errorf("%s: expected ✓ valid line, got: %s", name, stdout)
		}
		if stderr != "" {
			t.Errorf("%s: no gate runs without --quality, got: %s", name, stderr)
		}
	}
}
