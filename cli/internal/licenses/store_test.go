package licenses_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/AirChainLive/airchain/cli/internal/licenses"
)

func tmpStore(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "licenses.toml")
}

func ptr(t time.Time) *time.Time { return &t }

func TestSaveLoad_RoundTrip(t *testing.T) {
	path := tmpStore(t)
	now := time.Now().UTC().Truncate(time.Second)
	exp := now.Add(24 * time.Hour)
	in := []licenses.StoredLicense{
		{
			RegistryURL: "http://localhost:3000",
			Token:       "airchain_lic_AAAAAAAAAAAAAAAAAAAAAAAA1",
			Prefix:      "airchain_lic_AAAAAAAAAAA",
			ScopeKind:   licenses.ScopePublisher,
			Publisher:   "acme",
			ExpiresAt:   &exp,
			CreatedAt:   now,
		},
		{
			RegistryURL: "http://localhost:3000",
			Token:       "airchain_lic_BBBBBBBBBBBBBBBBBBBBBBBB2",
			Prefix:      "airchain_lic_BBBBBBBBBBB",
			ScopeKind:   licenses.ScopeNode,
			Publisher:   "acme",
			NodeRef:     "acme/transcription",
			CreatedAt:   now,
		},
	}
	if err := licenses.Save(path, in); err != nil {
		t.Fatalf("Save: %v", err)
	}
	out, err := licenses.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 licenses, got %d", len(out))
	}
	if out[0].Token != in[0].Token {
		t.Errorf("token[0] = %q", out[0].Token)
	}
	if out[1].NodeRef != "acme/transcription" {
		t.Errorf("node_ref[1] = %q", out[1].NodeRef)
	}
	if out[0].ExpiresAt == nil || !out[0].ExpiresAt.Equal(exp) {
		t.Errorf("expires_at didn't round-trip: %+v", out[0].ExpiresAt)
	}
	if out[1].ExpiresAt != nil {
		t.Errorf("expected nil ExpiresAt for license 2")
	}
}

func TestLoad_MissingFileReturnsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "no-such.toml")
	out, err := licenses.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(out) != 0 {
		t.Errorf("expected empty slice, got %v", out)
	}
}

func TestSave_FileMode0600(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX only")
	}
	path := tmpStore(t)
	if err := licenses.Save(path, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "x", Prefix: "x", ScopeKind: "publisher", Publisher: "acme"},
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("expected 0600, got %o", mode)
	}
}

func TestSave_TightensPermissivePerms(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX only")
	}
	path := tmpStore(t)
	if err := os.WriteFile(path, []byte(""), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := licenses.Save(path, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "x", Prefix: "x", ScopeKind: "publisher", Publisher: "j"},
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("expected Save to fix perms to 0600, got %o", info.Mode().Perm())
	}
}

func TestAdd_UpsertOnSamePrefix(t *testing.T) {
	path := tmpStore(t)
	first := licenses.StoredLicense{
		RegistryURL: "http://localhost:3000",
		Token:       "airchain_lic_OLDOLDOLDOLDOLDOLDOLD1",
		Prefix:      "airchain_lic_OLDOLDOLDO",
		ScopeKind:   licenses.ScopePublisher,
		Publisher:   "acme",
	}
	if err := licenses.Add(path, first); err != nil {
		t.Fatalf("Add 1: %v", err)
	}
	// Same prefix but different scope/node — should overwrite.
	second := first
	second.ScopeKind = licenses.ScopeNode
	second.NodeRef = "acme/transcription"
	if err := licenses.Add(path, second); err != nil {
		t.Fatalf("Add 2: %v", err)
	}
	all, err := licenses.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(all) != 1 {
		t.Fatalf("expected 1 license after upsert, got %d", len(all))
	}
	if all[0].ScopeKind != licenses.ScopeNode || all[0].NodeRef != "acme/transcription" {
		t.Errorf("upsert did not replace fields: %+v", all[0])
	}
}

func TestAdd_DistinctRegistriesCoexist(t *testing.T) {
	path := tmpStore(t)
	a := licenses.StoredLicense{
		RegistryURL: "http://localhost:3000",
		Token:       "airchain_lic_AAAAAAAAAAAAAAAAAAAAAAAA",
		Prefix:      "airchain_lic_AAAAAAAAAAA",
		ScopeKind:   licenses.ScopePublisher,
		Publisher:   "acme",
	}
	b := a
	b.RegistryURL = "https://airchain.live"
	if err := licenses.Add(path, a); err != nil {
		t.Fatalf("Add a: %v", err)
	}
	if err := licenses.Add(path, b); err != nil {
		t.Fatalf("Add b: %v", err)
	}
	all, _ := licenses.Load(path)
	if len(all) != 2 {
		t.Fatalf("expected 2, got %d", len(all))
	}
}

func TestRemove_HappyPath(t *testing.T) {
	path := tmpStore(t)
	in := []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "tA", Prefix: "PFXAAAA", ScopeKind: "publisher", Publisher: "acme"},
		{RegistryURL: "http://localhost:3000", Token: "tB", Prefix: "PFXBBBB", ScopeKind: "publisher", Publisher: "globex"},
	}
	if err := licenses.Save(path, in); err != nil {
		t.Fatalf("Save: %v", err)
	}
	rm, ok, err := licenses.Remove(path, "PFXAAAA")
	if err != nil || !ok {
		t.Fatalf("Remove: ok=%v err=%v", ok, err)
	}
	if rm.Publisher != "acme" {
		t.Errorf("removed wrong entry: %+v", rm)
	}
	left, _ := licenses.Load(path)
	if len(left) != 1 || left[0].Publisher != "globex" {
		t.Errorf("unexpected leftover: %+v", left)
	}
}

func TestRemove_PrefixUnknown(t *testing.T) {
	path := tmpStore(t)
	if err := licenses.Save(path, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "tA", Prefix: "PFXAAAA", ScopeKind: "publisher", Publisher: "acme"},
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	_, ok, err := licenses.Remove(path, "ZZZ")
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if ok {
		t.Error("expected ok=false for unknown prefix")
	}
}

func TestFindCovering_CatalogScope(t *testing.T) {
	path := tmpStore(t)
	if err := licenses.Save(path, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "tCAT", Prefix: "tCAT", ScopeKind: licenses.ScopeCatalog},
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	matches, err := licenses.FindCovering(path, "http://localhost:3000", "anyone/anything")
	if err != nil {
		t.Fatalf("FindCovering: %v", err)
	}
	if len(matches) != 1 {
		t.Errorf("expected catalog scope to match, got %d matches", len(matches))
	}
}

func TestFindCovering_PublisherScopeMatchesOwnPublisher(t *testing.T) {
	path := tmpStore(t)
	if err := licenses.Save(path, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "t", Prefix: "p", ScopeKind: licenses.ScopePublisher, Publisher: "acme"},
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	m, _ := licenses.FindCovering(path, "http://localhost:3000", "acme/transcription")
	if len(m) != 1 {
		t.Errorf("expected publisher-scope to cover same publisher, got %d", len(m))
	}
}

func TestFindCovering_PublisherScopeRejectsOthers(t *testing.T) {
	path := tmpStore(t)
	if err := licenses.Save(path, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "t", Prefix: "p", ScopeKind: licenses.ScopePublisher, Publisher: "acme"},
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	m, _ := licenses.FindCovering(path, "http://localhost:3000", "globex/widget")
	if len(m) != 0 {
		t.Errorf("expected publisher-scope to reject other publisher, got %d", len(m))
	}
}

func TestFindCovering_NodeScopeExactRefOnly(t *testing.T) {
	path := tmpStore(t)
	if err := licenses.Save(path, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "t", Prefix: "p", ScopeKind: licenses.ScopeNode, Publisher: "acme", NodeRef: "acme/transcription"},
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	m, _ := licenses.FindCovering(path, "http://localhost:3000", "acme/transcription")
	if len(m) != 1 {
		t.Errorf("expected exact node ref to match")
	}
	m2, _ := licenses.FindCovering(path, "http://localhost:3000", "acme/compositor")
	if len(m2) != 0 {
		t.Errorf("expected node-scope NOT to match a different node")
	}
}

func TestFindCovering_ExpiredLicensesExcluded(t *testing.T) {
	path := tmpStore(t)
	past := time.Now().Add(-1 * time.Hour)
	future := time.Now().Add(1 * time.Hour)
	if err := licenses.Save(path, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "expired", Prefix: "expired", ScopeKind: licenses.ScopeCatalog, ExpiresAt: ptr(past)},
		{RegistryURL: "http://localhost:3000", Token: "future", Prefix: "future", ScopeKind: licenses.ScopeCatalog, ExpiresAt: ptr(future)},
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	m, _ := licenses.FindCovering(path, "http://localhost:3000", "acme/anything")
	if len(m) != 1 {
		t.Fatalf("expected exactly 1 active match, got %d", len(m))
	}
	if m[0].Token != "future" {
		t.Errorf("expected the non-expired license to match, got %q", m[0].Token)
	}
}

func TestFindCovering_DifferentRegistry(t *testing.T) {
	path := tmpStore(t)
	if err := licenses.Save(path, []licenses.StoredLicense{
		{RegistryURL: "https://airchain.live", Token: "t", Prefix: "p", ScopeKind: licenses.ScopeCatalog},
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	m, _ := licenses.FindCovering(path, "http://localhost:3000", "acme/x")
	if len(m) != 0 {
		t.Errorf("expected registry mismatch to filter out license, got %d", len(m))
	}
}

func TestCanonicalRegistryURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"http://localhost:3000", "http://localhost:3000"},
		{"http://localhost:3000/", "http://localhost:3000"},
		{"https://Airchain.LIVE/api/v1/", "https://airchain.live/api/v1"},
		{"", ""},
	}
	for _, c := range cases {
		if got := licenses.CanonicalRegistryURL(c.in); got != c.want {
			t.Errorf("CanonicalRegistryURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestActive_NilExpiryAlwaysActive(t *testing.T) {
	l := licenses.StoredLicense{}
	if !l.Active() {
		t.Error("nil ExpiresAt should be considered active")
	}
}

func TestActive_FuturePastBoundary(t *testing.T) {
	past := time.Now().Add(-time.Second)
	future := time.Now().Add(time.Second)
	if (licenses.StoredLicense{ExpiresAt: &past}).Active() {
		t.Error("expired license reported active")
	}
	if !(licenses.StoredLicense{ExpiresAt: &future}).Active() {
		t.Error("future license reported inactive")
	}
}

func TestCountForRegistry(t *testing.T) {
	path := tmpStore(t)
	if err := licenses.Save(path, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "a", Prefix: "a", ScopeKind: "publisher", Publisher: "acme"},
		{RegistryURL: "http://localhost:3000", Token: "b", Prefix: "b", ScopeKind: "publisher", Publisher: "globex"},
		{RegistryURL: "https://airchain.live", Token: "c", Prefix: "c", ScopeKind: "publisher", Publisher: "acme"},
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	n, err := licenses.CountForRegistry(path, "http://localhost:3000")
	if err != nil {
		t.Fatalf("CountForRegistry: %v", err)
	}
	if n != 2 {
		t.Errorf("expected 2, got %d", n)
	}
}

func TestDerivePrefix(t *testing.T) {
	long := "airchain_lic_AAAAAAAAAAAAAAAAAAAAAAAA"
	if p := licenses.DerivePrefix(long); len(p) != licenses.PrefixLen {
		t.Errorf("expected prefix len %d, got %d (%q)", licenses.PrefixLen, len(p), p)
	}
	short := "airchain_lic_x"
	if p := licenses.DerivePrefix(short); p != short {
		t.Errorf("short token shouldn't be truncated, got %q", p)
	}
}

func TestDefaultPath_RespectsExplicitOverride(t *testing.T) {
	t.Setenv("AIRCHAIN_LICENSES", "/tmp/explicit/licenses.toml")
	got, err := licenses.DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if got != "/tmp/explicit/licenses.toml" {
		t.Errorf("DefaultPath = %q", got)
	}
}

func TestDefaultPath_RespectsXDG(t *testing.T) {
	t.Setenv("AIRCHAIN_LICENSES", "")
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-test")
	got, err := licenses.DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if got != "/tmp/xdg-test/airchain/licenses.toml" {
		t.Errorf("DefaultPath = %q", got)
	}
}

func TestSave_CreatesParentDir(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "deep", "deeper", "licenses.toml")
	if err := licenses.Save(path, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "t", Prefix: "p", ScopeKind: "publisher", Publisher: "acme"},
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("file not created: %v", err)
	}
}

func TestLoad_MalformedTOMLReturnsError(t *testing.T) {
	path := tmpStore(t)
	if err := os.WriteFile(path, []byte("not = valid = toml ="), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := licenses.Load(path); err == nil || !strings.Contains(err.Error(), "parse licenses") {
		t.Fatalf("expected parse error, got %v", err)
	}
}

func TestCovers_RejectsExpired(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	l := licenses.StoredLicense{
		RegistryURL: "http://localhost:3000",
		ScopeKind:   licenses.ScopeCatalog,
		ExpiresAt:   &past,
	}
	if l.Covers("http://localhost:3000", "acme", "x") {
		t.Error("expired license should not cover anything")
	}
}
