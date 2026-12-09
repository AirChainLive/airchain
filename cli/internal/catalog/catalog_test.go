package catalog_test

import (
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
	got, err := catalog.Resolve("mxl-examples/test-pattern", catalogRoot(t))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !strings.HasSuffix(got, "mxl-examples/test-pattern.manifest.airchain.yaml") {
		t.Fatalf("unexpected path: %s", got)
	}
}

func TestResolve_RefWithVersionStripsAtSuffix(t *testing.T) {
	got, err := catalog.Resolve("mxl-examples/file-record@0.1.0", catalogRoot(t))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !strings.HasSuffix(got, "file-record.manifest.airchain.yaml") {
		t.Fatalf("unexpected path: %s", got)
	}
}

func TestResolve_FilePathPassesThrough(t *testing.T) {
	abs := filepath.Join(catalogRoot(t), "mxl-examples", "test-pattern.manifest.airchain.yaml")
	got, err := catalog.Resolve(abs, "")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got != abs {
		t.Fatalf("expected pass-through %s, got %s", abs, got)
	}
}

func TestResolve_ErrorOnUnknownRef(t *testing.T) {
	_, err := catalog.Resolve("mxl-examples/no-such-node", catalogRoot(t))
	if err == nil {
		t.Fatal("expected error for unknown ref")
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
