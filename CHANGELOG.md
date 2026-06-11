# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

---

## [0.1.0] - 2026-06-11

### Added

- **Keys tab**: browse the etcd keyspace with a split pane showing key metadata (create/mod/version revisions, lease, size, detected type) and value preview.
- **Watch tab**: stream live PUT/DELETE events on a prefix; log capped at 1000 events with start/stop toggle and clear.
- **Cluster tab**: list cluster members with health status, leader marker, ID, client/peer URLs, version, and database size; surface active alarms (NOSPACE, CORRUPT, etc.).
- **Fuzzy key find** (`/`): client-side live filter with matched characters highlighted; `Ctrl+P`/`Ctrl+N` move selection while typing.
- **Value auto-detection**: JSON values are pretty-printed and syntax-colored; binary data is rendered as a hex dump; everything else shown as plain text.
- **etcdctl-compatible configuration**: resolve connection settings from defaults, YAML file (`--config` / `ETCDTL_CONFIG`), `ETCDCTL_*` environment variables, and CLI flags, with that precedence order.
- **TLS and mTLS support**: `--cacert`, `--cert`, `--key`, `--insecure-skip-tls-verify` flags and matching env vars.
- **Persistent shortcut bar**: context-aware help line at the bottom of every screen; status and error messages appear on the right.
- **Tree view** (`t`): group keys into an expandable hierarchy by `/` separators; fold/unfold with arrow keys or `Enter`; fold markers show child counts.
- **Clipboard yank**: `y` copies the selected value to the OS clipboard; `Y` copies the key.
- **Cluster maintenance actions**: defragment all members (`f`), compact history to the current revision (`c`), save a snapshot to a file (`s`); each prompts for confirmation.
- **Leases tab**: list active leases with ID, remaining TTL, granted TTL, and attached keys; revoke a lease with `x`.
- **Auth tab**: read-only RBAC explorer listing users (with granted roles) and roles (with permissions — mode, key, prefix, or range); shows auth-enabled status and auth revision.
- **Export/import** (`E`/`I`): dump all keys under the current scope prefix to a JSON file (values base64-encoded for binary safety); restore from such a file with bulk `Put`.
- **Full-screen value viewer**: open with `Enter`; scroll with arrows/PgUp/PgDn; in-pager search with `/` (case-insensitive, matches highlighted), `n`/`N` to jump between matches.
- **`$EDITOR` integration** (`Ctrl+E` in editor): open the value in `$EDITOR` (falls back to `vi`) via a temp file, read the result back on save.
- **Guarded save** (`Ctrl+G` in editor): compare-and-swap write via an etcd `Txn`; rejects the write and reports the current revision if another client modified the key since it was loaded.
