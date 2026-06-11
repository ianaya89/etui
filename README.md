# etui

[![CI](https://github.com/ianaya89/etcdtl-tui/actions/workflows/ci.yml/badge.svg)](https://github.com/ianaya89/etcdtl-tui/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/ianaya89/etcdtl-tui?sort=semver)](https://github.com/ianaya89/etcdtl-tui/releases)
![Go](https://img.shields.io/github/go-mod/go-version/ianaya89/etcdtl-tui)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

A terminal UI for browsing and managing etcd clusters, built with Go and [Bubble Tea](https://github.com/charmbracelet/bubbletea). Five tabs cover the most common day-to-day tasks: **Keys** (browse, search, edit), **Watch** (live event stream), **Leases** (list and revoke), **Auth** (RBAC explorer), and **Cluster** (membership and maintenance).

![demo](demo.gif)

etui connects to etcd via CLI flags, `ETCDCTL_*` environment variables, or a YAML config file — the same variables `etcdctl` reads, so existing shell environments work without changes. TLS and mTLS are fully supported. See the [Configuration](#configuration) section for details.

**Features:** fuzzy key find (`/`) · tree view (`t`) · CRUD editor · full-screen value viewer with in-pager search · guarded compare-and-swap save (`Ctrl+G`) · `$EDITOR` integration (`Ctrl+E`) · JSON/text/binary value rendering · clipboard yank (`y`/`Y`) · export/import (`E`/`I`) · live watch · lease management · RBAC explorer · cluster maintenance (defrag/compact/snapshot/alarms) · etcdctl-compatible config · TLS

---

## Requirements

- Go 1.26+ (to build from source)
- A reachable etcd v3 cluster

---

## Installation

Prebuilt binaries are published for:

| OS | Architectures |
|---|---|
| Linux | `amd64`, `arm64` |
| macOS | `amd64` (Intel), `arm64` (Apple Silicon) |

### Install script

```sh
curl -fsSL https://raw.githubusercontent.com/ianaya89/etcdtl-tui/main/install.sh | sh
```

Downloads the right release tarball, verifies its checksum, and installs `etui` to `~/.local/bin`. Override with `ETUI_VERSION` (a specific tag) or `ETUI_INSTALL_DIR` (target directory).

### Homebrew

```sh
brew install ianaya89/tap/etui
```

### Prebuilt binary

Download the archive for your platform from the [Releases](https://github.com/ianaya89/etcdtl-tui/releases) page, extract it, and place `etui` somewhere on your `$PATH`.

### From source

```sh
git clone https://github.com/ianaya89/etcdtl-tui
cd etcdtl-tui
go build -o bin/etui .
```

---

## Usage

```sh
# Connect to localhost (default: 127.0.0.1:2379)
./bin/etui

# Custom endpoints
./bin/etui --endpoints 10.0.0.1:2379,10.0.0.2:2379

# With mTLS
./bin/etui \
  --endpoints https://etcd.example.com:2379 \
  --cacert /etc/ssl/etcd/ca.crt \
  --cert   /etc/ssl/etcd/client.crt \
  --key    /etc/ssl/etcd/client.key

# With username and password
./bin/etui --user admin:s3cr3t

# From a config file
./bin/etui --config ./etcd.yaml
```

etui reads `ETCDCTL_*` environment variables, so any environment already configured for `etcdctl` works without additional flags.

---

## Keybindings

A persistent shortcut bar at the bottom of the screen always shows the keys available in the current view and mode, so actions are discoverable without a separate help screen. Transient status and error messages appear on the right side of that bar.

### Global

| Key | Action |
|---|---|
| `Tab` | Next tab |
| `Shift+Tab` | Previous tab |
| `q` / `Ctrl+C` | Quit |

---

### Keys

Browse and edit the keyspace. The left pane lists keys; the right pane shows key metadata (create/mod/version revisions, lease, byte size, detected type) and the value. Values are auto-detected: JSON is pretty-printed and syntax-colored, binary data is rendered as a hex dump, everything else as plain text.

| Key | Action |
|---|---|
| `↑` / `k` | Move up |
| `↓` / `j` | Move down |
| `Enter` | Open value full-screen (scrollable). In tree mode, expand/collapse the directory under the cursor |
| `t` | Toggle tree / flat view |
| `→` / `l` | Expand directory (tree mode) |
| `←` / `h` | Collapse directory (tree mode) |
| `/` | Fuzzy find — live filter as you type, matched characters highlighted |
| `p` | Set server-side scope prefix (reloads from etcd) |
| `r` | Refresh |
| `n` | New key (opens editor) |
| `e` | Edit selected key (opens editor) |
| `d` | Delete selected key; in tree mode on a directory node, deletes all keys under that prefix (prompts `y/n`) |
| `y` | Copy the selected value to the clipboard |
| `Y` | Copy the selected key to the clipboard |
| `E` | Export keys under the current scope to a JSON file (prompts for path) |
| `I` | Import keys from a JSON file (prompts for path) |

> **Fuzzy find** (`/`): filters loaded keys client-side as you type. `↑`/`↓` (or `Ctrl+P`/`Ctrl+N`) move the selection, `Enter` keeps the filter, `Esc` clears it. Fuzzy find always operates on the flat list regardless of tree mode. Use **scope prefix** (`p`) to control how many keys are fetched from the server.

> **Tree view** (`t`): groups keys into an expandable hierarchy by splitting on `/`. Directories show a fold marker (`▸`/`▾`) and child count; expand with `→`/`l` or `Enter`, collapse with `←`/`h`. Deleting a directory node removes the whole subtree (prompts `y/n`).

> **Full-screen value viewer** (`Enter`): scroll with `↑`/`↓`/PgUp/PgDn. Press `/` to search within the value — type a query (case-insensitive, matches highlighted), `Enter` to confirm, then `n`/`N` to jump to the next/previous match. `Esc` clears the search; pressing `Esc` or `q` again closes the viewer.

> **Editor**: `Tab` switches between the key field and the value area. `Ctrl+E` opens the value in `$EDITOR` (falls back to `vi`) and reads the result back on save. `Ctrl+S` saves directly to etcd. `Ctrl+G` does a **guarded save** (compare-and-swap): the write commits in an etcd transaction only if the key's mod revision is unchanged since it was loaded — if another client wrote in the meantime, the save is rejected and the current revision is reported so you can reload (`r`) and retry. `Esc` cancels.

---

### Watch

Stream live PUT/DELETE events on a prefix. Each event shows a sequence number, revision, event type, key, and (for PUT events) a truncated value. The log is capped at 1000 events.

| Key | Action |
|---|---|
| `w` | Start / stop watch |
| `/` | Set watch prefix |
| `c` | Clear event log |

---

### Leases

Lists active leases with their ID, remaining TTL, and attached-key count. The right pane shows the selected lease's remaining and granted TTL and the full list of keys bound to it.

| Key | Action |
|---|---|
| `↑` / `k` | Move up |
| `↓` / `j` | Move down |
| `x` | Revoke the selected lease and delete its keys (prompts `y/n`) |
| `r` | Refresh |

---

### Auth

Read-only explorer for the cluster's RBAC. The header shows whether auth is enabled and the current auth revision. The left pane lists users and roles in two sections; the right pane shows the selected user's granted roles, or the selected role's permissions (mode + key/prefix/range).

| Key | Action |
|---|---|
| `↑` / `k` | Move up |
| `↓` / `j` | Move down |
| `r` | Refresh |

---

### Cluster

Lists all cluster members with health status (`●`), leader marker (`★`), ID, client and peer URLs, version, and database size. Active alarms (e.g. `NOSPACE`, `CORRUPT`) are shown at the top of the view.

| Key | Action |
|---|---|
| `r` | Refresh |
| `f` | Defragment all members (prompts `y/n`) |
| `c` | Compact history to the current revision (prompts `y/n`) |
| `s` | Save a snapshot to a file (prompts for path, default `etcd-snapshot.db`) |

> **Maintenance**: `f` defragments every member's backend (safe but blocking); `c` compacts the keyspace history to the current revision to reclaim space (irreversible); `s` streams a full snapshot to the given path.

---

## Configuration

Configuration is resolved in this order — later sources win:

```
defaults < YAML file < environment variables < CLI flags
```

| Flag | Env var | Default | Description |
|---|---|---|---|
| `--endpoints` | `ETCDCTL_ENDPOINTS` | `127.0.0.1:2379` | Comma-separated list of etcd endpoints |
| `--config` | `ETCDTL_CONFIG` | — | Path to YAML config file |
| `--dial-timeout` | `ETCDCTL_DIAL_TIMEOUT` | `5s` | Connection dial timeout (e.g. `10s`) |
| `--user` | `ETCDCTL_USER` | — | Username, or `user:password` |
| `--password` | `ETCDCTL_PASSWORD` | — | Password |
| `--cacert` | `ETCDCTL_CACERT` | — | CA certificate file |
| `--cert` | `ETCDCTL_CERT` | — | Client certificate file |
| `--key` | `ETCDCTL_KEY` | — | Client private key file |
| `--insecure-skip-tls-verify` | `ETCDCTL_INSECURE_SKIP_TLS_VERIFY` | `false` | Skip TLS certificate verification |

### YAML config file

```yaml
endpoints:
  - 10.0.0.1:2379
  - 10.0.0.2:2379
dial_timeout: "5s"
username: admin
password: s3cr3t
cacert: /etc/ssl/etcd/ca.crt
cert: /etc/ssl/etcd/client.crt
key: /etc/ssl/etcd/client.key
insecure_skip_verify: false
```

Pass `--config ./etcd.yaml` or set `ETCDTL_CONFIG=./etcd.yaml` to load it.

### Environment variables

```sh
export ETCDCTL_ENDPOINTS="10.0.0.1:2379,10.0.0.2:2379"
export ETCDCTL_CACERT="/etc/ssl/etcd/ca.crt"
export ETCDCTL_CERT="/etc/ssl/etcd/client.crt"
export ETCDCTL_KEY="/etc/ssl/etcd/client.key"
./bin/etui
```

---

## How it works

- All etcd I/O is performed asynchronously via Bubble Tea commands, keeping the UI responsive.
- The watch uses a generation-guarded channel bridge: each `startWatch` call increments a generation counter, and stale events from a previous generation are silently dropped.
- Values are auto-detected on load: valid JSON is pretty-printed and syntax-colored; data containing non-printable bytes is rendered as a hex dump; everything else is shown as plain text.
- Guarded save (`Ctrl+G`) issues an etcd `Txn` that compares the key's current mod revision against the revision recorded when the editor was opened; the write commits only if they match.
- Export format is a JSON object with `prefix`, `count`, and a `keys` array of `{"key", "value"}` entries; values are base64-encoded so binary data round-trips safely.

---

## Layout

```
etcdtl-tui/
├── main.go                      # entry point: config, client, tea.Program
├── go.mod
├── internal/
│   ├── config/
│   │   └── config.go            # flag/env/YAML resolution with precedence chain
│   ├── etcd/
│   │   └── client.go            # etcd client wrapper (CRUD, watch, leases, auth, maintenance)
│   └── ui/
│       ├── app.go               # root model: tab switcher, shortcut bar, status line
│       ├── keymap.go            # shared key bindings (bubbles/key)
│       ├── styles.go            # lipgloss styles and value formatter
│       ├── value.go             # auto-detect JSON/binary/text, hex dump, colorizer
│       ├── tree.go              # build and flatten key hierarchy for tree view
│       ├── keys.go              # Keys tab: browse, fuzzy, editor, value viewer
│       ├── watch.go             # Watch tab: live event stream
│       ├── lease.go             # Leases tab: list and revoke
│       ├── auth.go              # Auth tab: RBAC explorer
│       ├── cluster.go           # Cluster tab: members, alarms, maintenance
│       └── editor.go            # CRUD editor overlay (key + value, $EDITOR shellout)
```

---

## Development

```sh
go build ./...
go test ./...
```

> **Warning:** the test suite runs against a live etcd at `127.0.0.1:2379`. Override with `ETCD_TEST_ENDPOINT`. `TestMaintenance` defragments, compacts, and snapshots the target cluster — never run the suite against production.

`demo.tape` contains a [VHS](https://github.com/charmbracelet/vhs) script; run `vhs demo.tape` to regenerate `demo.gif`.

### Releasing

Releases are automated with [GoReleaser](https://goreleaser.com). Pushing a `v*` tag triggers the [release workflow](.github/workflows/release.yml), which cross-compiles the Linux/macOS binaries, publishes a GitHub release with archives and checksums, and updates the Homebrew tap.

```sh
git tag v0.1.0
git push origin v0.1.0
```

Validate the config locally with `goreleaser check`, or dry-run the whole pipeline with `goreleaser release --snapshot --clean --skip=publish`. The release job needs a `HOMEBREW_TAP_TOKEN` repository secret (a PAT with write access to `ianaya89/homebrew-tap`).

---

## Changelog

See [CHANGELOG.md](CHANGELOG.md).

---

## License

[MIT](LICENSE)
