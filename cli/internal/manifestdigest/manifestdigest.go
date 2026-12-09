// Package manifestdigest computes the canonical form and the manifest
// digest of a node manifest, a sub-chain document or an airchain file
// (registry-api.md).
//
// The canonical form is the manifest parsed under the YAML 1.2 core
// schema, checked to be I-JSON (RFC 7493) and serialized with the JSON
// Canonicalization Scheme (RFC 8785). The manifest digest is
// "sha256:" followed by the lowercase hex SHA-256 of those bytes.
//
// gopkg.in/yaml.v3 is used only as a parser. Its scalar resolution
// mixes YAML 1.1 and 1.2 rules (`017` is octal, `1_000` is an int,
// dates become timestamps, `<<` is a merge key), so this package walks
// the node tree and resolves plain scalars itself, with the core
// schema's regular expressions (YAML 1.2.2 §10.3.2).
package manifestdigest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Prefix is the algorithm prefix of every manifest digest.
const Prefix = "sha256:"

// maxNodes bounds alias expansion (a "billion laughs" document).
const maxNodes = 1 << 20

// Error is returned for a manifest that has no canonical form: it is
// not valid YAML, uses a tag outside the core schema, has a non-string
// or duplicate key, or a number that is not I-JSON.
type Error struct{ Msg string }

func (e *Error) Error() string { return "manifest canonical form: " + e.Msg }

func errorf(format string, a ...any) error { return &Error{Msg: fmt.Sprintf(format, a...)} }

// Canonicalize returns the canonical form of a YAML or JSON manifest
// (JSON is parsed as YAML 1.2, of which it is a subset).
func Canonicalize(src []byte) ([]byte, error) {
	v, err := Parse(src)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := writeJCS(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Digest returns the manifest digest ("sha256:<hex>") of a YAML or
// JSON manifest.
func Digest(src []byte) (string, error) {
	canon, err := Canonicalize(src)
	if err != nil {
		return "", err
	}
	return OfCanonical(canon), nil
}

// OfCanonical returns the manifest digest of bytes already in
// canonical form.
func OfCanonical(canon []byte) string {
	sum := sha256.Sum256(canon)
	return Prefix + hex.EncodeToString(sum[:])
}

// Verify checks that src has the manifest digest want.
func Verify(src []byte, want string) error {
	got, err := Digest(src)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("manifest digest mismatch: registry says %s, content is %s", want, got)
	}
	return nil
}

// Parse parses a YAML 1.2 or JSON document into JSON values:
// nil, bool, float64, string, []any and map[string]any.
//
// Input that starts with '{' or '[' and is well-formed JSON is read
// with a JSON decoder; anything else is read as YAML. The two agree on
// every JSON document, except that yaml.v3 rejects UTF-16 surrogate
// pair escapes ("\ud83c\udfac"), which JSON allows.
func Parse(src []byte) (any, error) {
	if !utf8.Valid(src) {
		return nil, errorf("not valid UTF-8")
	}
	if t := bytes.TrimLeft(src, " \t\r\n"); len(t) > 0 && (t[0] == '{' || t[0] == '[') {
		v, err := parseJSON(src)
		var syn *json.SyntaxError
		if err == nil || !errors.As(err, &syn) {
			return v, err
		}
	}
	src, restore := protectNonBreaks(src)
	dec := yaml.NewDecoder(bytes.NewReader(src))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errorf("empty document")
		}
		return nil, errorf("%s", err.Error())
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errorf("a manifest is a single YAML document")
	}
	c := &converter{restore: restore, lines: splitLines(src)}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 {
		return nil, errorf("empty document")
	}
	return c.value(doc.Content[0], 0)
}

type converter struct {
	nodes   int
	restore *strings.Replacer
	lines   [][]rune // source lines, for nonSpecificTag
}

func splitLines(src []byte) [][]rune {
	parts := strings.Split(string(src), "\n")
	out := make([][]rune, len(parts))
	for i, p := range parts {
		out[i] = []rune(p)
	}
	return out
}

// nonSpecificTag reports whether the node carries the non-specific tag
// "!" (as in `! 12`). The core schema does not define it, so §3.2
// rejects it, but yaml.v3 drops it while parsing: the node comes back
// untagged and is resolved as if "!" were absent. The node's Line and
// Column point at the start of its properties (anchor and tag), so the
// tag is read back from the source there.
func (c *converter) nonSpecificTag(n *yaml.Node) bool {
	if n.Line < 1 || n.Line > len(c.lines) || n.Column < 1 {
		return false
	}
	// A block mapping starts where its first key starts; properties
	// written there belong to the key, which is checked on its own.
	if n.Kind == yaml.MappingNode && len(n.Content) > 0 &&
		n.Content[0].Line == n.Line && n.Content[0].Column == n.Column {
		return false
	}
	line, col := n.Line-1, n.Column-1
	if col > len(c.lines[line]) {
		return false
	}
	text := c.lines[line][col:]
	for {
		// Properties may be separated by spaces, tabs or line breaks.
		for len(text) == 0 || text[0] == ' ' || text[0] == '\t' || text[0] == '\r' {
			if len(text) == 0 {
				line++
				if line >= len(c.lines) {
					return false
				}
				text = c.lines[line]
				continue
			}
			text = text[1:]
		}
		if text[0] != '!' && text[0] != '&' {
			return false
		}
		end := 1
		for end < len(text) && !strings.ContainsRune(" \t\r,[]{}", text[end]) {
			end++
		}
		if text[0] == '!' && end == 1 {
			return true
		}
		text = text[end:]
	}
}

// nonBreaks are the characters YAML 1.1 treated as line breaks and
// YAML 1.2 (§5.4) treats as ordinary content: NEL, LS and PS. yaml.v3
// still folds them as breaks, so Parse swaps each raw occurrence for a
// private-use character absent from the input and swaps it back in
// every scalar. Escaped forms ("\u2028") are unaffected either way.
var nonBreaks = []rune{'\u0085', '\u2028', '\u2029'}

func protectNonBreaks(src []byte) ([]byte, *strings.Replacer) {
	s := string(src)
	if !strings.ContainsAny(s, string(nonBreaks)) {
		return src, nil
	}
	var fwd, back []string
	next := rune(0xF0000) // Supplementary Private Use Area-A
	for _, r := range nonBreaks {
		for strings.ContainsRune(s, next) {
			next++
		}
		fwd = append(fwd, string(r), string(next))
		back = append(back, string(next), string(r))
		next++
	}
	return []byte(strings.NewReplacer(fwd...).Replace(s)), strings.NewReplacer(back...)
}

func (c *converter) value(n *yaml.Node, depth int) (any, error) {
	c.nodes++
	if c.nodes > maxNodes {
		return nil, errorf("document expands to more than %d nodes", maxNodes)
	}
	if depth > 1000 {
		return nil, errorf("document nested too deeply (alias cycle?)")
	}
	tagged := n.Style&yaml.TaggedStyle != 0
	if n.Kind != yaml.AliasNode && c.nonSpecificTag(n) {
		return nil, errorf("line %d: the non-specific tag ! is not in the YAML 1.2 core schema", n.Line)
	}
	switch n.Kind {
	case yaml.AliasNode:
		if n.Alias == nil {
			return nil, errorf("line %d: unknown alias", n.Line)
		}
		return c.value(n.Alias, depth+1)
	case yaml.SequenceNode:
		if tagged && n.Tag != "!!seq" {
			return nil, errorf("line %d: tag %s is not in the YAML 1.2 core schema", n.Line, n.Tag)
		}
		out := make([]any, 0, len(n.Content))
		for _, child := range n.Content {
			v, err := c.value(child, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case yaml.MappingNode:
		if tagged && n.Tag != "!!map" {
			return nil, errorf("line %d: tag %s is not in the YAML 1.2 core schema", n.Line, n.Tag)
		}
		out := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			kn := n.Content[i]
			k, err := c.value(kn, depth+1)
			if err != nil {
				return nil, err
			}
			ks, ok := k.(string)
			if !ok {
				return nil, errorf("line %d: mapping key %q is not a string", kn.Line, kn.Value)
			}
			if _, dup := out[ks]; dup {
				return nil, errorf("line %d: duplicate key %q", kn.Line, ks)
			}
			v, err := c.value(n.Content[i+1], depth+1)
			if err != nil {
				return nil, err
			}
			out[ks] = v
		}
		return out, nil
	case yaml.ScalarNode:
		v, err := scalar(n)
		if str, ok := v.(string); ok && c.restore != nil {
			v = c.restore.Replace(str)
		}
		return v, err
	}
	return nil, errorf("line %d: unexpected YAML node", n.Line)
}

var (
	reNull  = regexp.MustCompile(`^(?:~|null|Null|NULL|)$`)
	reBool  = regexp.MustCompile(`^(?:true|True|TRUE|false|False|FALSE)$`)
	reInt10 = regexp.MustCompile(`^[-+]?[0-9]+$`)
	reInt8  = regexp.MustCompile(`^0o[0-7]+$`)
	reInt16 = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)
	reFloat = regexp.MustCompile(`^[-+]?(?:\.[0-9]+|[0-9]+(?:\.[0-9]*)?)(?:[eE][-+]?[0-9]+)?$`)
	reInf   = regexp.MustCompile(`^[-+]?(?:\.inf|\.Inf|\.INF)$`)
	reNaN   = regexp.MustCompile(`^(?:\.nan|\.NaN|\.NAN)$`)
)

// scalar resolves a scalar node under the YAML 1.2 core schema.
func scalar(n *yaml.Node) (any, error) {
	s := n.Value
	if n.Style&yaml.TaggedStyle != 0 {
		switch n.Tag {
		case "!!str":
			return s, nil
		case "!!null":
			if reNull.MatchString(s) {
				return nil, nil
			}
		case "!!bool":
			if reBool.MatchString(s) {
				return s[0] == 't' || s[0] == 'T', nil
			}
		case "!!int":
			if v, ok, err := intValue(s); ok {
				return v, lineErr(n, err)
			}
		case "!!float":
			if v, ok, err := floatValue(s); ok {
				return v, lineErr(n, err)
			}
		default:
			return nil, errorf("line %d: tag %s is not in the YAML 1.2 core schema", n.Line, n.Tag)
		}
		return nil, errorf("line %d: %q is not a valid %s", n.Line, s, n.Tag)
	}
	if n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return s, nil
	}
	switch {
	case reNull.MatchString(s):
		return nil, nil
	case reBool.MatchString(s):
		return s[0] == 't' || s[0] == 'T', nil
	}
	if v, ok, err := intValue(s); ok {
		return v, lineErr(n, err)
	}
	if v, ok, err := floatValue(s); ok {
		return v, lineErr(n, err)
	}
	return s, nil
}

func lineErr(n *yaml.Node, err error) error {
	if err == nil {
		return nil
	}
	return errorf("line %d: %s", n.Line, err.Error())
}

// parseJSON decodes a single JSON value, rejecting duplicate keys and
// numbers outside I-JSON. Syntax errors come back as *json.SyntaxError.
func parseJSON(src []byte) (any, error) {
	if loneSurrogateEscape(src) {
		// encoding/json would silently turn it into U+FFFD.
		return nil, errorf("string contains a lone UTF-16 surrogate escape (not I-JSON)")
	}
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.UseNumber()
	v, err := jsonValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, &json.SyntaxError{}
	}
	return v, nil
}

func jsonValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, &json.SyntaxError{}
		}
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '[':
			out := []any{}
			for dec.More() {
				v, err := jsonValue(dec)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			}
			_, err := dec.Token()
			return out, err
		case '{':
			out := map[string]any{}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k := kt.(string)
				if _, dup := out[k]; dup {
					return nil, errorf("duplicate key %q", k)
				}
				v, err := jsonValue(dec)
				if err != nil {
					return nil, err
				}
				out[k] = v
			}
			_, err := dec.Token()
			return out, err
		}
		return nil, &json.SyntaxError{}
	case json.Number:
		s := string(t)
		if !strings.ContainsAny(s, ".eE") {
			v, _, err := intValue(s)
			if err != nil {
				return nil, errorf("%s", err.Error())
			}
			return v, nil
		}
		v, _, err := floatValue(s)
		if err != nil {
			return nil, errorf("%s", err.Error())
		}
		return v, nil
	case string:
		if !utf8.ValidString(t) || strings.ContainsRune(t, utf8.RuneError) && !strings.Contains(string(t), "\uFFFD") {
			// encoding/json replaces lone surrogates with U+FFFD.
		}
		return t, nil
	default: // bool, nil
		return t, nil
	}
}

// loneSurrogateEscape reports whether a JSON text has a \uXXXX escape
// for a UTF-16 surrogate that is not part of a high+low pair.
// Backslashes only occur inside JSON strings, so no string tracking is
// needed.
func loneSurrogateEscape(src []byte) bool {
	unit := func(i int) (uint16, bool) {
		if i+6 > len(src) || src[i] != '\\' || src[i+1] != 'u' {
			return 0, false
		}
		v, err := strconv.ParseUint(string(src[i+2:i+6]), 16, 16)
		return uint16(v), err == nil
	}
	for i := 0; i < len(src); i++ {
		if src[i] != '\\' {
			continue
		}
		u, ok := unit(i)
		if !ok {
			i++ // skip the escaped character
			continue
		}
		switch {
		case u >= 0xD800 && u <= 0xDBFF:
			lo, ok := unit(i + 6)
			if !ok || lo < 0xDC00 || lo > 0xDFFF {
				return true
			}
			i += 11
		case u >= 0xDC00 && u <= 0xDFFF:
			return true
		default:
			i += 5
		}
	}
	return false
}

// maxSafe is 2^53-1, the largest integer I-JSON guarantees (RFC 7493 §2.2).
var maxSafe = big.NewInt(1<<53 - 1)

func intValue(s string) (any, bool, error) {
	var (
		b  big.Int
		ok bool
	)
	switch {
	case reInt10.MatchString(s):
		_, ok = b.SetString(strings.TrimPrefix(s, "+"), 10)
	case reInt8.MatchString(s):
		_, ok = b.SetString(s[2:], 8)
	case reInt16.MatchString(s):
		_, ok = b.SetString(s[2:], 16)
	default:
		return nil, false, nil
	}
	if !ok {
		return nil, true, fmt.Errorf("invalid integer %q", s)
	}
	if new(big.Int).Abs(&b).Cmp(maxSafe) > 0 {
		return nil, true, fmt.Errorf("integer %s is outside the I-JSON range ±(2^53-1)", s)
	}
	f, _ := new(big.Float).SetInt(&b).Float64()
	return f, true, nil
}

func floatValue(s string) (any, bool, error) {
	switch {
	case reInf.MatchString(s), reNaN.MatchString(s):
		return nil, true, fmt.Errorf("%s is not an I-JSON number", s)
	case !reFloat.MatchString(s):
		return nil, false, nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(f, 0) {
		return nil, true, fmt.Errorf("number %s is not representable as an IEEE 754 double", s)
	}
	return f, true, nil
}

// ----- JCS (RFC 8785) -------------------------------------------------

func writeJCS(buf *bytes.Buffer, v any) error {
	switch x := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if x {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case float64:
		s, err := formatNumber(x)
		if err != nil {
			return err
		}
		buf.WriteString(s)
	case string:
		return writeString(buf, x)
	case []any:
		buf.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeJCS(buf, e); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sortUTF16(keys)
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeString(buf, k); err != nil {
				return err
			}
			buf.WriteByte(':')
			if err := writeJCS(buf, x[k]); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	default:
		return errorf("unsupported value %T", v)
	}
	return nil
}

// sortUTF16 orders keys by their UTF-16 code units (RFC 8785 §3.2.3).
// This differs from Go's byte order for characters above U+FFFF
// versus U+E000..U+FFFF.
func sortUTF16(keys []string) {
	enc := make(map[string][]uint16, len(keys))
	for _, k := range keys {
		enc[k] = utf16.Encode([]rune(k))
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := enc[keys[i]], enc[keys[j]]
		for n := 0; n < len(a) && n < len(b); n++ {
			if a[n] != b[n] {
				return a[n] < b[n]
			}
		}
		return len(a) < len(b)
	})
}

// writeString serializes a string as ECMAScript JSON.stringify does
// (RFC 8785 §3.2.2.2): only '"', '\\' and C0 controls are escaped.
func writeString(buf *bytes.Buffer, s string) error {
	if !utf8.ValidString(s) {
		return errorf("string is not valid UTF-8")
	}
	buf.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(buf, `\u%04x`, r)
			} else {
				buf.WriteRune(r)
			}
		}
	}
	buf.WriteByte('"')
	return nil
}

// formatNumber serializes a double as ECMAScript Number::toString does
// (RFC 8785 §3.2.2.3). strconv's shortest round-trip digits are the
// same digits ECMAScript picks; only the layout differs.
func formatNumber(f float64) (string, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "", errorf("%v is not an I-JSON number", f)
	}
	if f == 0 {
		return "0", nil // also -0
	}
	sign := ""
	if f < 0 {
		sign, f = "-", -f
	}
	format := byte('e')
	if f >= 1e-6 && f < 1e21 {
		format = 'f'
	}
	s := strconv.FormatFloat(f, format, -1, 64)
	if i := strings.IndexByte(s, 'e'); i > 0 && s[i+2] == '0' {
		s = s[:i+2] + s[i+3:] // Go writes "1e+09", ECMAScript "1e+9"
	}
	return sign + s, nil
}
