# Usage guide

Start with the [installation and workflow examples](../README.md). The
commands below use an installed `droidsleuth` binary on PATH.

## Choose a device and package

`droidsleuth devices` lists ADB targets and their states. If multiple devices
are attached, pass `--device SERIAL` to `history`, `capture`, `watch`, or
`collect-history`.
These commands default to the current Android user. Use `--user ID` to select
another installed copy of the package. For a debug build or product flavor,
use the application ID of the installed variant. Flags precede positional arguments.

## Post-exit collection

`history PACKAGE` saves Android's retained exit reports and prints a copyable
`open FILE` command. It saves to the managed directory used by `capture`.
Use `--out FILE` to choose an unused path. On the v0.2.0 release, use
`collect-history --out FILE PACKAGE` followed by `investigate --tui FILE`.

Collection performs a package-scoped read of Android's retained exit reports. The
recording has no live process samples, CPU/RSS context, or logcat stack
excerpts. The Android reason and affected PID remain source claims.

A denied, unsupported, or malformed read returns an error. If `history`
created a recording before failing, it prints a `replay FILE` command for
inspecting any committed evidence and gaps.
Package removal, UID changes, and retention limits can restrict history.
When the wall time cannot be converted, the raw time is retained and the
occurrence instant remains unknown. The zone sampled at retrieval may differ
from the zone at the incident.

## Live recording

`capture PACKAGE` records with summary output and prints a copyable
`open FILE` command for the finalized recording. Use `--out FILE` to choose a
specific path. It accepts the same capture options as `watch`.

`watch --summary` prints readiness after the first committed successful
snapshot. A successful snapshot can show the process absent. Stop with
Ctrl+C or SIGTERM, or set `--duration`. The summary lists up to five of
the newest indexed incident anchors and commands for the exact recording.
Reports can predate the capture. The index orders them by when DroidSleuth
collected them. Open a report to see its device occurrence time, if available.
When there are no anchors, use the printed replay command to inspect stored
observations and coverage. A post-finalization summary error includes the
recording path so you can open it directly.

Use a new filename with `--out`. Without it, `watch` creates a recording
under `$XDG_STATE_HOME/droidsleuth`, normally `~/.local/state/droidsleuth`.
Recordings use mode `0600`. Review any recording, JSON export, or terminal
transcript before sharing.

### Private worker tracking

Use a development build to investigate a worker failure while the main
process stays alive.

```sh
droidsleuth watch --processes private --summary --out workers.db com.example.app
droidsleuth investigate --tui workers.db
```

The collector checks that Package Manager lists exactly one installed package
under the selected user's UID. It tracks the exact main name and
`com.example.app:<suffix>` workers with that UID, up to 16 concurrent
instances. A failed ownership check, unreadable selected process, or overflow
records a snapshot gap. Worker disappearance leaves its cause unknown.
Incident details show the main instances observed at the worker incident's
snapshot endpoints. Activity between polls remains unknown.

Private mode writes schema 4 and requires a reader that supports it.
Use ordinary `watch --resources` for main-process CPU/RSS. Shared UID
packages, isolated services, and globally named processes are outside private
mode. Android reports remain separate source claims with unproven instance
association.

## Offline investigation

```text
droidsleuth open FILE
droidsleuth investigate --tui FILE
droidsleuth investigate --timeline --incident ID --before 15s --after 30s FILE
droidsleuth investigate --timeline --json --last
droidsleuth replay --json FILE
```

Use an ID listed for your recording. `L` IDs refer to recorded
disappearances and `E` IDs refer to source reports. Incident views show
host collection bounds separately from Android occurrence time. The default
context window is 30 seconds on each side. `--before` and `--after` accept
durations from zero to five minutes. `--last` selects the newest finalized
recording in the managed directory. Use the explicit path for custom files.

| TUI key | Action |
| --- | --- |
| Arrow keys, `j`/`k`, Page Up/Down | Move or page through a view |
| Home / End | Jump to the start or end of a list or inspector |
| Enter / Esc | Open selection / go back |
| `g` | Open by incident ID, including IDs beyond the index cap |
| `e` / `w` | Inspect evidence references / cycle context windows |
| `r` / `?` | Retry a read / show help |
| `q` / Ctrl+C | Quit |

Use a terminal with at least 40 columns and 10 rows. For redirected output,
use `--timeline`. The TUI verifies evidence references against their stored
rows and displays captured truncation. Quit and reopen the TUI if the file changes.
At 108 columns and 14 rows or larger, the incident index and timeline show a
preview of the selection. The timeline preview counts only recorded gap rows
in the loaded window. Press Enter for the full observation.

Replay JSON emits a metadata object followed by stored observations.
`history`, `collect-history`, and plain `watch` write schema 2. `watch --resources` writes
schema 3. All current readers support schemas 1–3. Development builds with
private-worker support also read schema 4. Timeline mode and `--last`
require a finalized recording.

CPU is shown as a percentage of one logical CPU across a measured interval.
Multithreaded workloads can exceed 100%. Rates stop across snapshot gaps,
identity changes, counter resets, or ambiguous timing. RSS is approximate
and can include shared pages. Either metric can be unavailable independently.

### Share an incident summary

List incident IDs and choose one to summarize.

```sh
droidsleuth investigate --timeline session.db
droidsleuth investigate --report --incident L42.0 session.db > incident.md
```

Use an ID from your recording. The report uses 30 seconds of context on each
side and shows observed facts, Android's source claims, and coverage gaps.
It omits package and process names, raw logs and errors, device and process
identifiers, absolute timestamps, and recording paths. Observation and line
numbers refer to the original recording. Review the summary before sharing.

## Troubleshooting

- **No device listed.** Run `adb devices -l`. For USB, check the data cable
  and that USB debugging is enabled. An `unauthorized` row means the device
  is visible. Unlock it and accept the debugging prompt for your computer.
  If the shell cannot find `adb`, put Android SDK Platform-Tools on PATH.
- **Package or snapshot probe failed.** Verify the package is installed for
  the selected user. Check the API level and available process sources.
- **Expected crash or ANR absent.** Inspect recorded gaps with replay.
  Finite buffers and bounded logcat reads can miss evidence. Try post-exit
  history if Android still retains a report.
- **Recording opens in text mode only.** Use a TTY on both input and output
  for the interactive UI. Use timeline JSON for scripts or redirected output.

See the [implementation record](../IMPLEMENTATION.md) for collection bounds
and validation details.

## Validation scope

The v0.2.0 release gate ran post-exit collection on API 30 AOSP and API 37
Google Play x86-64 emulators. The
[release record](../IMPLEMENTATION.md#v020-release-readiness-gate) gives
the tested image fingerprints and measurements.

Post-release validation used the published v0.2.0 binary on one Motorola
Edge 70 Fusion running API 37. A read-only Settings collection matched 16
retained exit reports against independent package-scoped ADB reads.
SIM Toolkit provided a successful empty-history case. A two-minute Settings
recording captured 99 process snapshots with CPU and RSS and no snapshot
gaps. One logcat poll reported incomplete coverage. History and live
recordings passed offline text, JSON, and TUI checks.

The [development checkout review](../IMPLEMENTATION.md#development-checkout-onboarding-review)
repeated both workflows on the same phone and compared the new recordings
with independent ADB reads. The emulator and phone runs cover specific builds.
Available history, log formats and shell permissions can differ on another device.
