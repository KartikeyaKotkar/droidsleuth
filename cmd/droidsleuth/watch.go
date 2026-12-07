package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/KartikeyaKotkar/droidsleuth/internal/adb"
	"github.com/KartikeyaKotkar/droidsleuth/internal/capture"
	"github.com/KartikeyaKotkar/droidsleuth/internal/session"
)

func runCapture(ctx context.Context, flags *flag.FlagSet, args []string, out, diagnostic io.Writer) error {
	client := adb.Client{}
	openHandoff := flags.Name() == "capture"
	serial := flags.String("device", "", "ADB serial (required when several devices are connected)")
	user := flags.Int("user", -1, "Android user ID (default: current user)")
	path := flags.String("out", "", "new recording file (default: XDG state directory)")
	duration := flags.Duration("duration", 0, "stop after this duration (default: until interrupted)")
	resources := flags.Bool("resources", false, "record main-process CPU counters and RSS (schema 3)")
	summary := flags.Bool("summary", openHandoff, "show incident anchors after finalizing the recording")
	processes := flags.String("processes", "main", "process scope: main or private (schema 4, without resources)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 || !capture.ValidPackage(flags.Arg(0)) || *user < -1 || *duration < 0 {
		return fmt.Errorf("usage: droidsleuth %s [--device SERIAL] [--user ID] [--out FILE] [--duration 10s] [--resources] [--summary] PACKAGE; flags precede PACKAGE", flags.Name())
	}
	private := *processes == "private"
	if !private && *processes != "main" {
		return errors.New("--processes must be main or private")
	}
	if private && *resources {
		return errors.New("--resources requires main-process tracking; omit --processes private")
	}
	meta, err := probeTarget(ctx, &client, *serial, flags.Arg(0), *user)
	if err != nil {
		return err
	}
	// Verify the mandatory data sources before creating a recording.
	if err := capture.CheckSnapshot(ctx, client, meta, private); err != nil {
		return fmt.Errorf("snapshot capability probe: %w", err)
	}
	if *path == "" {
		*path, err = defaultPath()
		if err != nil {
			return err
		}
	}
	options := capture.Options{Path: *path, Evidence: true, Resources: *resources, Private: private, Visit: func(r session.Record) error { return printRecord(out, r, private) }}
	if *summary {
		abs, err := filepath.Abs(*path)
		if err != nil {
			return err
		}
		options.Path = abs
		options.Visit = announceCaptureReady(diagnostic)
		if _, err := fmt.Fprintf(diagnostic, "Starting capture for %q on %q to %q\n", meta.Package, meta.Serial, abs); err != nil {
			return err
		}
	} else if _, err := fmt.Fprintf(diagnostic, "Recording %s %s on %s to %s\n", processLabel(private), meta.Package, meta.Serial, *path); err != nil {
		return err
	}
	captureCtx := ctx
	if *duration > 0 {
		var cancel context.CancelFunc
		captureCtx, cancel = context.WithTimeout(ctx, *duration)
		defer cancel()
	}
	if err := capture.Run(captureCtx, client, meta, options); err != nil || !*summary {
		return err
	}
	if err := printWatchSummary(ctx, out, options.Path, watchSummaryTimeout, openHandoff); err != nil {
		return fmt.Errorf("recording finalized at %q; summary failed: %w", options.Path, err)
	}
	return nil
}
