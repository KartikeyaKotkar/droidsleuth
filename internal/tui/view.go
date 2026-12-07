package tui

import (
	"fmt"
	"strings"

	"github.com/KartikeyaKotkar/droidsleuth/internal/investigate"
	"github.com/KartikeyaKotkar/droidsleuth/internal/session"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "24", Dark: "81"})
	subtleStyle   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "240", Dark: "249"})
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Background(lipgloss.Color("24"))
	warningStyle  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "94", Dark: "215"})
	keyStyle      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "24", Dark: "117"})
)

var helpLines = []string{
	"↑/↓ or j/k move. Page Up/Down pages.",
	"Home/End jump to the start or end.",
	"Enter opens. Esc goes back.",
	"g opens an incident by ID from the index.",
	"w cycles ±30s, ±2m and ±5m on the timeline.",
	"e lists evidence for the selected observation.",
	"r reloads a timeline or retries a failed read.",
	"q or Ctrl+C quits.",
	"Host collection and device occurrence use separate clocks.",
	"Reports are source claims. Instance associations are unproven.",
	"CPU uses one logical CPU as 100%.",
	"Resources are context. Disappearance has unknown cause.",
	"Logcat can lose records silently.",
}

func (m *model) View() string {
	if !m.usable() {
		notice := "Resize to 40×10 or q to quit"
		if m.width > 0 && m.width < 28 {
			notice = "q quit · resize"
		}
		return ansi.Truncate(notice, max(1, m.width), "")
	}
	if m.changed {
		return "Recording changed. Quit and reopen.\nq Quit"
	}
	header := []string{"DroidSleuth  /  Offline investigation"}
	var body []string
	var side []string
	var selected, first int
	selected = -1
	var keys string
	switch {
	case m.help:
		header = append(header, "Keyboard help")
		body = helpLines
		keys = "↑/↓ Scroll  Esc Back  q Quit"
	case m.enteringID:
		header = append(header, "Open incident by ID", "Example  E12.0 or L42.0")
		body = []string{"> " + m.idInput}
		keys = "Enter Open  Esc Cancel"
	case m.screen == indexScreen:
		label := "Incident index"
		if m.index.Metadata.Schema == session.PrivateSchemaVersion {
			label += " · package-private scope"
		}
		header = append(header, label)
		if m.index.Incidents != nil {
			header = append(header, fmt.Sprintf("%s · schema %d · %d incidents", m.index.Metadata.Package, m.index.Metadata.Schema, len(*m.index.Incidents)))
			if len(*m.index.Incidents) == 0 {
				body = []string{"No recorded incident anchors.", "Use replay FILE for observations."}
			}
			if m.index.IndexTruncated {
				header = append(header, "Index capped at 4096. Use g for other IDs.")
			}
			for i, end := m.indexCursor.top, min(len(*m.index.Incidents), m.indexCursor.top+m.page()); i < end; i++ {
				e := (*m.index.Incidents)[i]
				name := e.Process
				if e.LabelTruncated {
					name += "…"
				}
				body = append(body, marker(i == m.indexCursor.selected)+fmt.Sprintf("%s %s · PID %d · %s", e.ID, e.Kind, e.PID, name))
			}
			if len(*m.index.Incidents) > 0 {
				first, selected = m.indexCursor.top, m.indexCursor.selected
				if m.wideList() {
					side = incidentPreview((*m.index.Incidents)[selected])
				}
			}
		}
		keys = "↑↓ Move  Enter Open  g ID  ? Help  q"
	case m.screen == detailScreen:
		header = append(header, "Timeline · "+m.wanted.id, fmt.Sprintf("Host window: %s before / %s after", m.wanted.before, m.wanted.after))
		if d := m.detail.Incident; d != nil {
			note := "Source reports · association unproven"
			if d.Lifecycle != nil {
				note = "Observed disappearance. Cause unknown."
			}
			header = append(header, note)
			for i, end := m.timelineCursor.top, min(len(m.rows), m.timelineCursor.top+m.page()); i < end; i++ {
				row := m.rows[i]
				anchor := " "
				if row == &d.AnchorObservation {
					anchor = "*"
				}
				body = append(body, marker(i == m.timelineCursor.selected)+anchor+observationLabel(row))
			}
			first, selected = m.timelineCursor.top, m.timelineCursor.selected
			if m.wideList() {
				side = observationPreview(m.selectedRow(), m.rows)
			}
		}
		keys = "Enter Detail  e Evidence  w Window  Esc Back"
	case m.screen == observationScreen:
		header = append(header, fmt.Sprintf("Observation #%d · %s", m.selectedRow().Sequence, m.wanted.id))
		body = m.inspectorPage()
		keys = "↑/↓ Scroll  e Evidence  Esc Timeline"
	case m.screen == referencesScreen:
		header = append(header, fmt.Sprintf("Evidence references · observation #%d", m.selectedRow().Sequence))
		for i, end := m.refsCursor.top, min(len(m.refs), m.refsCursor.top+m.page()); i < end; i++ {
			body = append(body, marker(i == m.refsCursor.selected)+referenceLabel(m.refs[i]))
		}
		first, selected = m.refsCursor.top, m.refsCursor.selected
		keys = "↑/↓ Move  Enter Read  Esc Back"
	case m.screen == evidenceScreen:
		ref := m.refs[m.refsCursor.selected]
		header = append(header, "Stored evidence", referenceLabel(ref))
		if m.evidence != nil {
			note := "Retained range"
			if m.evidence.Truncated {
				note = "Source text truncated at collection"
			}
			header = append(header, note)
		}
		body = m.inspectorPage()
		keys = "↑↓ Scroll  Home/End  Esc Back"
	}
	status := ""
	switch {
	case m.err != nil:
		status = m.err.Error()
		if m.screen == evidenceScreen || (m.screen == detailScreen && m.detail.Incident == nil) {
			keys = "Esc Back  r Retry  q Quit"
		}
	case m.active != nil && !m.active.ignored:
		status = "Loading…"
	case m.screen == detailScreen && m.detail.Incident != nil:
		d := m.detail.Incident
		if d.BeforeOmitted+d.AfterOmitted > 0 {
			status = fmt.Sprintf("Omitted %d earlier / %d later", d.BeforeOmitted, d.AfterOmitted)
		}
		if d.AnalysisIncomplete {
			if status != "" {
				status += " · "
			}
			status += "Analysis incomplete"
		}
	}
	if status == "" && !m.help && !m.enteringID {
		switch m.screen {
		case indexScreen:
			if m.index.Incidents != nil && len(*m.index.Incidents) > 0 {
				entry := (*m.index.Incidents)[m.indexCursor.selected]
				description := "association unproven"
				if entry.Kind == "no_longer_observed" {
					description = "cause unknown"
				}
				status = fmt.Sprintf("%d/%d · %s · %.3fs host", m.indexCursor.selected+1, len(*m.index.Incidents), description, seconds(entry.StartElapsedNS))
			}
		case detailScreen:
			if len(m.rows) > 0 {
				status = fmt.Sprintf("Observation %d of %d · * marks the incident", m.timelineCursor.selected+1, len(m.rows))
			}
		case referencesScreen:
			if len(m.refs) > 0 {
				status = fmt.Sprintf("Reference %d of %d", m.refsCursor.selected+1, len(m.refs))
			}
		case observationScreen, evidenceScreen:
			if len(body) > 0 {
				status = fmt.Sprintf("Display lines %d–%d of %d", m.scroll+1, m.scroll+len(body), len(m.inspector))
			}
		}
	}
	if m.help {
		start := min(m.helpScroll, max(0, len(body)-m.page()))
		body = body[start:min(len(body), start+m.page())]
	}
	width := m.columns()
	bodyWidth := width
	if len(side) > 0 {
		bodyWidth -= min(44, width/3) + 3
	}
	lines := make([]string, 4+m.page()+2)
	for i, line := range header {
		lines[i] = ansi.Truncate(escape(line), width, "…")
	}
	lines[0] = titleStyle.Render(lines[0])
	lines[1] = titleStyle.Render(lines[1])
	lines[2] = subtleStyle.Render(lines[2])
	if len(header) < 4 {
		lines[3] = subtleStyle.Render(strings.Repeat("─", width))
	} else {
		lines[3] = warningStyle.Render(lines[3])
	}
	for i := range lines[4 : 4+m.page()] {
		line := ""
		if i < len(body) {
			line = ansi.Truncate(lineForScreen(m.screen, m.help, body[i]), bodyWidth, "…")
		}
		if len(side) > 0 || (selected >= 0 && first+i == selected) {
			line += strings.Repeat(" ", bodyWidth-ansi.StringWidth(line))
		}
		if selected >= 0 && first+i == selected {
			line = selectedStyle.Render(line)
		} else if selected >= 0 && m.screen == detailScreen && i < len(body) && m.rows[first+i].Kind == "gap" {
			line = warningStyle.Render(line)
		}
		if len(side) > 0 {
			line += subtleStyle.Render(" │ ")
			if i < len(side) {
				label := ansi.Truncate(escape(side[i]), width-bodyWidth-3, "…")
				if i == 0 {
					label = titleStyle.Render(label)
				}
				line += label
			}
		}
		lines[4+i] = line
	}
	style := subtleStyle
	if m.err != nil {
		style = warningStyle
	}
	lines[len(lines)-2] = style.Render(ansi.Truncate(escape(status), width, "…"))
	lines[len(lines)-1] = keyStyle.Render(ansi.Truncate(keys, width, "…"))
	return strings.Join(lines, "\n")
}

func (m *model) wideList() bool { return m.columns() >= 108 && m.page() >= 8 }

func incidentPreview(entry investigate.IncidentSummary) []string {
	lines := []string{"Selected incident", entry.ID + " · " + entry.Kind}
	if entry.Source == "" {
		lines = append(lines, "Observed disappearance", "Termination cause unknown")
	} else {
		lines = append(lines, "Reported by "+entry.Source, "Instance association unproven")
	}
	name := entry.Process
	if entry.LabelTruncated {
		name += "…"
	}
	return append(lines, "", name, fmt.Sprintf("PID %d", entry.PID),
		fmt.Sprintf("Host %.3f–%.3fs", seconds(entry.StartElapsedNS), seconds(entry.EndElapsedNS)))
}

func observationPreview(row *investigate.TimelineObservation, rows []*investigate.TimelineObservation) []string {
	gaps := 0
	for _, observation := range rows {
		if observation.Kind == "gap" {
			gaps++
		}
	}
	lines := []string{"Selected observation", fmt.Sprintf("#%d · %s", row.Sequence, sourceName(row)),
		fmt.Sprintf("Host %.3f–%.3fs", seconds(row.StartElapsedNS), seconds(row.EndElapsedNS)),
		fmt.Sprintf("Recorded gap rows in window: %d", gaps), ""}
	switch {
	case row.Kind == "gap":
		lines = append(lines, "Coverage gap", row.Error)
	case row.DetailsOmitted:
		lines = append(lines, "Details omitted · see replay")
	case row.Resources != nil:
		lines = append(lines, "Main-process resource context", resourcePreview(row.Resources))
	case len(row.Reports) > 0:
		lines = append(lines, "Source report", "Instance association unproven")
	}
	return lines
}

func resourcePreview(r *investigate.ResourceObservation) string {
	cpu, rss := "CPU unavailable", "RSS unavailable"
	if r.CPU != nil {
		cpu = fmt.Sprintf("CPU %.1f%%", r.CPU.PercentOfOneCPU)
	}
	if r.RSSBytes != nil {
		rss = fmt.Sprintf("RSS %.1f MiB", float64(*r.RSSBytes)/(1<<20))
	}
	return cpu + " · " + rss
}

func marker(selected bool) string {
	if selected {
		return "> "
	}
	return "  "
}

// Inspector lines are escaped before cell wrapping. All other bodies are
// plain text until this boundary.
func lineForScreen(screen screen, help bool, line string) string {
	if !help && (screen == observationScreen || screen == evidenceScreen) {
		return line
	}
	return escape(line)
}

func (m *model) inspectorPage() []string {
	return m.inspector[m.scroll:min(len(m.inspector), m.scroll+m.page())]
}
