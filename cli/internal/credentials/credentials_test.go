package credentials_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/AirChainLive/airchain/cli/internal/credentials"
)

func TestLoad_MissingFileReturnsEmptyStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "no-such-file.toml")
	s, err := credentials.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s == nil {
		t.Fatal("expected non-nil store")
	}
	if len(s.Registry) != 0 {
		t.Errorf("expected empty Registry, got %v", s.Registry)
	}
}

func TestSaveLoad_RoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "creds.toml")
	in := &credentials.Store{}
	in.Set("airchain.live", credentials.Entry{Token: "airchain_pat_AAA"}, true)
	in.Set("localhost:3000", credentials.Entry{Token: "dev_BBB"}, false)
	if err := credentials.Save(path, in); err != nil {
		t.Fatalf("Save: %v", err)
	}

	out, err := credentials.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	gotA, ok := out.Get("airchain.live")
	if !ok || gotA.Token != "airchain_pat_AAA" || !gotA.Default {
		t.Errorf("airchain.live entry wrong: %+v", gotA)
	}
	gotB, ok := out.Get("localhost:3000")
	if !ok || gotB.Token != "dev_BBB" || gotB.Default {
		t.Errorf("localhost entry wrong: %+v", gotB)
	}
	if out.DefaultHost() != "airchain.live" {
		t.Errorf("DefaultHost = %q", out.DefaultHost())
	}
}

func TestSave_FileMode0600(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file permissions are POSIX-specific")
	}
	path := filepath.Join(t.TempDir(), "creds.toml")
	s := &credentials.Store{}
	s.Set("airchain.live", credentials.Entry{Token: "x"}, true)
	if err := credentials.Save(path, s); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	mode := info.Mode().Perm()
	if mode != 0o600 {
		t.Errorf("expected mode 0600, got %o", mode)
	}
}

func TestSave_OverwriteFixesPermissiveMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions only")
	}
	path := filepath.Join(t.TempDir(), "creds.toml")
	if err := os.WriteFile(path, []byte("registry = {}\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	s := &credentials.Store{}
	s.Set("airchain.live", credentials.Entry{Token: "x"}, true)
	if err := credentials.Save(path, s); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("expected save to tighten perms to 0600, got %o", info.Mode().Perm())
	}
}

func TestSet_DefaultDemotesOthers(t *testing.T) {
	s := &credentials.Store{}
	s.Set("host-a", credentials.Entry{Token: "a"}, true)
	s.Set("host-b", credentials.Entry{Token: "b"}, true)
	a, _ := s.Get("host-a")
	b, _ := s.Get("host-b")
	if a.Default {
		t.Errorf("expected host-a to lose default after host-b set as default")
	}
	if !b.Default {
		t.Errorf("expected host-b to be default")
	}
}

func TestSet_NonDefaultLeavesExistingDefault(t *testing.T) {
	s := &credentials.Store{}
	s.Set("host-a", credentials.Entry{Token: "a"}, true)
	s.Set("host-b", credentials.Entry{Token: "b"}, false)
	a, _ := s.Get("host-a")
	if !a.Default {
		t.Error("expected host-a to remain default")
	}
}

func TestDelete(t *testing.T) {
	s := &credentials.Store{}
	s.Set("host-a", credentials.Entry{Token: "a"}, true)
	s.Delete("host-a")
	if _, ok := s.Get("host-a"); ok {
		t.Error("expected entry to be gone after Delete")
	}
}

func TestDefaultPath_RespectsXDGConfigHome(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-test")
	t.Setenv("AIRCHAIN_CREDENTIALS", "")
	got, err := credentials.DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	want := "/tmp/xdg-test/airchain/credentials.toml"
	if got != want {
		t.Errorf("DefaultPath = %q, want %q", got, want)
	}
}

func TestDefaultPath_RespectsExplicitOverride(t *testing.T) {
	t.Setenv("AIRCHAIN_CREDENTIALS", "/tmp/explicit/creds.toml")
	got, err := credentials.DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if got != "/tmp/explicit/creds.toml" {
		t.Errorf("DefaultPath = %q", got)
	}
}

func TestDefaultPath_FallsBackToHomeDotAirchainOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-specific fallback")
	}
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("AIRCHAIN_CREDENTIALS", "")
	got, err := credentials.DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if !strings.HasSuffix(got, ".airchain/credentials.toml") {
		t.Errorf("expected ~/.airchain fallback when ~/.config absent, got %s", got)
	}
}

func TestDefaultPath_PrefersXDGWhenConfigDirExists(t *testing.T) {
	tmpHome := t.TempDir()
	if err := os.Mkdir(filepath.Join(tmpHome, ".config"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("AIRCHAIN_CREDENTIALS", "")
	got, err := credentials.DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if !strings.Contains(got, filepath.Join(".config", "airchain", "credentials.toml")) {
		t.Errorf("expected XDG layout when ~/.config exists, got %s", got)
	}
}

func TestSave_CreatesParentDirectoryIfMissing(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "deeper", "more", "creds.toml")
	s := &credentials.Store{}
	s.Set("h", credentials.Entry{Token: "t"}, false)
	if err := credentials.Save(path, s); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("file not created: %v", err)
	}
}

func TestLoad_MalformedTOMLReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.toml")
	if err := os.WriteFile(path, []byte("this is not = valid = toml ="), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := credentials.Load(path); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestSet_OverwritesExistingEntry(t *testing.T) {
	s := &credentials.Store{}
	s.Set("h", credentials.Entry{Token: "old"}, false)
	s.Set("h", credentials.Entry{Token: "new"}, false)
	got, _ := s.Get("h")
	if got.Token != "new" {
		t.Errorf("expected token to be overwritten, got %q", got.Token)
	}
}

func TestDefaultHost_NoneSetReturnsEmpty(t *testing.T) {
	s := &credentials.Store{}
	s.Set("h", credentials.Entry{Token: "t"}, false)
	if h := s.DefaultHost(); h != "" {
		t.Errorf("expected empty default host, got %q", h)
	}
}
