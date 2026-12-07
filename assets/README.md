# Terminal demo provenance

[The demo](incident-demo.gif) shows the wide-terminal layout opening a
retained exit-history recording offline with `droidsleuth open FILE`. The recording
came from the API 37 Google Play x86-64 emulator release gate and contains the
project's disposable validation app. See the [release-readiness record](../IMPLEMENTATION.md#runtime-evidence-and-measured-cost).

The recording was copied to a private temporary directory and its ADB serial
was redacted before inspection. Four frames were captured from a 112×17 tmux
session with ADB off PATH. The selected PID and UID values are masked in all
frames. The database and raw captures stay private.

The demo opens the incident index, selects an exit report with **Enter**, opens
its stored evidence references with **e**, and selects the referenced lines
with **Enter**. The incident preview shows host collection bounds and the
unproven association. The timeline preview counts recorded gap rows in the
loaded window. The stored evidence shows Android's reported reason.
