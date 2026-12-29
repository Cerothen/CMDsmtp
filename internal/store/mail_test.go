package store

import (
	"path/filepath"
	"testing"
	"time"
)

func openMail(t *testing.T) *DB {
	t.Helper()
	d, err := Open(t.Context(), filepath.Join(t.TempDir(), MailFile), "mail")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func add(t *testing.T, d *DB, state string, client int64, to ...string) int64 {
	t.Helper()
	m := &Message{ReceivedAt: time.Now().UnixMilli(), Subject: "hello 100%", ClientID: client, Size: 5, HasSecrets: true}
	if err := d.AddMessage(t.Context(), m, []byte("secret"), Way{To: to, State: state, GiveUp: time.Hour}); err != nil {
		t.Fatal(err)
	}
	return m.ID
}

func take(t *testing.T, d *DB) *Job {
	t.Helper()
	ids, err := d.Take(t.Context(), Claim{Provider: 1, Name: "p", Default: true, InUse: []int64{1}, Limit: 10})
	if err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	j, err := d.LoadJob(t.Context(), ids[0])
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func redact([]byte) []byte { return []byte("clean") }

func TestDeliveryStates(t *testing.T) {
	d := openMail(t)
	id := add(t, d, Queued, 0, "a@x", "b@x", "c@x")
	j := take(t, d)
	if len(j.To) != 3 || string(j.Original) != "secret" {
		t.Fatalf("%+v", j)
	}
	if ids, _ := d.Take(t.Context(), Claim{Provider: 1, Name: "p", Default: true, InUse: []int64{1}, Limit: 10}); len(ids) != 0 {
		t.Fatal("taken twice")
	}
	finish := func(want string, wait time.Duration, r map[string]Recipient) {
		t.Helper()
		got, err := d.Finish(t.Context(), j, Result{Provider: "p", Outcome: Deferred, Start: time.Now(), Recipients: r, Wait: wait}, redact)
		if err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	finish(Deferred, 0, map[string]Recipient{"a@x": {Address: "a@x", State: Sent, Reply: "ok"}, "b@x": {Address: "b@x", State: Failed, Reply: "no"}})
	if j = take(t, d); len(j.To) != 1 || j.To[0] != "c@x" {
		t.Fatal(j.To)
	}
	finish(DeadLetter, 2*time.Hour, nil)
	if err := d.Retry(t.Context(), id, 0, time.Hour); err != nil {
		t.Fatal(err)
	}
	// A crash in the middle of an attempt.
	take(t, d)
	if n, err := d.Recover(t.Context()); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if j = take(t, d); len(j.To) != 2 {
		t.Fatal("sent again to somebody who has it:", j.To)
	}
	finish(Sent, 0, map[string]Recipient{"b@x": {Address: "b@x", State: Sent, Reply: ""}, "c@x": {Address: "c@x", State: Sent, Reply: ""}})
	if j, _ = d.LoadJob(t.Context(), j.ID); string(j.Original) != "clean" {
		t.Fatalf("the archive keeps %q", j.Original)
	}
	det, err := d.MailDetail(t.Context(), id)
	if err != nil || len(det.Attempts) != 4 || det.Attempts[1].Outcome != Uncertain || !det.HasBody {
		t.Fatalf("%+v %v", det, err)
	}
	if err := d.Retry(t.Context(), id, 0, time.Hour); err != ErrNotFound {
		t.Fatal("sent mail was sent again", err)
	}
	if rows, n, err := d.Mail(t.Context(), MailQuery{Text: "c@X", States: []string{Sent}, Limit: 5}); n != 1 || len(rows) != 1 || err != nil {
		t.Fatal(rows, n, err)
	}
}

func TestHeldAndPruned(t *testing.T) {
	d := openMail(t)
	add(t, d, Held, 7, "a@x")
	add(t, d, Held, 8, "a@x")
	if n, err := d.HeldBy(t.Context(), 7); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if err := d.Release(t.Context(), 7, Queued, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := d.Release(t.Context(), 8, Failed, time.Hour); err != nil {
		t.Fatal(err)
	}
	c, err := d.Counts(t.Context(), 0)
	if err != nil || c[Queued] != 1 || c[Failed] != 1 || c[Held] != 0 {
		t.Fatal(c, err)
	}
	later := time.Now().Add(time.Hour).UnixMilli()
	if _, err := d.Prune(t.Context(), later, later, 1<<40); err != nil {
		t.Fatal(err)
	}
	if rows, n, _ := d.Mail(t.Context(), MailQuery{Limit: 10}); n != 1 || rows[0].State != Queued {
		t.Fatal("pruning took waiting mail", rows)
	}
	if err := d.Stop(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	if n, err := d.Prune(t.Context(), later, 0, 1<<40); n != 1 || err != nil {
		t.Fatal("body kept", n, err)
	}
}

func TestHeldExpires(t *testing.T) {
	d := openMail(t)
	add(t, d, Held, 7, "a@x", "b@x")
	add(t, d, Queued, 7, "a@x")
	if err := d.ExpireHeld(t.Context(), time.Now().Add(-time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if c, err := d.Counts(t.Context(), 0); err != nil || c[Held] != 1 {
		t.Fatal("too early", c, err)
	}
	if err := d.ExpireHeld(t.Context(), time.Now().Add(time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if c, err := d.Counts(t.Context(), 0); err != nil || c[Held] != 0 || c[Failed] != 1 || c[Queued] != 1 {
		t.Fatal(c, err)
	}
}

func TestLock(t *testing.T) {
	dir := t.TempDir()
	unlock, err := Lock(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(t.Context(), dir); err == nil {
		t.Fatal("locked twice")
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	unlock, err = Lock(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
}

func TestRelaySettings(t *testing.T) {
	d := openCore(t, filepath.Join(t.TempDir(), CoreFile))
	defer d.Close()
	ctx := t.Context()
	seal := func(id int64) []byte { return []byte{byte(id)} }
	a := &Provider{Name: "a", Enabled: true, Host: "h", Port: 25, TLSMode: "none", Kind: "smtp", Auth: "password", Username: "u", MaxConnections: 1}
	b := &Provider{Name: "b", Enabled: true, Default: true, Host: "h", Port: 25, TLSMode: "none", Kind: "smtp", Auth: "none", MaxConnections: 1}
	if err := d.SaveProvider(ctx, a, ProviderSecrets{Password: seal}); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveProvider(ctx, b, ProviderSecrets{}); err != nil {
		t.Fatal(err)
	}
	ps, _ := d.Providers(ctx)
	if ps[0].Default || !ps[1].Default || string(ps[0].PasswordSealed) != "\x01" {
		t.Fatalf("%+v", ps)
	}
	if err := d.SaveProvider(ctx, &Provider{Name: "A", Host: "h", TLSMode: "none", Kind: "smtp", Auth: "none"}, ProviderSecrets{}); err == nil || err.(*Taken).Field != "name" {
		t.Fatal(err)
	}
	if err := d.DeleteProvider(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if ps, _ = d.Providers(ctx); !ps[0].Default {
		t.Fatal("no default left")
	}
	c := &Client{Name: "printer", State: "approved", Networks: []string{"10.0.0.1/32"}}
	if err := d.SaveClient(ctx, c); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveClient(ctx, &Client{Name: "other", State: "approved", Networks: []string{"10.0.0.1/32"}}); err == nil || err.(*Taken).Field != "networks" {
		t.Fatal(err)
	}
	c.Version = 1
	if err := d.SaveClient(ctx, c); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveClient(ctx, c); err != ErrChanged {
		t.Fatal("overwrote somebody else's change:", err)
	}
}
