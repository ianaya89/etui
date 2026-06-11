package ui

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/ianaya89/etcdtl-tui/internal/etcd"
)

// formatValue builds the styled preview content for the selected key/value.
func (s styles) formatValue(kv *etcd.KV, width int) string {
	if kv == nil {
		return s.dim.Render("(no value)")
	}

	kind, body := s.renderBody(kv.Value, width)

	sep := s.jsonPunct.Render(strings.Repeat("─", maxInt(1, width)))
	meta := lipgloss.JoinVertical(lipgloss.Left,
		s.metaRow("key", kv.Key),
		s.metaRow("rev", fmt.Sprintf("create %d · mod %d · ver %d", kv.CreateRevision, kv.ModRevision, kv.Version)),
		s.metaRow("lease", leaseStr(kv.Lease)),
		s.metaRow("size", fmt.Sprintf("%s · %d line(s)", humanBytes(int64(len(kv.Value))), lineCount(kv.Value))),
		s.metaRow("type", kind),
	)
	return lipgloss.JoinVertical(lipgloss.Left, meta, sep, body)
}

func (s styles) metaRow(label, val string) string {
	return s.label.Render(fmt.Sprintf("%-6s", label)) + " " + s.value.Render(val)
}

// renderBody returns a human label for the detected content kind plus the
// styled body (pretty + colorized JSON when applicable, raw otherwise).
func (s styles) renderBody(raw []byte, width int) (kind, body string) {
	trimmed := strings.TrimSpace(string(raw))
	if len(trimmed) == 0 {
		return s.dim.Render("empty"), s.dim.Render("(empty)")
	}
	if c := trimmed[0]; c == '{' || c == '[' {
		var v any
		if err := json.Unmarshal([]byte(trimmed), &v); err == nil {
			return s.badge.Render("JSON"), s.colorJSON(v, 0)
		}
	}
	if !utf8.Valid(raw) {
		return s.badge.Render("binary"), s.dim.Render(hexDump(raw))
	}
	return s.badge.Render("text"), s.value.Render(string(raw))
}

// colorJSON pretty-prints a decoded JSON value with per-token styling.
func (s styles) colorJSON(v any, depth int) string {
	ind := strings.Repeat("  ", depth)
	indIn := strings.Repeat("  ", depth+1)
	switch val := v.(type) {
	case map[string]any:
		if len(val) == 0 {
			return s.jsonPunct.Render("{}")
		}
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		b.WriteString(s.jsonPunct.Render("{"))
		b.WriteString("\n")
		for i, k := range keys {
			b.WriteString(indIn)
			b.WriteString(s.jsonKey.Render(quote(k)))
			b.WriteString(s.jsonPunct.Render(": "))
			b.WriteString(s.colorJSON(val[k], depth+1))
			if i < len(keys)-1 {
				b.WriteString(s.jsonPunct.Render(","))
			}
			b.WriteString("\n")
		}
		b.WriteString(ind)
		b.WriteString(s.jsonPunct.Render("}"))
		return b.String()
	case []any:
		if len(val) == 0 {
			return s.jsonPunct.Render("[]")
		}
		var b strings.Builder
		b.WriteString(s.jsonPunct.Render("["))
		b.WriteString("\n")
		for i, item := range val {
			b.WriteString(indIn)
			b.WriteString(s.colorJSON(item, depth+1))
			if i < len(val)-1 {
				b.WriteString(s.jsonPunct.Render(","))
			}
			b.WriteString("\n")
		}
		b.WriteString(ind)
		b.WriteString(s.jsonPunct.Render("]"))
		return b.String()
	case string:
		return s.jsonStr.Render(quote(val))
	case float64:
		return s.jsonNum.Render(formatNumber(val))
	case bool:
		return s.jsonBool.Render(fmt.Sprintf("%v", val))
	case nil:
		return s.jsonNull.Render("null")
	default:
		return s.value.Render(fmt.Sprintf("%v", val))
	}
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// formatNumber renders a JSON number without a trailing ".0" for integers.
func formatNumber(f float64) string {
	if f == float64(int64(f)) {
		return fmt.Sprintf("%d", int64(f))
	}
	return fmt.Sprintf("%g", f)
}

func leaseStr(l int64) string {
	if l == 0 {
		return "none"
	}
	return fmt.Sprintf("%x", l)
}

func lineCount(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	return strings.Count(string(b), "\n") + 1
}

func hexDump(b []byte) string {
	const perLine = 16
	var out strings.Builder
	for i := 0; i < len(b); i += perLine {
		end := minInt(i+perLine, len(b))
		fmt.Fprintf(&out, "%08x  ", i)
		for j := i; j < i+perLine; j++ {
			if j < end {
				fmt.Fprintf(&out, "%02x ", b[j])
			} else {
				out.WriteString("   ")
			}
		}
		out.WriteString(" |")
		for j := i; j < end; j++ {
			c := b[j]
			if c < 0x20 || c > 0x7e {
				c = '.'
			}
			out.WriteByte(c)
		}
		out.WriteString("|\n")
	}
	return out.String()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
