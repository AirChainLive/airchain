package manifestdigest

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const vectorDir = "../../../docs/spec/examples/manifest-digest"

type expectedFile struct {
	Vectors map[string]struct {
		Canonical      string `json:"canonical"`
		ManifestDigest string `json:"manifest_digest"`
	} `json:"vectors"`
	Invalid map[string]string `json:"invalid"`
}

func loadExpected(t *testing.T) expectedFile {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(vectorDir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var e expectedFile
	if err := json.Unmarshal(b, &e); err != nil {
		t.Fatal(err)
	}
	if len(e.Vectors) == 0 || len(e.Invalid) == 0 {
		t.Fatal("expected.json has no vectors")
	}
	return e
}

func TestVectors(t *testing.T) {
	for name, want := range loadExpected(t).Vectors {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join(vectorDir, name))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Canonicalize(src)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want.Canonical {
				t.Errorf("canonical form\n got %s\nwant %s", got, want.Canonical)
			}
			d, err := Digest(src)
			if err != nil {
				t.Fatal(err)
			}
			if d != want.ManifestDigest {
				t.Errorf("digest got %s want %s", d, want.ManifestDigest)
			}
			if err := Verify(src, want.ManifestDigest); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestInvalidVectors(t *testing.T) {
	for name := range loadExpected(t).Invalid {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join(vectorDir, name))
			if err != nil {
				t.Fatal(err)
			}
			_, err = Canonicalize(src)
			var ce *Error
			if !errors.As(err, &ce) {
				t.Fatalf("want *Error, got %v", err)
			}
		})
	}
}

func TestVerifyMismatch(t *testing.T) {
	err := Verify([]byte("a: 1\n"), Prefix+strings.Repeat("0", 64))
	if err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Fatalf("want mismatch, got %v", err)
	}
}

// ECMAScript Number::toString samples, several from RFC 8785 Appendix B.
func TestFormatNumber(t *testing.T) {
	cases := map[float64]string{
		0:                       "0",
		math.Copysign(0, -1):    "0",
		1:                       "1",
		-1.5:                    "-1.5",
		0.1:                     "0.1",
		1e-6:                    "0.000001",
		1e-7:                    "1e-7",
		123e-20:                 "1.23e-18",
		1e20:                    "100000000000000000000",
		1e21:                    "1e+21",
		1.7976931348623157e308:  "1.7976931348623157e+308",
		5e-324:                  "5e-324",
		333333333.3333333:       "333333333.3333333",
		9007199254740991:        "9007199254740991",
		4.5:                     "4.5",
		2e-3:                    "0.002",
		295147905179352830000.0: "295147905179352830000",
	}
	for f, want := range cases {
		got, err := formatNumber(f)
		if err != nil || got != want {
			t.Errorf("formatNumber(%v) = %q, %v; want %q", f, got, err, want)
		}
	}
	if _, err := formatNumber(math.NaN()); err == nil {
		t.Error("NaN accepted")
	}
}

func TestRejects(t *testing.T) {
	cases := map[string]string{
		"lone surrogate (JSON)": `{"a": "\ud800"}`,
		"lone low surrogate":    `{"a": "x\udc00"}`,
		"json duplicate key":    `{"a": 1, "a": 2}`,
		"json big int":          `{"a": 9007199254740993}`,
		"local tag":             "a: !foo x\n",
		"non-specific tag":      "a: ! 12\n",
		"non-specific, anchor":  "a: &x ! 12\n",
		"non-specific in flow":  "a: [1, ! 2]\n",
		"non-specific quoted":   "a: ! \"x\"\n",
		"non-specific on key":   "! k: 1\n",
		"non-specific on map":   "a: !\n  b: 1\n",
		"non-specific on root":  "!\na: 1\n",
		"non-specific flow map": "a: ! {b: 1}\n",
		"binary tag":            "a: !!binary aGk=\n",
		"bad explicit int":      "a: !!int 1.5\n",
		"bool key":              "true: x\n",
		"null key":              "~: x\n",
		"sequence key":          "? [a]\n: 1\n",
		"empty":                 "",
		"comment only":          "# nothing\n",
		"invalid utf-8":         "a: \xff\n",
		"alias bomb": "a: &a [x,x,x,x,x,x,x,x,x,x]\nb: &b [*a,*a,*a,*a,*a,*a,*a,*a,*a,*a]\n" +
			"c: &c [*b,*b,*b,*b,*b,*b,*b,*b,*b,*b]\nd: &d [*c,*c,*c,*c,*c,*c,*c,*c,*c,*c]\n" +
			"e: &e [*d,*d,*d,*d,*d,*d,*d,*d,*d,*d]\nf: &f [*e,*e,*e,*e,*e,*e,*e,*e,*e,*e]\n" +
			"g: &g [*f,*f,*f,*f,*f,*f,*f,*f,*f,*f]\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if c, err := Canonicalize([]byte(src)); err == nil {
				t.Fatalf("accepted: %s", c)
			}
		})
	}
}

func TestAccepts(t *testing.T) {
	cases := map[string][2]string{
		"surrogate pair (JSON)":      {"{\"a\": \"\\ud83c\\udfac\"}", `{"a":"🎬"}`},
		"escaped backslash then u":   {`{"a": "\\ud800"}`, `{"a":"\\ud800"}`},
		"flow YAML, not JSON":        {"{a: 1, b: [x]}", `{"a":1,"b":["x"]}`},
		"json whitespace and nested": {" \n[1, {\"b\": null}]\n", `[1,{"b":null}]`},
		"explicit null":              {"a: !!null ~\n", `{"a":null}`},
		"explicit long-form str":     {"a: !<tag:yaml.org,2002:str> 12\n", `{"a":"12"}`},
		"explicit float of int":      {"a: !!float 7\n", `{"a":7}`},
		"anchor on first key":        {"&k a: 1\nb: *k\n", `{"a":1,"b":"a"}`},
		"bang inside values":         {"a: \"! 12\"\nb: x ! y\nc: '!'\n", `{"a":"! 12","b":"x ! y","c":"!"}`},
		"unicode before tag":         {"é: [!!str 1, 2]\n", `{"é":["1",2]}`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Canonicalize([]byte(c[0]))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c[1] {
				t.Errorf("got %s want %s", got, c[1])
			}
		})
	}
}
