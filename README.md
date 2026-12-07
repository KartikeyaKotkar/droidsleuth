# DroidSleuth

**Investigate an Android app exit from your Linux terminal, even after the process is gone.**

When an app disappears during testing, retrieve the exit reports Android still
has. If you can reproduce the problem, record the main process, crash and ANR
reports, and optional CPU/RSS together. Open one local SQLite file offline
to see what was observed, read the supporting lines, and find gaps in coverage.

![DroidSleuth TUI showing the incident preview, timeline coverage gap, and stored Android report](assets/incident-demo.gif)

*Follow a retained Android exit report through the new TUI, from the incident
preview to the stored source lines. Captured offline from a sanitized API 37
emulator recording.* [Demo provenance](assets/README.md)

## Choose a workflow

[Build from this checkout](#install-the-development-build-with-go) for the
`history`, `capture`, and `open` shortcuts. Connect an authorized Android
device and run `droidsleuth devices`. Look for state `device`. Replace
`com.example.app` with your installed app's application ID.
If several devices are connected, add `--device SERIAL` before the package name.

### The incident already happened

If the app is still installed, retrieve the exit reports Android retained for
the selected user.

```sh
droidsleuth history com.example.app
```

Copy the `open` command printed after collection. The recording contains
Android's reported reasons and available timestamps.
A successful empty read means Android returned no matching retained report. See
[the usage guide](docs/usage.md#post-exit-collection) for source failures and
partial results.

### You can reproduce the incident

```sh
droidsleuth capture com.example.app
```

Wait for **Capture ready**, reproduce the problem, then press **Ctrl+C** to
finalize. Copy the `open` command from the summary. It already contains the
recording path. To choose the file yourself:

```sh
droidsleuth capture --out repro.db com.example.app
droidsleuth open repro.db
```

Add `--resources` before the package name for main-process CPU/RSS or
`--duration 30s` for a timed capture. Use `--processes private` to record workers
such as `com.example.app:remote`. Private mode requires an exclusive package
UID and writes schema 4.
[Private process scope and compatibility](docs/usage.md#private-worker-tracking)

## What you can inspect

- **Process lifecycle.** DroidSleuth distinguishes process instances using
  boot ID, UID, PID, and kernel start ticks, so PID reuse cannot stand in for
  identity. Snapshot and diagnostic coverage gaps are tracked separately.
- **Diagnostic evidence.** Inspect scoped crash and ANR reports, Android exit
  history, and the exact stored lines supporting a finding.
- **Resource context.** Optional CPU and approximate RSS samples describe the
  validated main process across observed intervals.
- **Offline timelines.** A bounded ADB capture writes a local recording that
  the TUI, text and JSON views, and raw replay can read without a connected
  device. v0.2.0 reads SQLite schemas 1–3. Development builds also read
  schema 4.

## Platforms and requirements

- **Host:** Linux. The release binary targets Linux amd64. Source builds
  require Go 1.23 or newer.
- **Android collection:** Android 11 / API 30 or later, Android SDK
  Platform-Tools (`adb` on PATH), and an authorized ADB connection. Live
  process tracking requires readable process identity sources. No root or
  companion app is required.
- **Tested targets:** The v0.2.0 post-exit release gate used API 30 and 37
  emulators. Subsequent read-only tests exercised exit history, live CPU/RSS
  and offline investigation on one Motorola Edge 70 Fusion (API 37).
  [Validation scope](docs/usage.md#validation-scope)

## Install v0.2.0

Download the [Linux amd64 archive][archive] and [SHA256SUMS][checksums] from
the [published release][release] into the same directory.

```sh
sha256sum -c SHA256SUMS
tar -xzf droidsleuth-v0.2.0-linux-amd64.tar.gz
install -Dm755 droidsleuth-v0.2.0-linux-amd64/droidsleuth "$HOME/.local/bin/droidsleuth"
export PATH="$HOME/.local/bin:$PATH"
```

With the released binary, retrieve and open retained reports with:

```sh
droidsleuth collect-history --out incident.db com.example.app
droidsleuth investigate --tui incident.db
```

For live recording on the released binary, use `watch --summary`.

### Install the development build with Go

On Linux with Go 1.23 or newer:

```sh
go install github.com/KartikeyaKotkar/droidsleuth/cmd/droidsleuth@main
```

Go installs the binary into `GOBIN` if set, or the first `GOPATH` entry's
`bin` directory by default. Add that directory to PATH. `@main` follows
development and includes the TUI shown above. For a pinned install, use the
checksummed release archive. The tagged v0.2.0 source predates the GitHub
module path.

From a local checkout, build with `go build -o droidsleuth ./cmd/droidsleuth`
and run the examples with `./droidsleuth`.

## Investigate from the terminal

```sh
droidsleuth investigate --timeline repro.db
droidsleuth investigate --timeline --json repro.db
droidsleuth replay --json repro.db
```

On wide terminals, preview the selected incident or observation beside the
list. Use **↑/↓** or **j/k** to move, **Enter** for details, **e** for evidence
references, and **Esc** to go back. Use **g** to open an incident by ID,
**w** to change the context window, **?** for help, and **q** to quit.
The terminal needs at least 40 columns by 10 rows. See the
[usage guide](docs/usage.md#offline-investigation) for incident IDs and
context windows.

## Evidence and limits

- A process disappearance leaves its cause **unknown**. Android reports can
  have an **unproven association** with a particular process instance. CPU,
  RSS, and nearby events provide context.
- Diagnostic coverage can be **incomplete**. Logcat buffers roll over, record
  reads are bounded, OEM formats vary, and exit history may expire or arrive
  late. An empty read cannot rule out an incident.
- Live capture defaults to the main process. Private-worker mode covers
  package-prefixed workers under the same exclusive package UID. Globally
  named processes, isolated services, and shared-UID packages fall outside
  that scope.
- Recordings and exports may contain device serials and app diagnostics.
  Review and sanitize them before sharing.

## Use with coding agents

Copy the portable [DroidSleuth skill](skills/droidsleuth/SKILL.md) into the
project you want to investigate. Use the path for your client.

| Client | Path from the project root |
| --- | --- |
| [Codex](https://developers.openai.com/codex/skills) | `.agents/skills/droidsleuth/SKILL.md` |
| [Claude Code](https://docs.anthropic.com/en/docs/claude-code/skills) | `.claude/skills/droidsleuth/SKILL.md` |
| [Google Antigravity](https://antigravity.google/docs/skills/) | `.agents/skills/droidsleuth/SKILL.md` |
| [OpenCode](https://opencode.ai/docs/skills/) | `.opencode/skills/droidsleuth/SKILL.md` |

Make `droidsleuth` available on the agent's PATH. The development build from
`@main` supports Markdown export. Ask the agent to use the `droidsleuth` skill
and give it a recording path or an Android package.

> Use DroidSleuth to investigate `session.db` and draft a shareable incident summary.

## Documentation and contributions

- [Usage guide](docs/usage.md) for capture options, offline analysis, and troubleshooting
- [Contributing guide](CONTRIBUTING.md) for building, testing, and submitting changes
- [Implementation record](IMPLEMENTATION.md) for architecture, validation, and limitations
- [Research and roadmap](PLAN.md) for project goals
- [Releases][release] and [issue tracker](https://github.com/KartikeyaKotkar/droidsleuth/issues)

DroidSleuth is [MIT licensed](LICENSE). Release archives include
`BUILD_INFO` and `THIRD_PARTY_NOTICES`.

[release]: https://github.com/KartikeyaKotkar/droidsleuth/releases/tag/v0.2.0
[archive]: https://github.com/KartikeyaKotkar/droidsleuth/releases/download/v0.2.0/droidsleuth-v0.2.0-linux-amd64.tar.gz
[checksums]: https://github.com/KartikeyaKotkar/droidsleuth/releases/download/v0.2.0/SHA256SUMS
