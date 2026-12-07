package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/KartikeyaKotkar/droidsleuth/internal/adb"
	"github.com/KartikeyaKotkar/droidsleuth/internal/capture"
)

func runCollectHistory(ctx context.Context, flags *flag.FlagSet, args []string, out io.Writer) error {
	shortcut := flags.Name() == "history"
	pathHelp := "new recording file (required)"
	usage := "usage: droidsleuth collect-history --out FILE [--device SERIAL] [--user ID] PACKAGE; flags precede PACKAGE"
	if shortcut {
		pathHelp = "new recording file (default: XDG state directory)"
		usage = "usage: droidsleuth history [--out FILE] [--device SERIAL] [--user ID] PACKAGE; flags precede PACKAGE"
	}
	serial := flags.String("device", "", "ADB serial (required when several devices are connected)")
	user := flags.Int("user", -1, "Android user ID (default: current user)")
	path := flags.String("out", "", pathHelp)
	if err := flags.Parse(args); err != nil {
		return err
	}
	var outSet bool
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "out" {
			outSet = true
		}
	})
	if flags.NArg() != 1 || !capture.ValidPackage(flags.Arg(0)) || *user < -1 || (*path == "" && (!shortcut || outSet)) {
		return errors.New(usage)
	}
	var abs string
	if *path != "" {
		var err error
		abs, err = filepath.Abs(*path)
		if err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	client := adb.Client{}
	meta, err := probeTarget(ctx, &client, *serial, flags.Arg(0), *user)
	if err != nil {
		return err
	}
	if abs == "" {
		name, err := defaultPath()
		if err != nil {
			return fmt.Errorf("choose history recording path: %w", err)
		}
		abs, err = filepath.Abs(name)
		if err != nil {
			return err
		}
	}
	count, created, err := capture.CollectHistory(ctx, client, meta, abs)
	if !created {
		return fmt.Errorf("create history recording at %q: %w", abs, err)
	}
	if err != nil {
		err = fmt.Errorf("history recording at %q: %w", abs, err)
	}
	p := timelinePrinter{out: out}
	p.line("Recording %q, package %q. Retained exit history only.", abs, meta.Package)
	p.line("Stored %d Android exit report(s). Process instance association is unproven.", count)
	if count == 0 && err == nil {
		p.line("No matching reports in the retained history.")
	}
	handoff := "investigate --timeline"
	if shortcut {
		handoff = "open"
		if err != nil {
			handoff = "replay"
		}
	}
	p.line("  droidsleuth %s %s", handoff, shellRecordingPath(abs))
	return errors.Join(err, p.err)
}
