package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KartikeyaKotkar/droidsleuth/internal/investigate"
	"github.com/KartikeyaKotkar/droidsleuth/internal/session"
)

func TestIncidentReportCLI(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	ctx := context.Background()
	const pkg = "com.privatepackage.reporttest"
	path := filepath.Join(t.TempDir(), "private-recording.db")
	s, err := session.Create(ctx, path, session.Metadata{
		Schema: session.PrivateSchemaVersion, Package: pkg, Serial: "sensitive-serial", UID: 10613,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	main := session.Process{Identity: session.Identity{BootID: "sensitive-boot", UID: 10613, PID: 7801, StartTicks: 929301}, Name: pkg}
	worker := session.Process{Identity: session.Identity{BootID: "sensitive-boot", UID: 10613, PID: 7802, StartTicks: 929302}, Name: pkg + ":privateworker"}
	report := session.Event{Kind: "exit_report", Process: worker.Name, PID: worker.PID, UID: &worker.UID,
		RawTime: "private-device-time", Detail: "secret event detail", DeviceTimeNS: 1796640020000000000, FirstLine: 2, LastLine: 2}
	add := func(row session.Record) {
		t.Helper()
		row.StartedUTC = time.Date(2026, 12, 7, 17, 0, 0, 0, time.UTC)
		row.StartElapsedNS = row.Sequence * int64(time.Second)
		row.EndElapsedNS = row.StartElapsedNS + int64(120*time.Millisecond)
		if err := s.Append(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	add(session.Record{Sequence: 1, Kind: "snapshot", Snapshot: &session.Snapshot{BootID: main.BootID, Processes: []session.Process{main, worker}}})
	add(session.Record{Sequence: 2, Kind: "gap", Error: "secret snapshot error\x1b[2J"})
	add(session.Record{Sequence: 3, Kind: "gap", Source: "logcat", Error: "secret diagnostic error"})
	add(session.Record{Sequence: 4, Kind: "snapshot", Snapshot: &session.Snapshot{BootID: main.BootID, Processes: []session.Process{main}},
		Transitions: []session.Transition{{Kind: "no_longer_observed", Process: worker, AfterGap: true}}})
	for i, code := range []int{4, 6} {
		event := report
		event.Reason = &code
		add(session.Record{Sequence: int64(5 + i), Kind: "evidence", Source: "exit_history", Evidence: &session.Evidence{
			Text: "private log line\nprivate crash excerpt\x1b[2J", Events: []session.Event{event}, Truncated: true,
		}})
	}
	add(session.Record{Sequence: 7, Kind: "evidence", Source: "exit_history", Evidence: &session.Evidence{
		Text: "private log line\nprivate crash excerpt", Events: []session.Event{{
			Kind: "exit_report", Process: worker.Name, PID: worker.PID, FirstLine: 2, LastLine: 2,
		}},
	}})
	if err := s.Finish(ctx, "complete"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id   string
		want []string
	}{
		{"L4.0", []string{"Termination cause unknown", "observation 1 at 1.000–1.120 s", "observation 4 at 4.000–4.120 s",
			"Snapshot gaps between endpoints (1)", "same main-process instance", "1 for snapshots and 1 for diagnostics"}},
		{"E5.0", []string{"Process exit reported by Android exit history", "Android reason code 4",
			"Process-instance association remains unproven", "observation 5, lines 2–2", "Conflicting exit reasons", "excerpt is truncated"}},
		{"E7.0", []string{"Android reason code unavailable", "Android occurrence time unknown"}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			args := []string{"investigate", "--report", "--incident", tc.id, path}
			var out, repeat bytes.Buffer
			if err := run(ctx, args, &out, io.Discard); err != nil {
				t.Fatal(err)
			}
			if err := run(ctx, args, &repeat, io.Discard); err != nil || !bytes.Equal(out.Bytes(), repeat.Bytes()) {
				t.Fatalf("report is not deterministic: %v", err)
			}
			for _, want := range tc.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("missing %q from %s", want, &out)
				}
			}
			for _, sensitive := range []string{pkg, "privateworker", "sensitive-", "7801", "7802", "10613", "92930", path, "private-recording.db",
				"secret", "private crash", "private log", "private-device-time", "2026-12-07", "1796640020", "\x1b"} {
				if strings.Contains(out.String(), sensitive) {
					t.Errorf("private value %q in report", sensitive)
				}
			}
		})
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("report changed recording: %v", err)
	}

	for _, args := range [][]string{
		{path}, {"--last", "--incident", "L4.0"}, {"--incident", "L99.0", path},
		{"--incident", "L4.0", "--before", "30s", path}, {"--incident", "L4.0", "--after", "30s", path},
		{"--incident", "L4.0", "--json", path}, {"--incident", "L4.0", "--tui", path},
		{"--incident", "L4.0", "--timeline", path},
	} {
		var out bytes.Buffer
		if err := run(ctx, append([]string{"investigate", "--report"}, args...), &out, io.Discard); err == nil || out.Len() > 0 {
			t.Errorf("expected report error and empty stdout for %v, got %v and %q", args, err, out.String())
		}
	}
	if err := run(ctx, []string{"investigate", "--report", "--incident", "L4.0", path}, failedWriter{}, io.Discard); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("lost writer error: %v", err)
	}
}

func TestIncidentReportShowsContextLimits(t *testing.T) {
	var out bytes.Buffer
	err := printIncidentReport(&out, &investigate.IncidentDetail{
		Lifecycle: &investigate.LifecycleIncident{}, BeforeOmitted: 2, AfterOmitted: 3,
		AnalysisIncomplete: true, Context: []investigate.TimelineObservation{{DetailsOmitted: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Last observed presence unavailable", "Snapshot gaps between endpoints unavailable",
		"omitted 5 observations", "details omitted by the context budget (1)", "Association analysis is incomplete"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q from %s", want, &out)
		}
	}
}
