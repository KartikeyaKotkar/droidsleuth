package main

import (
	"io"
	"slices"

	"github.com/KartikeyaKotkar/droidsleuth/internal/investigate"
	"github.com/KartikeyaKotkar/droidsleuth/internal/session"
)

// Use fixed labels and selected structured fields. Never render arbitrary
// recording strings, excerpts, or raw process and device identifiers.
func printIncidentReport(out io.Writer, detail *investigate.IncidentDetail) error {
	p := timelinePrinter{out: out}
	p.line("# DroidSleuth incident %s", detail.Anchor.ID)
	p.line("")
	if l := detail.Lifecycle; l != nil {
		p.line("## Observed process disappearance")
		p.line("")
		p.line("- Termination cause unknown.")
		if l.LastPresence != nil {
			p.line("- Last observed presence in observation %d at %.3f–%.3f s.", l.LastPresence.Sequence,
				seconds(l.LastPresence.StartElapsedNS), seconds(l.LastPresence.EndElapsedNS))
		} else {
			p.line("- Last observed presence unavailable.")
		}
		p.line("- First observed absence in observation %d at %.3f–%.3f s.", l.FirstAbsence.Sequence,
			seconds(l.FirstAbsence.StartElapsedNS), seconds(l.FirstAbsence.EndElapsedNS))
		if l.SnapshotGaps != nil {
			p.line("- Snapshot gaps between endpoints (%d).", *l.SnapshotGaps)
		} else {
			p.line("- Snapshot gaps between endpoints unavailable.")
		}
		if l.Transition.AfterGap {
			p.line("- First absence was observed after a snapshot gap.")
		}
		if l.LastPresence != nil && l.LastPresence.MainProcesses != nil && l.FirstAbsence.MainProcesses != nil {
			left, right := *l.LastPresence.MainProcesses, *l.FirstAbsence.MainProcesses
			same := slices.ContainsFunc(left, func(id session.Identity) bool { return slices.Contains(right, id) })
			if same {
				p.line("- The same main-process instance was observed at both endpoints.")
			} else {
				p.line("- No common main-process instance was observed at the two endpoints.")
			}
		}
	} else if r := detail.Report; r != nil {
		p.line("## Android source report")
		p.line("")
		p.line("- %s reported by %s.", incidentEventLabel(r.Event.Kind), incidentSourceLabel(detail.Anchor.Source))
		p.line("- Host collection at %.3f–%.3f s.", seconds(detail.Anchor.StartElapsedNS), seconds(detail.Anchor.EndElapsedNS))
		if r.Event.DeviceTimeNS == 0 {
			p.line("- Android occurrence time unknown.")
		}
		if r.Event.Reason != nil {
			p.line("- Android reason code %d.", *r.Event.Reason)
		} else {
			p.line("- Android reason code unavailable.")
		}
		p.line("- Process-instance association remains unproven.")
		p.line("- Evidence in the local recording at observation %d, lines %d–%d.",
			r.Reference.Sequence, r.Reference.FirstLine, r.Reference.LastLine)
		if r.Conflict {
			p.line("- Conflicting exit reasons were reported.")
		}
		if r.ExcerptTruncated {
			p.line("- The timeline evidence excerpt is truncated.")
		}
	}
	p.line("")
	p.line("## Collection coverage")
	p.line("")
	p.line("Times are host collection offsets in seconds from the start of the recording.")
	p.line("")
	var snapshots, diagnostics, detailsOmitted int
	for _, row := range detail.Context {
		if row.Kind == "gap" {
			if row.Source == "" {
				snapshots++
			} else {
				diagnostics++
			}
		}
		if row.DetailsOmitted {
			detailsOmitted++
		}
	}
	p.line("- Gap counts in retained context at %.3f–%.3f s are %d for snapshots and %d for diagnostics.",
		seconds(detail.WindowStartNS), seconds(detail.WindowEndNS), snapshots, diagnostics)
	if omitted := detail.BeforeOmitted + detail.AfterOmitted; omitted > 0 {
		p.line("- Context row limit omitted %d observations.", omitted)
	}
	if detail.AnchorObservation.DetailsOmitted {
		detailsOmitted++
	}
	if detailsOmitted > 0 {
		p.line("- Observations with details omitted by the context budget (%d).", detailsOmitted)
	}
	if detail.AnalysisIncomplete {
		p.line("- Association analysis is incomplete.")
	}
	p.line("- Android diagnostic sources can miss reports.")
	return p.err
}

func incidentEventLabel(kind string) string {
	switch kind {
	case "java_fatal":
		return "Java fatal exception"
	case "native_crash":
		return "Native crash"
	case "crash_report":
		return "Crash"
	case "anr_report":
		return "ANR"
	case "exit_report":
		return "Process exit"
	default:
		return "Diagnostic event"
	}
}

func incidentSourceLabel(source string) string {
	switch source {
	case "logcat":
		return "logcat"
	case "exit_history":
		return "Android exit history"
	default:
		return "an unspecified source"
	}
}
