# Update recovery and compact patches

Recovery is a local preference, disabled by default. Open **Settings → Recover interrupted updates**, or use `bonafile settings recovery on` and `bonafile settings recovery off`. Run `bonafile settings` to view it. It is stored in the local registry's `.settings.json` and affects that instance's checkouts, without altering shared history or other users' settings. Existing journals are always recovered when a project is opened, regardless of the current preference.

With recovery enabled, direct byte updates write a `pending-update.json` journal in the checkout's state directory before changing files. Opening the project's state after interruption completes that update automatically. Recovery accepts unchanged bytes, completed writes, and partially written ranges, verifies both content hashes, flushes file data, and then saves the target history. The journal is removed only after those steps are durable.

If files contain conflicting edits, recovery stops and retains the journal. Preserve the files and journal before attempting manual repairs. A pending journal represents an authorized update and recovery finishes it even if the initiating process never reported success.

This journal covers the direct text update path. Directory changes, branch switches, and updates using staged replacements still use the existing rollback implementation and do not yet have automatic crash recovery. Tests exercise persisted interruption states, including partial writes, but do not emulate storage hardware failure. Run one Bonafile process per checkout while updating or recovering it.

Durability has a cost. On the development machine the 200-file, eight-commit update measured roughly 120–123 ms on subsequent runs with journal and file flushes, compared with the earlier roughly 13 ms without durable file flushing. Up to eight independent file flushes run concurrently.

The patch writer now searches up to 64 nearby lines for alignment after insertions and deletions. It emits independent source and destination line numbers, omitting large unchanged gaps. If alignment is outside that window, it emits the remaining replacement region. Existing Go readers support this unified diff format. Very old Python readers that use destination offsets for source lines may not correctly apply the new shifted hunks. Previously stored patches remain readable. No shared snapshots or consensus shortcuts are introduced.

Validation commands

```sh
go test -race ./...
go vet ./...
go test ./src/patch -run '^$' -fuzz '^FuzzTextDeltaRoundTrip$' -fuzztime=10s
go test ./src/project -run '^TestRecoverInterruptedDirectUpdate$' -v
```
