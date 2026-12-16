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
	in.Set("airchain.live", credentials.Entry{Token: "airchain_pat_AAA"})
	in.Set("localhost:3000", credentials.Entry{Token: "dev_BBB"})
	if err := credentials.Save(path, in); err != nil {
		t.Fatalf("Save: %v", err)
	}

	out, err := credentials.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	gotA, ok := out.Get("airchain.live")
	if !ok || gotA.Token != "airchain_pat_AAA" {
		t.Errorf("airchain.live entry wrong: %+v", gotA)
	}
	gotB, ok := out.Get("localhost:3000")
	if !ok || gotB.Token != "dev_BBB" {
		t.Errorf("localhost entry wrong: %+v", gotB)
	}
}

func TestSave_FileMode0600(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file permissions are POSIX-specific")
	}
	path := filepath.Join(t.TempDir(), "creds.toml")
	s := &credentials.Store{}
	s.Set("airchain.live", credentials.Entry{Token: "x"})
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
	s.Set("airchain.live", credentials.Entry{Token: "x"})
	if err := credentials.Save(path, s); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("expected save to tighten perms to 0600, got %o", info.Mode().Perm())
	}
}

func TestDelete(t *testing.T) {
	s := &credentials.Store{}
	s.Set("host-a", credentials.Entry{Token: "a"})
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

func TestDefaultPath_UsesDotConfigWithoutXDG(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("AIRCHAIN_CREDENTIALS", "")
	got, err := credentials.DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if want := filepath.Join(tmpHome, ".config", "airchain", "credentials.toml"); got != want {
		t.Errorf("DefaultPath = %q, want %q (no ~/.config needed beforehand)", got, want)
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
	s.Set("h", credentials.Entry{Token: "t"})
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
	s.Set("h", credentials.Entry{Token: "old"})
	s.Set("h", credentials.Entry{Token: "new"})
	got, _ := s.Get("h")
	if got.Token != "new" {
		t.Errorf("expected token to be overwritten, got %q", got.Token)
	}
}

// TestLoad_IgnoresUnknownKeys: a file with a key the CLI does not know,
// such as default, loads with its tokens, and the next save leaves the
// key out.
func TestLoad_IgnoresUnknownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "creds.toml")
	file := `[registry."airchain.live"]
token = "airchain_pat_AAA"
default = true

[registry."localhost:3000"]
token = "dev_BBB"
`
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	s, err := credentials.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for host, token := range map[string]string{"airchain.live": "airchain_pat_AAA", "localhost:3000": "dev_BBB"} {
		if e, ok := s.Get(host); !ok || e.Token != token {
			t.Errorf("%s entry = %+v, want token %q", host, e, token)
		}
	}
	if err := credentials.Save(path, s); err != nil {
		t.Fatalf("Save: %v", err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if strings.Contains(string(saved), "default") {
		t.Errorf("the saved file still has the key:\n%s", saved)
	}
}
