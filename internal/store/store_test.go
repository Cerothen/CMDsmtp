package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func openCore(t *testing.T, path string) *DB {
	t.Helper()
	d, err := Open(t.Context(), path, "core")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestReopenAndRefuseNewer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a folder", CoreFile)
	if _, err := Open(t.Context(), path, "core"); err == nil {
		t.Fatal("opened in a missing folder")
	}
	path = filepath.Join(t.TempDir(), CoreFile)
	d := openCore(t, path)
	if err := d.SetSetting(t.Context(), "x", map[string]int{"a": 1}); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	d = openCore(t, path)
	var v map[string]int
	if err := d.Setting(t.Context(), "x", &v); err != nil || v["a"] != 1 {
		t.Fatal(v, err)
	}
	if _, err := d.R.Exec("DELETE FROM settings"); err == nil {
		t.Fatal("a reading connection wrote")
	}
	if _, err := d.W.Exec("PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	d.Close()
	if _, err := Open(t.Context(), path, "core"); err == nil || !strings.Contains(err.Error(), "newer version") {
		t.Fatal("opened a newer database:", err)
	}
}

func TestSnapshot(t *testing.T) {
	dir := t.TempDir()
	d := openCore(t, filepath.Join(dir, CoreFile))
	defer d.Close()
	d.SetMeta(t.Context(), "k", []byte("v"))
	to := filepath.Join(dir, "copy.db")
	if err := SnapshotTo(t.Context(), d.W, to); err != nil {
		t.Fatal(err)
	}
	c := openCore(t, to)
	defer c.Close()
	if v, err := c.Meta(t.Context(), "k"); err != nil || string(v) != "v" {
		t.Fatal(string(v), err)
	}
}

func TestAuditFilters(t *testing.T) {
	d := openCore(t, filepath.Join(t.TempDir(), CoreFile))
	defer d.Close()
	for _, e := range []Entry{
		{Actor: "admin", IP: "10.0.0.1", Action: "session.start", Summary: "Signed in"},
		{Actor: "bob", IP: "10.0.0.2", Action: "session.start", Summary: "100% done", Detail: []byte(`{"a":1}`)},
		{Actor: "admin", IP: "10.0.0.1", Action: "password.change", Summary: "Changed the password"},
	} {
		if err := d.AddAudit(t.Context(), e); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		q     AuditQuery
		total int
		first string
	}{
		{AuditQuery{}, 3, "Changed the password"},
		{AuditQuery{Action: "session.start", Limit: 1}, 2, "100% done"},
		{AuditQuery{Text: "%"}, 1, "100% done"},
		{AuditQuery{Sort: "actor; DROP TABLE audit_log", Asc: true}, 3, "Signed in"},
		{AuditQuery{Sort: "actor", Asc: true, Limit: 1, Offset: 2}, 3, "100% done"},
	} {
		rows, total, err := d.Audit(t.Context(), c.q)
		if err != nil || total != c.total || len(rows) == 0 || rows[0].Summary != c.first {
			t.Errorf("%+v: %v %d %v", c.q, rows, total, err)
		}
	}
}
