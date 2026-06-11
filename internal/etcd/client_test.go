package etcd

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ianaya89/etcdtl-tui/internal/config"
	clientv3 "go.etcd.io/etcd/client/v3"
)

func testClient(t *testing.T) (*Client, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	cfg, err := config.Load([]string{"-endpoints", "127.0.0.1:2379", "-dial-timeout", "3s"})
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	c, err := New(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c, ctx
}

func TestLeasesAndRevoke(t *testing.T) {
	c, ctx := testClient(t)

	// Grant a lease and attach a key (raw client, same package).
	gr, err := c.c.Grant(ctx, 300)
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	if _, err := c.c.Put(ctx, "/_lease/k", "v", clientv3.WithLease(gr.ID)); err != nil {
		t.Fatalf("put with lease: %v", err)
	}

	leases, err := c.Leases(ctx)
	if err != nil {
		t.Fatalf("leases: %v", err)
	}
	var found *Lease
	for i := range leases {
		if leases[i].ID == int64(gr.ID) {
			found = &leases[i]
		}
	}
	if found == nil {
		t.Fatalf("granted lease %x not listed", gr.ID)
	}
	if found.GrantedTTL != 300 || len(found.Keys) == 0 {
		t.Errorf("lease detail wrong: %+v", found)
	}

	if err := c.Revoke(ctx, int64(gr.ID)); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	// Key attached to the lease is gone after revoke.
	if kv, _ := c.Get(ctx, "/_lease/k"); kv != nil {
		t.Errorf("key survived lease revoke")
	}
}

func TestAuthListing(t *testing.T) {
	c, ctx := testClient(t)

	// Set up a role with a permission and a user holding that role.
	if _, err := c.c.RoleAdd(ctx, "_etui_role"); err != nil {
		t.Fatalf("role add: %v", err)
	}
	t.Cleanup(func() { c.c.RoleDelete(ctx, "_etui_role") })
	if _, err := c.c.RoleGrantPermission(ctx, "_etui_role", "/cfg/", "/cfg0", clientv3.PermissionType(clientv3.PermReadWrite)); err != nil {
		t.Fatalf("grant perm: %v", err)
	}
	if _, err := c.c.UserAdd(ctx, "_etui_user", "pw"); err != nil {
		t.Fatalf("user add: %v", err)
	}
	t.Cleanup(func() { c.c.UserDelete(ctx, "_etui_user") })
	if _, err := c.c.UserGrantRole(ctx, "_etui_user", "_etui_role"); err != nil {
		t.Fatalf("grant role: %v", err)
	}

	if _, err := c.AuthStatus(ctx); err != nil {
		t.Errorf("auth status: %v", err)
	}

	users, err := c.Users(ctx)
	if err != nil {
		t.Fatalf("users: %v", err)
	}
	var u *User
	for i := range users {
		if users[i].Name == "_etui_user" {
			u = &users[i]
		}
	}
	if u == nil || len(u.Roles) == 0 || u.Roles[0] != "_etui_role" {
		t.Fatalf("user/roles wrong: %+v", u)
	}

	roles, err := c.Roles(ctx)
	if err != nil {
		t.Fatalf("roles: %v", err)
	}
	var r *Role
	for i := range roles {
		if roles[i].Name == "_etui_role" {
			r = &roles[i]
		}
	}
	if r == nil || len(r.Perms) == 0 {
		t.Fatalf("role/perms wrong: %+v", r)
	}
	if r.Perms[0].Mode != "READWRITE" || r.Perms[0].Key != "/cfg/" {
		t.Errorf("perm detail wrong: %+v", r.Perms[0])
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	c, ctx := testClient(t)
	seed := map[string]string{
		"/_io/a":   "alpha",
		"/_io/b":   "bravo",
		"/_io/sub": "charlie",
	}
	for k, v := range seed {
		if err := c.Put(ctx, k, v); err != nil {
			t.Fatalf("seed put: %v", err)
		}
	}

	path := filepath.Join(t.TempDir(), "dump.json")
	n, err := c.ExportPrefix(ctx, "/_io/", path)
	if err != nil || n != len(seed) {
		t.Fatalf("export: n=%d err=%v", n, err)
	}

	// Wipe, then restore from the dump.
	if _, err := c.DeletePrefix(ctx, "/_io/"); err != nil {
		t.Fatalf("wipe: %v", err)
	}
	m, err := c.ImportFile(ctx, path)
	if err != nil || m != len(seed) {
		t.Fatalf("import: m=%d err=%v", m, err)
	}

	for k, want := range seed {
		got, err := c.Get(ctx, k)
		if err != nil || got == nil || string(got.Value) != want {
			t.Errorf("restored %s: got=%v want=%q err=%v", k, got, want, err)
		}
	}
	c.DeletePrefix(ctx, "/_io/")
}

func TestCompareSwap(t *testing.T) {
	c, ctx := testClient(t)
	const k = "/_cas/k"
	c.DeletePrefix(ctx, "/_cas/")
	t.Cleanup(func() { c.DeletePrefix(ctx, "/_cas/") })

	// Create-if-absent: rev 0 against a missing key commits.
	res, err := c.CompareSwap(ctx, k, "v1", 0)
	if err != nil || !res.Committed {
		t.Fatalf("create CAS: committed=%v err=%v", res.Committed, err)
	}

	// Create-if-absent again must conflict (key now exists).
	res, err = c.CompareSwap(ctx, k, "v2", 0)
	if err != nil {
		t.Fatalf("create-again CAS err: %v", err)
	}
	if res.Committed || !res.Exists || res.CurrentRev == 0 {
		t.Fatalf("expected create conflict, got %+v", res)
	}
	rev := res.CurrentRev

	// Guarded update with the correct rev commits.
	res, err = c.CompareSwap(ctx, k, "v2", rev)
	if err != nil || !res.Committed {
		t.Fatalf("update CAS: committed=%v err=%v", res.Committed, err)
	}
	if got, _ := c.Get(ctx, k); got == nil || string(got.Value) != "v2" {
		t.Fatalf("value not updated: %v", got)
	}

	// Guarded update with a now-stale rev must conflict.
	res, err = c.CompareSwap(ctx, k, "v3", rev)
	if err != nil {
		t.Fatalf("stale CAS err: %v", err)
	}
	if res.Committed {
		t.Fatalf("stale CAS should not commit: %+v", res)
	}
	if got, _ := c.Get(ctx, k); got == nil || string(got.Value) != "v2" {
		t.Errorf("value changed despite conflict: %v", got)
	}
}

func TestMaintenance(t *testing.T) {
	c, ctx := testClient(t)

	if _, err := c.Alarms(ctx); err != nil {
		t.Errorf("alarms: %v", err)
	}

	n, err := c.Defragment(ctx)
	if err != nil {
		t.Errorf("defrag: %v", err)
	}
	if n < 1 {
		t.Errorf("defrag: expected ≥1 member, got %d", n)
	}

	rev, err := c.Compact(ctx)
	if err != nil {
		t.Errorf("compact: %v", err)
	}
	if rev < 1 {
		t.Errorf("compact: bad revision %d", rev)
	}

	path := filepath.Join(t.TempDir(), "snap.db")
	size, err := c.SnapshotSave(ctx, path)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if size < 1 {
		t.Errorf("snapshot: empty (%d bytes)", size)
	}
	if fi, err := os.Stat(path); err != nil || fi.Size() != size {
		t.Errorf("snapshot file mismatch: stat=%v reported=%d", err, size)
	}
}
