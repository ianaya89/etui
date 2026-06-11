package etcd

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/ianaya89/etcdtl-tui/internal/config"
	"go.etcd.io/etcd/api/v3/authpb"
	"go.etcd.io/etcd/api/v3/mvccpb"
	clientv3 "go.etcd.io/etcd/client/v3"
)

// Client wraps clientv3 with the operations the TUI needs.
type Client struct {
	c   *clientv3.Client
	cfg config.Config
}

// KV is a single key/value with its mod metadata.
type KV struct {
	Key            string
	Value          []byte
	CreateRevision int64
	ModRevision    int64
	Version        int64
	Lease          int64
}

// Member describes a cluster member plus its endpoint health.
type Member struct {
	ID         uint64
	Name       string
	PeerURLs   []string
	ClientURLs []string
	IsLeader   bool
	Healthy    bool
	DBSize     int64
	DBSizeUsed int64
	Version    string
	Error      string
}

// EventType mirrors the kind of change a watch reports.
type EventType string

const (
	EventPut    EventType = "PUT"
	EventDelete EventType = "DELETE"
)

// WatchEvent is a single change delivered by a watch.
type WatchEvent struct {
	Type     EventType
	Key      string
	Value    []byte
	Revision int64
}

// New dials etcd using the resolved config.
func New(ctx context.Context, cfg config.Config) (*Client, error) {
	cc := clientv3.Config{
		Endpoints:   cfg.Endpoints,
		DialTimeout: cfg.DialTimeout,
		Username:    cfg.Username,
		Password:    cfg.Password,
		Context:     ctx,
	}
	if cfg.TLSEnabled() {
		tlsCfg, err := buildTLS(cfg)
		if err != nil {
			return nil, err
		}
		cc.TLS = tlsCfg
	}
	c, err := clientv3.New(cc)
	if err != nil {
		return nil, err
	}
	return &Client{c: c, cfg: cfg}, nil
}

func buildTLS(cfg config.Config) (*tls.Config, error) {
	t := &tls.Config{InsecureSkipVerify: cfg.InsecureTLS}
	if cfg.Cert != "" && cfg.Key != "" {
		pair, err := tls.LoadX509KeyPair(cfg.Cert, cfg.Key)
		if err != nil {
			return nil, fmt.Errorf("load client cert: %w", err)
		}
		t.Certificates = []tls.Certificate{pair}
	}
	if cfg.CACert != "" {
		ca, err := os.ReadFile(cfg.CACert)
		if err != nil {
			return nil, fmt.Errorf("read cacert: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(ca) {
			return nil, fmt.Errorf("cacert %s: no valid certificates", cfg.CACert)
		}
		t.RootCAs = pool
	}
	return t, nil
}

func (c *Client) Close() error { return c.c.Close() }

func (c *Client) Endpoints() []string { return c.cfg.Endpoints }

// List returns keys under prefix (keys-only when valuesNeeded is false), sorted ascending.
func (c *Client) List(ctx context.Context, prefix string, withValues bool) ([]KV, error) {
	opts := []clientv3.OpOption{
		clientv3.WithPrefix(),
		clientv3.WithSort(clientv3.SortByKey, clientv3.SortAscend),
	}
	if !withValues {
		opts = append(opts, clientv3.WithKeysOnly())
	}
	resp, err := c.c.Get(ctx, prefix, opts...)
	if err != nil {
		return nil, err
	}
	out := make([]KV, 0, len(resp.Kvs))
	for _, kv := range resp.Kvs {
		out = append(out, toKV(kv))
	}
	return out, nil
}

// Get fetches a single key with its value.
func (c *Client) Get(ctx context.Context, key string) (*KV, error) {
	resp, err := c.c.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	if len(resp.Kvs) == 0 {
		return nil, nil
	}
	kv := toKV(resp.Kvs[0])
	return &kv, nil
}

// Put writes a value.
func (c *Client) Put(ctx context.Context, key, value string) error {
	_, err := c.c.Put(ctx, key, value)
	return err
}

// CASResult reports the outcome of a compare-and-swap.
type CASResult struct {
	Committed  bool
	CurrentRev int64 // mod revision currently in etcd (when the swap was rejected)
	Exists     bool  // whether the key currently exists (when rejected)
}

// CompareSwap writes value to key only if the key's current mod revision equals
// expectedRev — the optimistic-concurrency guard. expectedRev == 0 means
// "create only if absent". On rejection it returns the key's current state so
// the caller can report the conflict.
func (c *Client) CompareSwap(ctx context.Context, key, value string, expectedRev int64) (CASResult, error) {
	cmp := clientv3.Compare(clientv3.ModRevision(key), "=", expectedRev)
	resp, err := c.c.Txn(ctx).
		If(cmp).
		Then(clientv3.OpPut(key, value)).
		Else(clientv3.OpGet(key)).
		Commit()
	if err != nil {
		return CASResult{}, err
	}
	res := CASResult{Committed: resp.Succeeded}
	if !resp.Succeeded && len(resp.Responses) > 0 {
		if rng := resp.Responses[0].GetResponseRange(); rng != nil && len(rng.Kvs) > 0 {
			res.Exists = true
			res.CurrentRev = rng.Kvs[0].ModRevision
		}
	}
	return res, nil
}

// Delete removes a single key, returning how many keys were deleted.
func (c *Client) Delete(ctx context.Context, key string) (int64, error) {
	resp, err := c.c.Delete(ctx, key)
	if err != nil {
		return 0, err
	}
	return resp.Deleted, nil
}

// DeletePrefix removes every key under prefix.
func (c *Client) DeletePrefix(ctx context.Context, prefix string) (int64, error) {
	resp, err := c.c.Delete(ctx, prefix, clientv3.WithPrefix())
	if err != nil {
		return 0, err
	}
	return resp.Deleted, nil
}

// Watch streams changes for prefix until ctx is cancelled. Events arrive on the
// returned channel; it closes when the watch ends.
func (c *Client) Watch(ctx context.Context, prefix string) <-chan WatchEvent {
	out := make(chan WatchEvent)
	wch := c.c.Watch(ctx, prefix, clientv3.WithPrefix(), clientv3.WithPrevKV())
	go func() {
		defer close(out)
		for resp := range wch {
			if resp.Canceled {
				return
			}
			for _, ev := range resp.Events {
				we := WatchEvent{
					Key:      string(ev.Kv.Key),
					Value:    ev.Kv.Value,
					Revision: ev.Kv.ModRevision,
				}
				switch ev.Type {
				case clientv3.EventTypePut:
					we.Type = EventPut
				case clientv3.EventTypeDelete:
					we.Type = EventDelete
				}
				select {
				case out <- we:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out
}

// exportFile is the on-disk format for dump/restore. []byte values marshal to
// base64 automatically, so binary values round-trip safely.
type exportFile struct {
	Prefix string        `json:"prefix"`
	Count  int           `json:"count"`
	Keys   []exportEntry `json:"keys"`
}

type exportEntry struct {
	Key   string `json:"key"`
	Value []byte `json:"value"`
}

// ExportPrefix writes every key/value under prefix to path as JSON, returning
// the number of keys exported.
func (c *Client) ExportPrefix(ctx context.Context, prefix, path string) (int, error) {
	items, err := c.List(ctx, prefix, true)
	if err != nil {
		return 0, err
	}
	ef := exportFile{Prefix: prefix, Count: len(items)}
	for _, kv := range items {
		ef.Keys = append(ef.Keys, exportEntry{Key: kv.Key, Value: kv.Value})
	}
	data, err := json.MarshalIndent(ef, "", "  ")
	if err != nil {
		return 0, err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return 0, err
	}
	return len(items), nil
}

// ImportFile reads a JSON dump and writes every key/value into etcd, returning
// the number of keys written.
func (c *Client) ImportFile(ctx context.Context, path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var ef exportFile
	if err := json.Unmarshal(data, &ef); err != nil {
		return 0, fmt.Errorf("parse %s: %w", path, err)
	}
	n := 0
	for _, e := range ef.Keys {
		if _, err := c.c.Put(ctx, e.Key, string(e.Value)); err != nil {
			return n, fmt.Errorf("put %s: %w", e.Key, err)
		}
		n++
	}
	return n, nil
}

// Members lists cluster members and probes per-endpoint status/health.
func (c *Client) Members(ctx context.Context) ([]Member, error) {
	ml, err := c.c.MemberList(ctx)
	if err != nil {
		return nil, err
	}
	members := make([]Member, 0, len(ml.Members))
	byID := map[uint64]*Member{}
	for _, m := range ml.Members {
		mem := Member{
			ID:         m.ID,
			Name:       m.Name,
			PeerURLs:   m.PeerURLs,
			ClientURLs: m.ClientURLs,
		}
		members = append(members, mem)
		byID[m.ID] = &members[len(members)-1]
	}

	// Probe each member's first client URL for status + leader + db size.
	for i := range members {
		m := &members[i]
		if len(m.ClientURLs) == 0 {
			m.Error = "no client URL"
			continue
		}
		st, err := c.c.Status(ctx, m.ClientURLs[0])
		if err != nil {
			m.Error = err.Error()
			continue
		}
		m.Healthy = true
		m.Version = st.Version
		m.DBSize = st.DbSize
		m.DBSizeUsed = st.DbSizeInUse
		if lead, ok := byID[st.Leader]; ok {
			lead.IsLeader = true
		}
	}

	sort.Slice(members, func(i, j int) bool { return members[i].Name < members[j].Name })
	return members, nil
}

// AuthInfo summarizes the cluster's authentication state.
type AuthInfo struct {
	Enabled  bool
	Revision uint64
}

// User is an auth user and the roles granted to it.
type User struct {
	Name  string
	Roles []string
}

// Perm is a single permission grant within a role.
type Perm struct {
	Mode     string // READ | WRITE | READWRITE
	Key      string
	RangeEnd string
}

// Role is an auth role and its permissions.
type Role struct {
	Name  string
	Perms []Perm
}

// AuthStatus reports whether auth is enabled and the current auth revision.
func (c *Client) AuthStatus(ctx context.Context) (AuthInfo, error) {
	resp, err := c.c.AuthStatus(ctx)
	if err != nil {
		return AuthInfo{}, err
	}
	return AuthInfo{Enabled: resp.Enabled, Revision: resp.AuthRevision}, nil
}

// Users lists auth users with their granted roles.
func (c *Client) Users(ctx context.Context) ([]User, error) {
	resp, err := c.c.UserList(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]User, 0, len(resp.Users))
	for _, name := range resp.Users {
		u := User{Name: name}
		if ug, err := c.c.UserGet(ctx, name); err == nil {
			u.Roles = ug.Roles
		}
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Roles lists auth roles with their permissions.
func (c *Client) Roles(ctx context.Context) ([]Role, error) {
	resp, err := c.c.RoleList(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Role, 0, len(resp.Roles))
	for _, name := range resp.Roles {
		r := Role{Name: name}
		if rg, err := c.c.RoleGet(ctx, name); err == nil {
			for _, p := range rg.Perm {
				r.Perms = append(r.Perms, Perm{
					Mode:     permMode(p.PermType),
					Key:      string(p.Key),
					RangeEnd: string(p.RangeEnd),
				})
			}
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func permMode(t authpb.Permission_Type) string {
	switch t {
	case authpb.READ:
		return "READ"
	case authpb.WRITE:
		return "WRITE"
	case authpb.READWRITE:
		return "READWRITE"
	default:
		return t.String()
	}
}

// Lease describes a lease and the keys attached to it.
type Lease struct {
	ID         int64
	TTL        int64 // remaining seconds
	GrantedTTL int64
	Keys       []string
}

// Leases lists active leases with their TTL and attached keys.
func (c *Client) Leases(ctx context.Context) ([]Lease, error) {
	resp, err := c.c.Leases(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Lease, 0, len(resp.Leases))
	for _, ls := range resp.Leases {
		ttl, err := c.c.TimeToLive(ctx, ls.ID, clientv3.WithAttachedKeys())
		l := Lease{ID: int64(ls.ID)}
		if err == nil {
			l.TTL = ttl.TTL
			l.GrantedTTL = ttl.GrantedTTL
			for _, k := range ttl.Keys {
				l.Keys = append(l.Keys, string(k))
			}
			sort.Strings(l.Keys)
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Revoke deletes a lease and all keys attached to it.
func (c *Client) Revoke(ctx context.Context, id int64) error {
	_, err := c.c.Revoke(ctx, clientv3.LeaseID(id))
	return err
}

// Alarm is a single active cluster alarm (e.g. NOSPACE, CORRUPT).
type Alarm struct {
	MemberID uint64
	Type     string
}

// Alarms returns the active alarms across the cluster.
func (c *Client) Alarms(ctx context.Context) ([]Alarm, error) {
	resp, err := c.c.AlarmList(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Alarm, 0, len(resp.Alarms))
	for _, a := range resp.Alarms {
		out = append(out, Alarm{MemberID: a.MemberID, Type: a.Alarm.String()})
	}
	return out, nil
}

// Defragment reclaims storage fragmentation on every member with a client URL.
// Returns the number of members successfully defragmented.
func (c *Client) Defragment(ctx context.Context) (int, error) {
	ml, err := c.c.MemberList(ctx)
	if err != nil {
		return 0, err
	}
	done := 0
	var firstErr error
	for _, m := range ml.Members {
		if len(m.ClientURLs) == 0 {
			continue
		}
		if _, err := c.c.Defragment(ctx, m.ClientURLs[0]); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		done++
	}
	return done, firstErr
}

// Compact discards history up to the current revision, freeing space. The
// returned revision is the one compacted to.
func (c *Client) Compact(ctx context.Context) (int64, error) {
	resp, err := c.c.Get(ctx, "compact-probe", clientv3.WithCountOnly())
	if err != nil {
		return 0, err
	}
	rev := resp.Header.Revision
	if _, err := c.c.Compact(ctx, rev, clientv3.WithCompactPhysical()); err != nil {
		return 0, err
	}
	return rev, nil
}

// SnapshotSave streams a backup of the keyspace to path.
func (c *Client) SnapshotSave(ctx context.Context, path string) (int64, error) {
	rc, err := c.c.Snapshot(ctx)
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n, err := io.Copy(f, rc)
	if err != nil {
		return 0, err
	}
	return n, nil
}

func toKV(kv *mvccpb.KeyValue) KV {
	return KV{
		Key:            string(kv.Key),
		Value:          kv.Value,
		CreateRevision: kv.CreateRevision,
		ModRevision:    kv.ModRevision,
		Version:        kv.Version,
		Lease:          kv.Lease,
	}
}
