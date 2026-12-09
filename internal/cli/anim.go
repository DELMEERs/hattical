package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// Spinner renders a smooth, flicker-free status line and progress bar on a TTY stderr stream.
// In non-TTY, JSON, or --no-anim modes it is a silent no-op.
type Spinner struct {
	w       io.Writer
	theme   Theme
	active  bool
	started time.Time

	mu        sync.Mutex
	stage     string
	targetPct float64
	shownPct  float64
	frame     int
	stopped   bool
	doneCh    chan struct{}
	stopCh    chan struct{}
}

func startSpinner(w io.Writer, theme Theme, enabled bool, initialStage string) *Spinner {
	s := &Spinner{
		w:         w,
		theme:     theme,
		active:    enabled && isTTY(w),
		started:   time.Now(),
		stage:     initialStage,
		targetPct: 0.12,
		doneCh:    make(chan struct{}),
		stopCh:    make(chan struct{}),
	}
	if !s.active {
		close(s.doneCh)
		return s
	}
	fmt.Fprint(s.w, "\x1b[?25l")
	s.renderLocked()
	go s.loop()
	return s
}

func (s *Spinner) loop() {
	defer close(s.doneCh)
	ticker := time.NewTicker(55 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.mu.Lock()
			if s.stopped {
				s.mu.Unlock()
				return
			}
			s.frame = (s.frame + 1) % len(spinnerFrames)
			// Smooth easing toward target progress with gentle forward creep while waiting.
			if s.shownPct < s.targetPct {
				s.shownPct += (s.targetPct - s.shownPct) * 0.32
			} else if s.shownPct < 0.92 {
				s.shownPct += 0.008
			}
			s.renderLocked()
			s.mu.Unlock()
		}
	}
}

func (s *Spinner) renderLocked() {
	if !s.active {
		return
	}
	glyph := s.theme.Brand(spinnerFrames[s.frame])
	bar := renderProgressBar(s.theme, s.shownPct, 14)
	elapsed := time.Since(s.started).Seconds()
	stage := truncate(s.stage, max(20, s.theme.width-38))
	line := fmt.Sprintf("\r\x1b[2K  %s %s  %s %s",
		glyph,
		s.theme.Text(stage),
		bar,
		s.theme.Dim(fmt.Sprintf("%.1fs", elapsed)),
	)
	fmt.Fprint(s.w, line)
}

func renderProgressBar(t Theme, pct float64, width int) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}
	filled := int(pct * float64(width))
	if filled > width {
		filled = width
	}
	var b strings.Builder
	if filled > 0 {
		b.WriteString(t.Warm(strings.Repeat("━", filled)))
	}
	if filled < width {
		b.WriteString(t.Dim(strings.Repeat("─", width-filled)))
	}
	return b.String()
}

func (s *Spinner) UpdateStage(stage string, completed, total int) {
	if !s.active {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if stage != "" {
		s.stage = stage
	}
	if total > 0 {
		pct := float64(completed) / float64(total)
		if pct < 0.15 {
			pct = 0.15 + 0.35*(1.0/float64(total))
		}
		if pct > s.targetPct {
			s.targetPct = pct
		}
	}
}

// Complete glides the progress bar to 100% briefly on interactive terminals, then clears cleanly.
func (s *Spinner) Complete(ctx context.Context) {
	if !s.active {
		return
	}
	s.mu.Lock()
	s.targetPct = 1.0
	minShow := 190*time.Millisecond - time.Since(s.started)
	s.mu.Unlock()

	if minShow > 0 && ctx.Err() == nil {
		timer := time.NewTimer(minShow)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
	s.Stop()
}

// Stop immediately erases the spinner line and restores the terminal cursor.
func (s *Spinner) Stop() {
	if !s.active {
		return
	}
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		<-s.doneCh
		return
	}
	s.stopped = true
	close(s.stopCh)
	s.mu.Unlock()
	<-s.doneCh
	fmt.Fprint(s.w, "\r\x1b[2K\x1b[?25h")
}

func friendlyStage(collectorName string) string {
	switch collectorName {
	case "linux-system":
		return "Observing processes, binaries & sockets"
	case "go-project":
		return "Reading Go project manifests"
	default:
		if collectorName == "" {
			return "Preparing snapshot"
		}
		return "Collecting " + sanitize(collectorName)
	}
}

// writeBlocks emits output sections cleanly; on interactive TTYs it adds a subtle fluid cascade
// capped under ~100ms total so output feels alive without ever slowing the user down.
func writeBlocks(ctx context.Context, out io.Writer, animate bool, blocks []string) error {
	nonEmpty := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if b != "" {
			nonEmpty = append(nonEmpty, b)
		}
	}
	if len(nonEmpty) == 0 {
		return nil
	}
	if !animate || !isTTY(out) || len(nonEmpty) == 1 {
		_, err := fmt.Fprintln(out, strings.Join(nonEmpty, "\n"))
		return err
	}
	step := 14 * time.Millisecond
	if total := time.Duration(len(nonEmpty)) * step; total > 98*time.Millisecond {
		step = (98 * time.Millisecond) / time.Duration(len(nonEmpty))
	}
	for i, block := range nonEmpty {
		if _, err := fmt.Fprintln(out, block); err != nil {
			return err
		}
		if i+1 < len(nonEmpty) && step >= 3*time.Millisecond && ctx.Err() == nil {
			timer := time.NewTimer(step)
			select {
			case <-ctx.Done():
				timer.Stop()
				animate = false
			case <-timer.C:
			}
		}
	}
	return nil
}
