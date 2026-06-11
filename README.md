# etui

A terminal UI for browsing and managing etcd clusters, built with [Bubble Tea](https://github.com/charmbracelet/bubbletea).

Five tabs cover the most common day-to-day tasks: browsing and editing keys, watching live events on a prefix, managing leases, exploring auth (users/roles/permissions), and inspecting cluster membership and maintenance.

---

## Requirements

- Go 1.26+
- A reachable etcd v3 cluster

## Install / Build

```sh
git clone https://github.com/ianaya89/etcdtl-tui
cd etcdtl-tui
go build -o bin/etui .
```

## Usage

```sh
# Connect to localhost (default)
./bin/etui

# Custom endpoints
./bin/etui -endpoints 10.0.0.1:2379,10.0.0.2:2379

# With mTLS
./bin/etui \
  -endpoints https://etcd.example.com:2379 \
  -cacert /etc/ssl/etcd/ca.crt \
  -cert   /etc/ssl/etcd/client.crt \
  -key    /etc/ssl/etcd/client.key

# With authentication
./bin/etui -user admin:s3cr3t

# From a config file
./bin/etui -config ./etcd.yaml
```

## Configuration

Configuration is resolved in this order (later sources win):

1. Built-in defaults (`127.0.0.1:2379`, dial-timeout `5s`)
2. YAML config file (path from `-config` flag or `ETCDTL_CONFIG` env var)
3. Environment variables
4. CLI flags

### CLI Flags

| Flag | Description |
|---|---|
| `-endpoints` | Comma-separated list of etcd endpoints |
| `-config` | Path to YAML config file |
| `-dial-timeout` | Connection dial timeout (e.g. `5s`) |
| `-user` | Username, or `user:password` |
| `-password` | Password |
| `-cacert` | CA certificate file |
| `-cert` | Client certificate file |
| `-key` | Client private key file |
| `-insecure-skip-tls-verify` | Skip TLS certificate verification |

### Environment Variables

Compatible with `etcdctl` environment variables.

| Variable | Description |
|---|---|
| `ETCDTL_CONFIG` | Path to YAML config file |
| `ETCDCTL_ENDPOINTS` | Comma-separated endpoints |
| `ETCDCTL_DIAL_TIMEOUT` | Dial timeout (e.g. `5s`) |
| `ETCDCTL_USER` | Username or `user:password` |
| `ETCDCTL_PASSWORD` | Password |
| `ETCDCTL_CACERT` | CA certificate file |
| `ETCDCTL_CERT` | Client certificate file |
| `ETCDCTL_KEY` | Client private key file |
| `ETCDCTL_INSECURE_SKIP_TLS_VERIFY` | `true` or `1` to skip TLS verification |

### YAML Config File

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

---

## Keybindings

A persistent shortcut bar at the bottom always shows the keys available in the current view and mode, so the available actions are discoverable without a separate help screen. Transient status and error messages appear on the right side of that bar.

### Global

| Key | Action |
|---|---|
| `Tab` | Next tab |
| `Shift+Tab` | Previous tab |
| `q` / `Ctrl+C` | Quit |

### Keys Tab

Browse keys with fuzzy search. The left pane lists keys; the right pane shows key metadata (create/mod/version revisions, lease, byte size, line count, detected type) and the value. Values are auto-detected: JSON is pretty-printed and syntax-colored, binary is shown as a hex dump, everything else as plain text.

| Key | Action |
|---|---|
| `↑` / `k` | Move up |
| `↓` / `j` | Move down |
| `Enter` | Open value full-screen (scrollable; `/` to search, `Esc`/`q` to close). In tree mode, expand/collapse the directory under the cursor |
| `t` | Toggle tree / flat view |
| `→` / `l` | Expand directory (tree mode) |
| `←` / `h` | Collapse directory (tree mode) |
| `/` | Fuzzy find (live filter, matched runes highlighted) |
| `p` | Set server-side scope prefix (reloads) |
| `r` | Refresh |
| `n` | New key (opens editor) |
| `e` | Edit selected key (opens editor) |
| `d` | Delete selected key, or all keys under a directory in tree mode (prompts `y/n`) |
| `y` | Copy the selected value to the clipboard |
| `Y` | Copy the selected key to the clipboard |
| `E` | Export keys under the current scope to a JSON file (prompts for path) |
| `I` | Import keys from a JSON file (prompts for path) |

**Export/import**: `E` dumps every key/value under the current scope prefix to a JSON file (default `etcd-export.json`); values are base64-encoded so binary data round-trips safely. `I` reads such a file and writes every entry back with `Put`. The dump format is `{"prefix", "count", "keys": [{"key", "value"}]}`.

**Tree view** (`t`) groups keys into an expandable hierarchy by splitting on `/`. Directories show a fold marker (`▸`/`▾`) and child count; expand with `→`/`l` or `Enter`, collapse with `←`/`h`. Deleting a directory node removes the whole subtree. Fuzzy find (`/`) always operates on the flat list.

**Fuzzy find** (`/`) filters the loaded keys client-side as you type; `↑`/`↓` (or `Ctrl+P`/`Ctrl+N`) move the selection, `Enter` keeps the filter, `Esc` clears it. Use **scope prefix** (`p`) to control how many keys are loaded from the server in the first place — useful on large clusters.

**Full-screen value viewer** (`Enter`): scroll with `↑`/`↓`/PgUp/PgDn. Press `/` to search within the value — type a query (case-insensitive, matches highlighted), `Enter` to lock it in, then `n`/`N` to jump to the next/previous match. `Esc` clears the search; `Esc`/`q` again closes the viewer.

**Editor**: `Tab` switches between the key field and the value area. `Ctrl+E` opens the value in `$EDITOR` (falls back to `vi`) for editing large or structured values, reading the result back on save. `Ctrl+S` saves to etcd. `Ctrl+G` does a **guarded save** (compare-and-swap): the write is committed in an etcd transaction only if the key's mod revision is unchanged since it was loaded — for a new key, only if it does not already exist. On a conflict (another client wrote in the meantime) the save is rejected and the current revision is reported, so you can reload (`r`) and retry without clobbering the other change. `Esc` cancels.

### Watch Tab

Stream live PUT/DELETE events on a prefix. Each event shows a sequence number, revision, event type, key, and (for PUT events) a truncated value. The log is capped at 1000 events.

| Key | Action |
|---|---|
| `w` | Start / stop watch |
| `/` | Set prefix |
| `c` | Clear event log |

### Leases Tab

Lists active leases with their ID, remaining TTL, and attached-key count. The right pane shows the selected lease's TTL (remaining + granted) and the full list of keys bound to it.

| Key | Action |
|---|---|
| `↑` / `k` | Move up |
| `↓` / `j` | Move down |
| `x` | Revoke the lease and delete its keys (prompts `y/n`) |
| `r` | Refresh |

### Auth Tab

Read-only explorer for the cluster's RBAC. The header shows whether auth is enabled and the current auth revision. The left pane lists users and roles in two sections; the right pane shows the selected user's granted roles, or the selected role's permissions (mode + key/prefix/range).

| Key | Action |
|---|---|
| `↑` / `k` | Move up |
| `↓` / `j` | Move down |
| `r` | Refresh |

### Cluster Tab

Lists all cluster members with health status (`●`), leader marker (`★`), ID, client and peer URLs, version, and database size. Active alarms (e.g. `NOSPACE`, `CORRUPT`) are shown at the top, or "no active alarms".

| Key | Action |
|---|---|
| `r` | Refresh |
| `f` | Defragment all members (prompts `y/n`) |
| `c` | Compact history to the current revision (prompts `y/n`) |
| `s` | Save a snapshot to a file (prompts for path) |

**Maintenance**: `f` defragments every member's backend (safe but blocking); `c` compacts the keyspace history to the current revision to reclaim space (irreversible); `s` streams a full snapshot to the given path (default `etcd-snapshot.db`).

---

## Development

```sh
go test ./...
```

The test suite includes smoke tests, CRUD round-trip tests, a watch bridge/UI-flow test, fuzzy and value-formatting unit tests, tree build/toggle tests, and a maintenance test. Most run against a live etcd instance reachable at `127.0.0.1:2379` (override with `ETCD_TEST_ENDPOINT`).

> **Warning:** `TestMaintenance` defragments, compacts, and snapshots the target cluster. Run the suite only against a disposable local etcd, never production.
