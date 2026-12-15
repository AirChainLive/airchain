package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// licensedManifest is a valid node manifest with the given
// metadata.license lines, or with none.
func licensedManifest(license string) string {
	return `apiVersion: airchain.io/v1
kind: Node
metadata:
  name: test-node
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: acme
  ref: acme/test-node
` + license + `spec:
  role: generator
  provisioning:
    type: container
    image: registry.example.com/test:1.0.0
  outputs:
    - id: video_out
      media:
        type: video/v210
  integrations:
    mxl:
      role: [writer]
      flowTypes: [video]
    nmos:
      endpoint:
        port: 8080
`
}

// metadata.license is a label: every posture is pulled without a login,
// and the label says whom to ask when use needs an agreement.
func TestPull_LicenceLabel(t *testing.T) {
	cases := map[string]struct {
		license string
		want    string
	}{
		"free": {
			"  license:\n    kind: free\n    summary: \"MIT-style.\"\n    terms_url: https://acme.example/terms\n    contact: hello@acme.example\n",
			"License: Free — MIT-style. (terms https://acme.example/terms)\n",
		},
		"commercial": {
			"  license:\n    kind: commercial\n    summary: \"Per instance.\"\n    contact: licensing@acme.example\n",
			"License: Commercial — Per instance.\n  use needs an agreement with the publisher\n  contact: licensing@acme.example\n",
		},
		"unspecified": {
			"  license:\n    kind: unspecified\n    contact: licensing@acme.example\n",
			"License: Unspecified\n  the publisher has not said who may use this node; treat it as commercial\n  contact: licensing@acme.example\n",
		},
		"absent": {
			"",
			"License: Unspecified\n  the publisher has not said who may use this node; treat it as commercial\n  contact: none in the manifest\n",
		},
		"source licence only": {
			"  license: Apache-2.0\n",
			"License: Unspecified (source licence Apache-2.0)\n  the publisher has not said who may use this node; treat it as commercial\n  contact: none in the manifest\n",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := licensedManifest(tc.license)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()
			pullEnv(t, srv)

			stdout, stderr, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--insecure")
			if err != nil {
				t.Fatalf("pull: %v\n%s", err, stderr)
			}
			if stdout != body {
				t.Errorf("expected the manifest on stdout, got: %s", stdout)
			}
			if !strings.HasSuffix(stderr, "\n"+tc.want) {
				t.Errorf("stderr = %q, want it to end with %q", stderr, tc.want)
			}
		})
	}
}

// Pull sends the stored login on the resolve and on the fetch, so a
// person sees what the publisher gave them access to.
func TestPull_SendsTheStoredLogin(t *testing.T) {
	const pat = "airchain_pat_TEST"
	auth := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/resolve") {
			auth["resolve"] = r.Header.Get("Authorization")
			_, _ = w.Write([]byte(`{"ref":"acme/test-node@1.0.0","publisher":"acme","name":"test-node","version":"1.0.0"}`))
			return
		}
		auth["manifest"] = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(licensedManifest("  license:\n    kind: commercial\n    contact: licensing@acme.example\n")))
	}))
	defer srv.Close()
	pullEnv(t, srv)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), pat)

	if _, stderr, err := runRoot(t, "pull", "acme/test-node", "--insecure"); err != nil {
		t.Fatalf("pull: %v\n%s", err, stderr)
	}
	for _, req := range []string{"resolve", "manifest"} {
		if auth[req] != "Bearer "+pat {
			t.Errorf("%s: Authorization = %q, want the stored token", req, auth[req])
		}
	}
}
