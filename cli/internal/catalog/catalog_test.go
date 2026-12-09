package catalog_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AirChainLive/airchain/cli/internal/catalog"
)

func catalogRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	return filepath.Join(abs, "catalog")
}

func TestResolve_RefAgainstCatalogDir(t *testing.T) {
	got, err := catalog.Resolve("example/test-pattern", catalogRoot(t))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !strings.HasSuffix(got, "example/test-pattern.manifest.airchain.yaml") {
		t.Fatalf("unexpected path: %s", got)
	}
}

func TestResolve_RefWithVersionStripsAtSuffix(t *testing.T) {
	got, err := catalog.Resolve("example/file-record@0.1.0", catalogRoot(t))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !strings.HasSuffix(got, "file-record.manifest.airchain.yaml") {
		t.Fatalf("unexpected path: %s", got)
	}
}

// A ref resolves to an airchain file as it does to a node manifest: a
// publisher's names are one namespace, and the file's name says which
// kind the catalog holds.
func TestResolve_RefToAirchainFile(t *testing.T) {
	for _, ref := range []string{"example/quickstart", "example/file-playout@0.1.0"} {
		got, err := catalog.Resolve(ref, catalogRoot(t))
		if err != nil {
			t.Fatalf("resolve %s: %v", ref, err)
		}
		name := strings.TrimPrefix(strings.Split(ref, "@")[0], "example/")
		if !strings.HasSuffix(got, filepath.Join("example", name+".airchain")) {
			t.Fatalf("%s: unexpected path: %s", ref, got)
		}
	}
}

// A catalog directory that already names a publisher resolves both
// kinds too, and a node manifest is looked for before an airchain file.
func TestResolve_PublisherDirAndOrder(t *testing.T) {
	publisherDir := filepath.Join(catalogRoot(t), "example")
	got, err := catalog.Resolve("example/quickstart", publisherDir)
	if err != nil || !strings.HasSuffix(got, "quickstart.airchain") {
		t.Fatalf("resolve under a publisher dir: %q, %v", got, err)
	}

	dir := t.TempDir()
	for _, name := range []string{"both.manifest.airchain.yaml", "both.airchain", "yaml-form.airchain.yaml"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("kind: Node\n"), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	if got, err := catalog.Resolve("acme/both", dir); err != nil || !strings.HasSuffix(got, "both.manifest.airchain.yaml") {
		t.Errorf("a node manifest comes first: %q, %v", got, err)
	}
	if got, err := catalog.Resolve("acme/yaml-form", dir); err != nil || !strings.HasSuffix(got, "yaml-form.airchain.yaml") {
		t.Errorf("the .airchain.yaml form resolves: %q, %v", got, err)
	}
}

func TestResolve_FilePathPassesThrough(t *testing.T) {
	abs := filepath.Join(catalogRoot(t), "example", "test-pattern.manifest.airchain.yaml")
	got, err := catalog.Resolve(abs, "")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got != abs {
		t.Fatalf("expected pass-through %s, got %s", abs, got)
	}
}

func TestResolve_ErrorOnUnknownRef(t *testing.T) {
	_, err := catalog.Resolve("example/no-such-node", catalogRoot(t))
	if err == nil {
		t.Fatal("expected error for unknown ref")
	}
	for _, want := range []string{"no-such-node.manifest.airchain.yaml", "no-such-node.airchain"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error should name %s, got: %v", want, err)
		}
	}
}

func TestResolve_ErrorOnMalformedRef(t *testing.T) {
	_, err := catalog.Resolve("not-a-ref", catalogRoot(t))
	if err == nil {
		t.Fatal("expected error for ref with no slash")
	}
}

func TestResolve_ErrorOnMissingFile(t *testing.T) {
	_, err := catalog.Resolve("./does-not-exist.yaml", "")
	if err == nil {
		t.Fatal("expected error when file path missing")
	}
}

func TestResolve_EmptyTarget(t *testing.T) {
	_, err := catalog.Resolve("", catalogRoot(t))
	if err == nil {
		t.Fatal("expected error on empty target")
	}
}
