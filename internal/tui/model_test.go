package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/KartikeyaKotkar/droidsleuth/internal/investigate"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func press(m *model, key tea.KeyMsg) tea.Cmd {
	_, cmd := m.Update(key)
	return cmd
}

func runeKey(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}} }

func finish(m *model, cmd tea.Cmd) tea.Cmd {
	_, next := m.Update(cmd())
	return next
}

func TestIndexDetailBack(t *testing.T) {
	index := []investigate.IncidentSummary{{ID: "E4.0"}, {ID: "L6.0", Kind: "no_longer_observed"}}
	m := &model{ctx: context.Background(), width: 80, height: 24, load: func(_ context.Context, req request) result {
		if req.id == "" {
			return result{report: investigate.TimelineReport{Incidents: &index}}
		}
		d := &investigate.IncidentDetail{Anchor: index[1], Lifecycle: &investigate.LifecycleIncident{}}
		return result{report: investigate.TimelineReport{Incident: d}}
	}}
	finish(m, m.Init())
	press(m, runeKey('j'))
	finish(m, press(m, tea.KeyMsg{Type: tea.KeyEnter}))
	if m.wanted.id != "L6.0" || !strings.Contains(m.View(), "Cause unknown") {
		t.Fatalf("wrong detail: %s", m.View())
	}
	press(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.detail.Incident != nil || !strings.Contains(m.View(), "> L6.0") {
		t.Fatalf("index selection lost: %s", m.View())
	}
}

func TestIndexShowsCollectionTimeAndUncertainty(t *testing.T) {
	entries := []investigate.IncidentSummary{
		{ID: "E4.0", Kind: "exit_report", Process: "com.example.app", PID: 7},
		{ID: "L6.0", Kind: "no_longer_observed", Process: "com.example.app", PID: 7},
	}
	m := &model{width: 120, height: 24, index: investigate.TimelineReport{Incidents: &entries}}
	view := m.View()
	for _, want := range []string{"exit_report", "no_longer_observed", "association unproven", "1/2", "0.000s"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q in %q", want, view)
		}
	}
	press(m, runeKey('j'))
	if !strings.Contains(m.View(), "2/2") || !strings.Contains(m.View(), "cause unknown") {
		t.Fatal("selection position did not update")
	}
}

func TestResponsiveTimelinePreview(t *testing.T) {
	rss := uint64(12 << 20)
	m := &model{screen: detailScreen, width: 120, height: 14}
	m.setDetail(investigate.TimelineReport{Incident: &investigate.IncidentDetail{
		AnchorObservation: investigate.TimelineObservation{
			Kind: "snapshot", Resources: &investigate.ResourceObservation{RSSBytes: &rss},
		},
		Context: []investigate.TimelineObservation{{
			Bounds: investigate.Bounds{Sequence: 2}, Kind: "gap", Source: "logcat", Error: "read refused\x1b[2J",
		}},
	}})
	if view := m.View(); !strings.Contains(view, "Recorded gap rows in window: 1") ||
		!strings.Contains(view, "CPU unavailable · RSS 12.0 MiB") {
		t.Fatalf("missing context preview: %q", view)
	}
	press(m, tea.KeyMsg{Type: tea.KeyEnd})
	if view := m.View(); !strings.Contains(view, "Coverage gap") ||
		!strings.Contains(view, `read refused\x1b[2J`) || strings.Contains(view, "\x1b[2J") {
		t.Fatalf("bad gap preview: %q", view)
	}
	for _, size := range []tea.WindowSizeMsg{{Width: 40, Height: 10}, {Width: 108, Height: 14}, {Width: 800, Height: 300}} {
		m.Update(size)
		view := m.View()
		if strings.Contains(view, "Selected observation") != (size.Width >= 108) ||
			m.selectedRow().Sequence != 2 {
			t.Fatalf("resize lost layout or selection: %q", view)
		}
		lines := strings.Split(view, "\n")
		if len(lines) > min(size.Height, 256) {
			t.Fatalf("frame exceeds height at %+v", size)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > min(size.Width, 512) {
				t.Fatalf("frame exceeds width at %+v: %q", size, line)
			}
		}
	}
}

func TestInspectorEndKeepsLastPageVisible(t *testing.T) {
	m := &model{screen: observationScreen, width: 80, height: 10, rows: []*investigate.TimelineObservation{{}}}
	for range 12 {
		m.inspector = append(m.inspector, "fixture")
	}
	press(m, tea.KeyMsg{Type: tea.KeyEnd})
	if view := m.View(); !strings.Contains(view, "Display lines 9–12 of 12") {
		t.Fatalf("last page not visible: %q", view)
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 14})
	if view := m.View(); !strings.Contains(view, "Display lines 5–12 of 12") {
		t.Fatalf("last page not reflowed on resize: %q", view)
	}
	press(m, tea.KeyMsg{Type: tea.KeyHome})
	if view := m.View(); !strings.Contains(view, "Display lines 1–8 of 12") {
		t.Fatalf("Home did not jump to first page: %q", view)
	}
}
