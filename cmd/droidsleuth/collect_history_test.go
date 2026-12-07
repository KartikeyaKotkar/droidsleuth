package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const historyADB = `#!/bin/sh
set -eu
if [ "$1" = devices ]; then
    echo devices >> "$HISTORY_FIXTURE/calls"
    printf 'List of devices attached\nfixture device\n'
    if [ "${HISTORY_MULTI:-}" = 1 ]; then printf 'other device\n'; fi
    exit 0
fi
[ "$1" = -s ] && [ "$2" = fixture ] && [ "$3" = shell ] && [ "$4" = -T ]
case "$5" in
    'getprop ro.build.version.sdk') echo sdk >> "$HISTORY_FIXTURE/calls"; echo 30;;
    'am get-current-user') echo user >> "$HISTORY_FIXTURE/calls"; echo 0;;
    'cmd package list packages -U --user 0 com.example.app')
        echo package >> "$HISTORY_FIXTURE/calls"
        if [ "${HISTORY_MISSING:-}" != 1 ]; then echo 'package:com.example.app uid:10123'; fi;;
    'cmd package list packages -U --user 10 com.example.app')
        echo package10 >> "$HISTORY_FIXTURE/calls"
        echo 'package:com.example.app uid:1010123';;
    'getprop persist.sys.timezone')
        echo zone >> "$HISTORY_FIXTURE/calls"
        if [ "${HISTORY_ZONE_FAIL:-}" = 1 ]; then echo UTC; exit 1; fi
        echo "${HISTORY_ZONE-UTC}";;
    'dumpsys activity exit-info com.example.app')
        echo history >> "$HISTORY_FIXTURE/calls"
        if [ "${HISTORY_BLOCK:-}" = 1 ]; then exec /bin/sleep 30; fi
        if [ "${HISTORY_OVERFLOW:-}" = 1 ]; then exec /usr/bin/head -c 4194305 /dev/zero; fi
        exec /bin/cat "$HISTORY_FIXTURE/raw";;
    *) echo unexpected >> "$HISTORY_FIXTURE/calls"; exit 91;;
esac
`

const historyHeader = "ACTIVITY MANAGER PROCESS EXIT INFO (dumpsys activity exit-info)\n"

func historyEntry(slot, pid, uid int, pkg, timestamp, description string) string {
	return fmt.Sprintf(" ApplicationExitInfo #%d:\n timestamp=%s pid=%d realUid=%d\n process=%s reason=4 (APP CRASH(EXCEPTION)) subreason=0 status=0\n description=%s\n",
		slot, timestamp, pid, uid, pkg, description)
}

func historyFixture(t *testing.T, raw string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"adb": historyADB, "raw": raw} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	t.Setenv("HISTORY_FIXTURE", dir)
	for _, key := range []string{"HISTORY_MULTI", "HISTORY_MISSING", "HISTORY_ZONE_FAIL", "HISTORY_BLOCK", "HISTORY_OVERFLOW"} {
		t.Setenv(key, "")
	}
	t.Setenv("HISTORY_ZONE", "UTC")
	return dir
}

func TestCollectHistoryExplicitUserAndUnavailableTimezone(t *testing.T) {
	const stamp = "2026-01-01 12:00:00.000"
	dir := historyFixture(t, historyHeader+
		historyEntry(0, 42, 1010123, "com.example.app", stamp, "selected")+
		historyEntry(1, 43, 10123, "com.example.app", stamp, "owner user")+
		historyEntry(2, 44, 1010123, "com.example.application", stamp, "prefix lookalike")+
		historyEntry(3, 45, 1010123, "com.example.other", stamp, "shared UID"))
	t.Setenv("TZ", "Pacific/Honolulu")
	t.Setenv("HISTORY_ZONE_FAIL", "1")
	path := filepath.Join(dir, "user10.db")
	if err := run(context.Background(), []string{"collect-history", "--out", path, "--user", "10", "com.example.app"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil || !slices.Equal(strings.Fields(string(calls)), []string{"devices", "sdk", "package10", "zone", "history"}) {
		t.Fatalf("unexpected ADB calls: %q, %v", calls, err)
	}
	meta, rows := watchRecords(t, path)
	if meta.User != 10 || meta.UID != 1010123 || meta.Status != "complete" || len(rows) != 3 {
		t.Fatalf("unexpected history result: %+v, %+v", meta, rows)
	}
	evidence := rows[2].Evidence
	event := evidence.Events[0]
	if event.PID != 42 || event.RawTime != stamp || event.DeviceTimeNS != 0 || event.BootID != "" ||
		strings.Contains(evidence.Text, "owner user") || strings.Contains(evidence.Text, "prefix lookalike") || strings.Contains(evidence.Text, "shared UID") {
		t.Fatalf("unexpected retained evidence: %+v", evidence)
	}
}

func TestCollectHistoryOfflineHandoff(t *testing.T) {
	const stamp = "2026-01-01 12:00:00.000"
	dir := historyFixture(t, historyHeader+historyEntry(0, 42, 10123, "com.example.app", stamp, "selected")+
		historyEntry(1, 43, 10124, "com.example.app", stamp, "wrong UID")+
		historyEntry(2, 44, 10123, "com.example.other", stamp, "wrong package"))
	path := filepath.Join(dir, "incident 'report'.db")
	var out bytes.Buffer
	if err := run(context.Background(), []string{"collect-history", "--out", path, "com.example.app"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Stored 1 Android exit report(s)") || !strings.Contains(out.String(), "investigate --timeline "+shellRecordingPath(path)) {
		t.Fatal(out.String())
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil || !slices.Equal(strings.Fields(string(calls)), []string{"devices", "sdk", "user", "package", "zone", "history"}) {
		t.Fatalf("unexpected ADB calls: %q, %v", calls, err)
	}
	meta, rows := watchRecords(t, path)
	if meta.Schema != 2 || meta.Status != "complete" || len(rows) != 3 || !rows[1].SourceStatus.ReadSucceeded {
		t.Fatalf("unexpected history recording: %+v, %+v", meta, rows)
	}
	for _, r := range rows {
		if r.Source != "exit_history" || r.Snapshot != nil || len(r.Transitions) != 0 {
			t.Fatalf("historical report became live observation: %+v", r)
		}
	}
	event := rows[2].Evidence.Events[0]
	if event.BootID != "" || event.PID != 42 || event.DeviceTimeNS == 0 || *event.Reason != 4 {
		t.Fatalf("unexpected historical evidence: %+v", event)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(data)
	t.Setenv("PATH", t.TempDir())
	args := []string{"investigate", "--timeline", "--json", "--incident", "E3.0", path}
	var first, second bytes.Buffer
	for _, output := range []*bytes.Buffer{&first, &second} {
		if err := run(context.Background(), args, output, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	if first.String() != second.String() || !strings.Contains(first.String(), "unbound") ||
		strings.Contains(first.String(), "wrong UID") || strings.Contains(first.String(), "wrong package") {
		t.Fatalf("bad offline report: %s", first.String())
	}
	data, err = os.ReadFile(path)
	if err != nil || hash != sha256.Sum256(data) {
		t.Fatal("offline investigation changed recording")
	}
}

func TestHistoryManagedHandoffMatchesCollectHistory(t *testing.T) {
	dir := historyFixture(t, historyHeader+historyEntry(0, 42, 10123, "com.example.app", "2026-01-01 12:00:00.000", "fixture"))
	t.Setenv("XDG_STATE_HOME", dir)
	callsPath := filepath.Join(dir, "calls")
	var legacyRows, legacyCalls []string
	for _, command := range []string{"collect-history", "history"} {
		var out bytes.Buffer
		path := filepath.Join(dir, "explicit.db")
		args := []string{command, "com.example.app"}
		if command == "collect-history" {
			args = []string{command, "--out", path, "com.example.app"}
		}
		if err := run(context.Background(), args, &out, io.Discard); err != nil {
			t.Fatal(err)
		}
		calls, err := os.ReadFile(callsPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(callsPath); err != nil {
			t.Fatal(err)
		}
		if command == "history" {
			files, err := filepath.Glob(filepath.Join(dir, "droidsleuth", "*.db"))
			if err != nil || len(files) != 1 {
				t.Fatalf("managed recordings = %v, %v", files, err)
			}
			path = files[0]
			if !strings.Contains(out.String(), "Stored 1 Android exit report(s). Process instance association is unproven.") ||
				!strings.HasSuffix(out.String(), "  droidsleuth open "+shellRecordingPath(path)+"\n") {
				t.Fatalf("unexpected history handoff: %s", &out)
			}
		}
		meta, rows := watchRecords(t, path)
		if meta.Schema != 2 || meta.Status != "complete" || meta.Package != "com.example.app" || len(rows) != 3 {
			t.Fatalf("unexpected history recording: %+v, %v", meta, rows)
		}
		var facts []string
		for _, row := range rows {
			row.StartedUTC, row.EndedUTC = time.Time{}, time.Time{}
			row.StartElapsedNS, row.EndElapsedNS = 0, 0
			facts = append(facts, recordJSON(t, row))
		}
		if command == "collect-history" {
			legacyRows, legacyCalls = facts, strings.Fields(string(calls))
		} else if !slices.Equal(legacyRows, facts) || !slices.Equal(legacyCalls, strings.Fields(string(calls))) || len(legacyCalls) != 6 {
			t.Fatalf("history differs from collect-history: calls=%q, rows=%v", calls, facts)
		}
	}
}

func TestHistoryExplicitHandoff(t *testing.T) {
	for _, tc := range []struct {
		name, raw, handoff string
		wantErr            bool
	}{
		{"empty", historyHeader, "open", false},
		{"denied", "Permission Denial", "replay", true},
		{"malformed", historyHeader + "unexpected body\n", "replay", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := historyFixture(t, tc.raw)
			path := filepath.Join(dir, "exit 'history'.db")
			args := []string{"history", "--out", path, "com.example.app"}
			var out bytes.Buffer
			err := run(context.Background(), args, &out, io.Discard)
			if (err != nil) != tc.wantErr ||
				strings.Contains(out.String(), "No matching reports") == tc.wantErr ||
				!strings.HasSuffix(out.String(), "  droidsleuth "+tc.handoff+" "+shellRecordingPath(path)+"\n") {
				t.Fatalf("err=%v, output=%q", err, &out)
			}
			before := watchHash(t, path)
			out.Reset()
			if err := run(context.Background(), args, &out, io.Discard); err == nil || out.Len() != 0 || watchHash(t, path) != before {
				t.Fatalf("existing file accepted or modified: %v, %q", err, &out)
			}
		})
	}
}

func TestHistoryRejectsInvalidTargetsBeforeCreatingRecording(t *testing.T) {
	dir := historyFixture(t, historyHeader)
	t.Setenv("XDG_STATE_HOME", dir)
	var out bytes.Buffer
	for _, args := range [][]string{
		{"history", "--resources", "com.example.app"},
		{"history", "--out", "", "com.example.app"},
		{"history", "invalid"},
	} {
		if err := run(context.Background(), args, &out, io.Discard); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "calls")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("invalid arguments invoked ADB")
	}
	t.Setenv("HISTORY_MISSING", "1")
	if err := run(context.Background(), []string{"history", "com.example.app"}, &out, io.Discard); err == nil || out.Len() != 0 {
		t.Fatalf("missing package returned %v, %q", err, &out)
	}
	if _, err := os.Stat(filepath.Join(dir, "droidsleuth")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed target probe created managed recording directory")
	}
}

func TestCollectHistoryReadOutcomes(t *testing.T) {
	entry := historyEntry(0, 42, 10123, "com.example.app", "2025-11-02 01:30:00.000", "fixture")
	for _, tc := range []struct {
		name, raw, zone, state string
		count                  int
		overflow               bool
	}{
		{"empty", historyHeader, "", "complete", 0, false},
		{"denied", "Permission Denial", "", "failed", 0, false},
		{"unsupported", "Unknown command", "", "failed", 0, false},
		{"unrecognized body", historyHeader + " Exit details are unavailable\n", "", "failed", 0, false},
		{"malformed", historyHeader + strings.Replace(entry, "pid=42", "pid=bad", 1), "", "failed", 0, false},
		{"parser entry limit", historyHeader + strings.Repeat(entry, 129), "", "failed", 0, false},
		{"ambiguous time", historyHeader + entry, "America/New_York", "complete", 1, false},
		{"output overflow", "", "", "failed", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := historyFixture(t, tc.raw)
			t.Setenv("HISTORY_ZONE", tc.zone)
			if tc.overflow {
				t.Setenv("HISTORY_OVERFLOW", "1")
			}
			path := filepath.Join(dir, "history.db")
			var out bytes.Buffer
			err := run(context.Background(), []string{"collect-history", "--out", path, "com.example.app"}, &out, io.Discard)
			if (err != nil) != (tc.state == "failed") || !strings.Contains(out.String(), path) {
				t.Fatalf("err=%v, out=%q", err, out.String())
			}
			meta, rows := watchRecords(t, path)
			status := rows[1].SourceStatus
			if meta.Status != tc.state || status.ReadSucceeded != (tc.state == "complete") || status.SelectedObservations != tc.count {
				t.Fatalf("unexpected history state: %+v, %+v", meta, status)
			}
			if tc.state == "failed" && (rows[2].Kind != "gap" || strings.Contains(out.String(), "No matching")) {
				t.Fatal("failed read appeared empty")
			}
			if tc.count == 1 && rows[2].Evidence.Events[0].DeviceTimeNS != 0 {
				t.Fatal("ambiguous occurrence time was guessed")
			}
		})
	}
}

func TestCollectHistoryOutputAndTargetErrors(t *testing.T) {
	dir := historyFixture(t, historyHeader)
	path := filepath.Join(dir, "history.db")
	for _, args := range [][]string{{"collect-history", "com.example.app"}, {"collect-history", "--out", path, "invalid"}} {
		if err := run(context.Background(), args, io.Discard, io.Discard); err == nil {
			t.Fatalf("invalid arguments accepted: %v", args)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "calls")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("invalid arguments invoked ADB")
	}
	args := []string{"collect-history", "--out", path, "com.example.app"}
	t.Setenv("HISTORY_MULTI", "1")
	if err := run(context.Background(), args, io.Discard, io.Discard); err == nil {
		t.Fatal("ambiguous device selection accepted")
	}
	t.Setenv("HISTORY_MULTI", "")
	t.Setenv("HISTORY_MISSING", "1")
	if err := run(context.Background(), args, io.Discard, io.Discard); err == nil {
		t.Fatal("missing package accepted")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed target probe created a recording")
	}
	t.Setenv("HISTORY_MISSING", "")
	if err := os.WriteFile(path, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), args, io.Discard, io.Discard); err == nil {
		t.Fatal("existing recording accepted")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "existing" {
		t.Fatal("existing output was modified")
	}
}

func TestCollectHistoryCancellationFinalizes(t *testing.T) {
	for _, command := range []string{"collect-history", "history"} {
		t.Run(command, func(t *testing.T) { checkHistoryCancellation(t, command) })
	}
}

func checkHistoryCancellation(t *testing.T, command string) {
	t.Helper()
	dir := historyFixture(t, historyHeader)
	t.Setenv("HISTORY_BLOCK", "1")
	path := filepath.Join(dir, "history.db")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	var out bytes.Buffer
	go func() {
		result <- run(ctx, []string{command, "--out", path, "com.example.app"}, &out, io.Discard)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
		if strings.Contains(string(calls), "history") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("history read did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled capture did not exit")
	}
	if command == "history" && !strings.HasSuffix(out.String(), "  droidsleuth replay "+shellRecordingPath(path)+"\n") {
		t.Fatalf("unexpected interrupted history handoff: %q", &out)
	}
	meta, rows := watchRecords(t, path)
	if meta.Status != "interrupted" || len(rows) != 3 || rows[1].SourceStatus.ReadSucceeded || rows[2].Kind != "gap" {
		t.Fatalf("incomplete cancellation record: %+v, %+v", meta, rows)
	}
}

func TestCollectHistoryEvidenceAndRecordingBounds(t *testing.T) {
	var raw strings.Builder
	raw.WriteString(historyHeader)
	for n := 0; n < 128; n++ {
		raw.WriteString(historyEntry(n, 42+n, 10123, "com.example.app", "2026-01-01 12:00:00.000", strings.Repeat("\x01", 7800)))
	}
	dir := historyFixture(t, raw.String())
	path := filepath.Join(dir, "bounded.db")
	if err := run(context.Background(), []string{"collect-history", "--out", path, "com.example.app"}, io.Discard, io.Discard); err == nil {
		t.Fatal("limited collection should report degradation")
	}
	meta, rows := watchRecords(t, path)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Status != "failed" || len(rows) != 67 || rows[1].SourceStatus.SelectedObservations != 64 || info.Size() > 5<<20 {
		t.Fatalf("bounds failed: status=%s rows=%d bytes=%d", meta.Status, len(rows), info.Size())
	}
	t.Logf("64 reports retained in %d bytes", info.Size())
}

func TestCollectHistoryTruncatedExcerptRecordsGap(t *testing.T) {
	dir := historyFixture(t, historyHeader+
		historyEntry(0, 42, 10123, "com.example.app", "2026-01-01 12:00:00.000", strings.Repeat("x", 10000)))
	path := filepath.Join(dir, "history.db")
	if err := run(context.Background(), []string{"collect-history", "--out", path, "com.example.app"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	meta, rows := watchRecords(t, path)
	if meta.Status != "complete" || len(rows) != 4 || rows[2].Evidence == nil ||
		!rows[2].Evidence.Truncated || len(rows[2].Evidence.Text) != 8192 ||
		rows[3].Kind != "gap" || !strings.Contains(rows[3].Error, "excerpt truncated") {
		t.Fatalf("unexpected truncation result: %+v, %+v", meta, rows)
	}
}

func TestCollectHistoryOversizedObservationPreservesAnotherReport(t *testing.T) {
	dir := historyFixture(t, historyHeader+
		historyEntry(0, 42, 10123, "com.example.app", strings.Repeat("x", 64<<10), "over budget")+
		historyEntry(1, 43, 10123, "com.example.app", "2026-01-01 12:00:00.000", "retained"))
	path := filepath.Join(dir, "history.db")
	var out bytes.Buffer
	err := run(context.Background(), []string{"collect-history", "--out", path, "com.example.app"}, &out, io.Discard)
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "observation budget") ||
		!strings.Contains(out.String(), "Stored 1 Android exit report(s)") {
		t.Fatalf("unexpected partial result: %v, %q", err, &out)
	}
	meta, rows := watchRecords(t, path)
	if meta.Status != "failed" || len(rows) != 4 || rows[1].SourceStatus.ReadSucceeded ||
		rows[1].SourceStatus.SelectedObservations != 1 || rows[2].Kind != "gap" || rows[3].Evidence.Events[0].PID != 43 {
		t.Fatalf("unexpected partial recording: %+v, %+v", meta, rows)
	}
}

func TestCollectHistoryDeadlineFinalizes(t *testing.T) {
	dir := historyFixture(t, historyHeader)
	t.Setenv("HISTORY_BLOCK", "1")
	path := filepath.Join(dir, "history.db")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := run(ctx, []string{"collect-history", "--out", path, "com.example.app"}, io.Discard, io.Discard); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline error = %v", err)
	}
	meta, rows := watchRecords(t, path)
	if meta.Status != "failed" || len(rows) != 3 || rows[1].SourceStatus.ReadSucceeded || rows[2].Kind != "gap" {
		t.Fatalf("incomplete deadline record: %+v, %+v", meta, rows)
	}
}
