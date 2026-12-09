package cli

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/DELMEERs/hattical/internal/graph"
)

type colorLevel int

const (
	colorNone colorLevel = iota
	color16
	color256
	colorTrue
)

// Theme provides minimalist styling aligned with the hattical warm-dark palette.
type Theme struct {
	level colorLevel
	width int
	tty   bool
}

func newTheme(w io.Writer, forceNoColor, jsonMode bool) Theme {
	tty := isTTY(w)
	width := termWidth(w)
	if jsonMode || forceNoColor || !tty {
		return Theme{level: colorNone, width: width, tty: tty && !jsonMode}
	}
	if _, disabled := os.LookupEnv("NO_COLOR"); disabled {
		return Theme{level: colorNone, width: width, tty: tty}
	}
	term := strings.ToLower(os.Getenv("TERM"))
	if term == "dumb" {
		return Theme{level: colorNone, width: width, tty: tty}
	}
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	if strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") ||
		strings.Contains(term, "kitty") || strings.Contains(term, "wezterm") ||
		strings.Contains(term, "alacritty") || strings.Contains(term, "ghostty") ||
		strings.Contains(term, "foot") {
		return Theme{level: colorTrue, width: width, tty: tty}
	}
	if strings.Contains(term, "256color") || strings.Contains(term, "xterm") || strings.Contains(term, "tmux") || strings.Contains(term, "screen") {
		return Theme{level: color256, width: width, tty: tty}
	}
	return Theme{level: color16, width: width, tty: tty}
}

func isTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	if err != nil {
		return false
	}
	return (st.Mode() & os.ModeCharDevice) != 0
}

func termWidth(w io.Writer) int {
	if cols := os.Getenv("COLUMNS"); cols != "" {
		if n, err := strconv.Atoi(cols); err == nil && n >= 40 && n <= 400 {
			return n
		}
	}
	f, ok := w.(*os.File)
	if !ok {
		return 92
	}
	var ws struct {
		Row, Col, Xpixel, Ypixel uint16
	}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws)))
	if errno == 0 && ws.Col >= 40 {
		return int(ws.Col)
	}
	return 92
}

func (t Theme) paint(rgb string, c256 int, c16 string, bold bool, s string) string {
	if s == "" || t.level == colorNone {
		return s
	}
	var seq string
	switch t.level {
	case colorTrue:
		if bold {
			seq = "\x1b[1;38;2;" + rgb + "m"
		} else {
			seq = "\x1b[38;2;" + rgb + "m"
		}
	case color256:
		if bold {
			seq = fmt.Sprintf("\x1b[1;38;5;%dm", c256)
		} else {
			seq = fmt.Sprintf("\x1b[38;5;%dm", c256)
		}
	default:
		if bold {
			seq = "\x1b[1;" + c16 + "m"
		} else {
			seq = "\x1b[" + c16 + "m"
		}
	}
	return seq + s + "\x1b[0m"
}

func (t Theme) Bold(s string) string {
	if s == "" || t.level == colorNone {
		return s
	}
	return "\x1b[1m" + s + "\x1b[0m"
}

// Palette matching frontend/src/style.css and mark.svg.
func (t Theme) Brand(s string) string      { return t.paint("186;195;208", 152, "37", true, s) }
func (t Theme) Text(s string) string       { return t.paint("237;229;216", 254, "37", false, s) }
func (t Theme) Strong(s string) string     { return t.paint("246;239;227", 255, "37", true, s) }
func (t Theme) Muted(s string) string      { return t.paint("166;154;144", 247, "90", false, s) }
func (t Theme) Dim(s string) string        { return t.paint("104;94;86", 241, "90", false, s) }
func (t Theme) Warm(s string) string       { return t.paint("232;200;159", 223, "33", false, s) }
func (t Theme) WarmBold(s string) string   { return t.paint("232;200;159", 223, "33", true, s) }
func (t Theme) Good(s string) string       { return t.paint("183;198;162", 150, "32", false, s) }
func (t Theme) GoodBold(s string) string   { return t.paint("183;198;162", 150, "32", true, s) }
func (t Theme) Danger(s string) string     { return t.paint("227;166;160", 174, "31", true, s) }
func (t Theme) DangerSoft(s string) string { return t.paint("227;166;160", 174, "31", false, s) }
func (t Theme) Info(s string) string       { return t.paint("166;194;206", 152, "36", false, s) }

func (t Theme) Rule(width int) string {
	if width <= 0 {
		width = min(t.width-4, 72)
	}
	if width < 16 {
		width = 16
	}
	return t.Dim(strings.Repeat("─", width))
}

func kindGlyph(k graph.Kind) string {
	switch k {
	case graph.Host:
		return "◈"
	case graph.Process:
		return "●"
	case graph.Binary:
		return "◆"
	case graph.Connection:
		return "⇄"
	case graph.Endpoint:
		return "◎"
	case graph.Project:
		return "▣"
	case graph.Module:
		return "◇"
	case graph.Vulnerability:
		return "▲"
	default:
		return "•"
	}
}

func (t Theme) KindIcon(k graph.Kind) string {
	g := kindGlyph(k)
	switch k {
	case graph.Host:
		return t.Brand(g)
	case graph.Process:
		return t.Good(g)
	case graph.Binary:
		return t.Warm(g)
	case graph.Connection, graph.Endpoint:
		return t.Info(g)
	case graph.Project:
		return t.WarmBold(g)
	case graph.Module:
		return t.Muted(g)
	case graph.Vulnerability:
		return t.Danger(g)
	default:
		return t.Muted(g)
	}
}

func (t Theme) KindTag(k graph.Kind) string {
	s := string(k)
	switch k {
	case graph.Vulnerability:
		return t.DangerSoft(s)
	case graph.Project, graph.Binary:
		return t.Warm(s)
	case graph.Connection, graph.Endpoint:
		return t.Info(s)
	case graph.Process:
		return t.Good(s)
	default:
		return t.Muted(s)
	}
}

func relationLabel(r graph.Relation) string {
	switch r {
	case graph.Runs:
		return "runs"
	case graph.Spawns:
		return "spawns"
	case graph.Executes:
		return "executes"
	case graph.Opens:
		return "opens"
	case graph.ConnectsTo:
		return "connects to"
	case graph.DependsOn:
		return "depends on"
	case graph.ContainsModule:
		return "embeds"
	case graph.AffectedBy:
		return "affected by"
	default:
		return strings.ToLower(strings.ReplaceAll(string(r), "_", " "))
	}
}

// sanitize strips terminal control sequences from untrusted process/manifest strings.
func sanitize(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case unicode.IsControl(r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// shortID turns long hashed IDs like "process:8f3c2a1b9e0d..." into "#8f3c2a",
// while keeping short readable IDs (like "demo:binary") intact.
func shortID(id string) string {
	id = sanitize(id)
	if idx := strings.IndexByte(id, ':'); idx >= 0 {
		rest := id[idx+1:]
		if len(rest) >= 24 && isHex(rest) {
			return "#" + rest[:6]
		}
	}
	if len(id) >= 24 && isHex(id) {
		return "#" + id[:8]
	}
	return id
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return len(s) > 0
}

// nodeDetail returns the single most useful subtitle for a node in compact views.
func nodeDetail(n graph.Node) string {
	m := n.Metadata
	switch n.Type {
	case graph.Host:
		parts := []string{}
		if m.OS != "" {
			parts = append(parts, sanitize(m.OS))
		}
		if m.Version != "" {
			parts = append(parts, sanitize(m.Version))
		}
		return strings.Join(parts, " ")
	case graph.Process:
		if m.PID > 0 {
			return fmt.Sprintf("pid %d", m.PID)
		}
		return sanitize(m.State)
	case graph.Binary:
		return sanitize(m.Path)
	case graph.Project:
		return sanitize(m.Path)
	case graph.Connection:
		if m.Remote != "" && !strings.HasSuffix(m.Remote, ":0") {
			return sanitize(m.Remote)
		}
		if m.Local != "" {
			return "listen " + sanitize(m.Local)
		}
		return sanitize(m.Protocol)
	case graph.Endpoint:
		return sanitize(m.Protocol)
	case graph.Module:
		if m.Version != "" {
			return sanitize(m.Version)
		}
		return sanitize(m.Ecosystem)
	case graph.Vulnerability:
		if m.URL != "" {
			return sanitize(m.URL)
		}
		return "reachability unknown"
	default:
		return ""
	}
}

// visWidth measures printable rune cells while skipping ANSI escape sequences.
func visWidth(s string) int {
	n := 0
	inEsc := false
	for i := 0; i < len(s); {
		if s[i] == '\x1b' {
			inEsc = true
			i++
			continue
		}
		if inEsc {
			if (s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z') {
				inEsc = false
			}
			i++
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		n++
		i += size
	}
	return n
}

func padRight(s string, width int) string {
	w := visWidth(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func truncate(s string, maxRunes int) string {
	s = sanitize(s)
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 1 {
		return "…"
	}
	return string(runes[:maxRunes-1]) + "…"
}

func truncateMiddle(s string, maxRunes int) string {
	s = sanitize(s)
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		return truncate(s, maxRunes)
	}
	left := (maxRunes - 1) / 2
	right := maxRunes - 1 - left
	return string(runes[:left]) + "…" + string(runes[len(runes)-right:])
}

func formatAge(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < 10*time.Second:
		return "just now"
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return t.Local().Format("2006-01-02")
	}
}
