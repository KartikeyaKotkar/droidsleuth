# DroidSleuth v0.3.0-rc1

Investigate a package-private worker exit while the app's main process stays
alive. Private mode records the main process and workers such as
`com.example.app:remote` under the selected user's exclusive package UID.

```sh
droidsleuth watch --processes private --summary --out workers.db com.example.app
droidsleuth investigate --tui workers.db
```

The timeline identifies each observed worker instance and shows the main
process identities at the worker's last-presence and first-absence snapshots.
An observed disappearance leaves its cause unknown. Android crash and
exit-history reports remain separate evidence with unproven instance
association.

## Recording compatibility

Private mode writes schema 4. This candidate replays and investigates schemas
1–4. Use this candidate or a compatible reader to open schema 4. Plain
`watch` and `collect-history` write schema 2, and `watch --resources` writes
schema 3. CPU and RSS are available in main-process mode.

## Tested scope and limits

- Linux amd64 with Go 1.23.12. Live private-worker capture passed on Android
  API 30 AOSP and API 37 Google Play x86-64 emulators. Physical-device and OEM
  validation for private mode remain deferred.
- Private mode tracks up to 16 concurrent instances. Shared-UID packages,
  isolated services, and globally named processes fall outside its scope.
  An unverifiable UID mapping or an incomplete process read creates a gap
  during capture.
- Snapshots can miss short-lived processes. Finite diagnostic buffers,
  retained-history limits, permissions, and Android format differences can
  leave evidence unavailable. The API 37 PID-first `am_crash` event format
  remains unsupported.
- Recordings and exports may contain sensitive identifiers and app
  diagnostics. Review them before sharing.

## Install on Linux amd64

Place the candidate archive and `SHA256SUMS` in the same directory.

```sh
sha256sum -c SHA256SUMS &&
tar -xzf droidsleuth-v0.3.0-rc1-linux-amd64.tar.gz &&
install -Dm755 droidsleuth-v0.3.0-rc1-linux-amd64/droidsleuth "$HOME/.local/bin/droidsleuth"
```

Add `$HOME/.local/bin` to PATH or invoke the binary by its full path. Live
collection requires Android SDK Platform-Tools and an authorized device.
Replay, timeline investigation, and the TUI work offline.

The archive includes `BUILD_INFO`, the MIT license, and third-party notices.
[Usage and validation record](https://github.com/KartikeyaKotkar/droidsleuth/blob/main/IMPLEMENTATION.md#v03-package-private-worker-investigation)
