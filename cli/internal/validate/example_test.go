package validate_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The worked example of node-manifest.md section 11 is the catalog's
// test pattern: the two files carry the same manifest below their
// header comments.
func TestWorkedExampleIsTheCatalogTestPattern(t *testing.T) {
	body := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(repoRoot(t), rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		s := string(b)
		i := strings.Index(s, "apiVersion:")
		if i < 0 {
			t.Fatalf("%s: no apiVersion line", rel)
		}
		return s[i:]
	}
	example := body("docs/spec/examples/test-pattern.node.airchain.yaml")
	catalog := body("catalog/example/test-pattern.manifest.airchain.yaml")
	if example != catalog {
		t.Errorf("docs/spec/examples/test-pattern.node.airchain.yaml differs from catalog/example/test-pattern.manifest.airchain.yaml; keep them the same manifest")
	}
}
