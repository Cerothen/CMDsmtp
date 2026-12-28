package relay

import (
	"bytes"
	"context"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/store"
)

const (
	pending  = "pending"
	approved = "approved"
	denied   = "denied"
	// A port scan must not fill the list.
	maxPending = 200
	maxHeld    = 100
)

// directory finds clients by address and by user name.
type directory struct {
	all     []store.Client
	users   map[string]*store.Client
	certs   map[string]*store.Client // by fingerprint
	macs    map[string]*store.Client
	nets    []clientNet // smallest networks first
	waiting int
}

type clientNet struct {
	prefix netip.Prefix
	client *store.Client
}

func newDirectory(cs []store.Client) directory {
	d := directory{all: cs, users: map[string]*store.Client{}, certs: map[string]*store.Client{}, macs: map[string]*store.Client{}}
	for i := range cs {
		c := &cs[i]
		if c.Username != "" {
			d.users[strings.ToLower(c.Username)] = c
		}
		if c.State == pending {
			d.waiting++
		}
		for _, f := range c.Certificates {
			d.certs[f] = c
		}
		for _, m := range c.MACs {
			d.macs[m] = c
		}
		for _, n := range c.Networks {
			if p, err := netip.ParsePrefix(n); err == nil {
				d.nets = append(d.nets, clientNet{p, c})
			}
		}
	}
	slices.SortStableFunc(d.nets, func(a, b clientNet) int { return b.prefix.Bits() - a.prefix.Bits() })
	return d
}

func (d *directory) byID(id int64) *store.Client {
	for i := range d.all {
		if d.all[i].ID == id {
			return &d.all[i]
		}
	}
	return nil
}

func (d *directory) byIP(ip netip.Addr) *store.Client {
	for _, n := range d.nets {
		if n.prefix.Contains(ip) {
			return n.client
		}
	}
	return nil
}

// byDevice prefers the MAC address, which names one device, to the address, which may be somebody else's by now.
// Both can be forged by somebody in the same network, so neither counts as a sign-in.
func (r *Relay) byDevice(st *state, ip netip.Addr) *store.Client {
	if len(st.clients.macs) > 0 {
		if c := st.clients.macs[r.Neighbors.MAC(ip)]; c != nil {
			return c
		}
	}
	return st.clients.byIP(ip)
}

// byPassword returns the client and the id of the password that fits.
func (d *directory) byPassword(user string, hash []byte) (*store.Client, int64) {
	c := d.users[strings.ToLower(user)]
	if c == nil {
		return nil, 0
	}
	for _, p := range c.Passwords {
		if bytes.Equal(p.Hash, hash) { // hashes of long random values: timing tells nothing useful
			return c, p.ID
		}
	}
	return nil, 0
}

var (
	seenMu sync.Mutex
	seenAt = map[int64]time.Time{}
)

// seen notes when a client was last here, at most once a minute.
func (r *Relay) seen(c *store.Client, password int64) {
	seenMu.Lock()
	old := time.Since(seenAt[c.ID]) > time.Minute
	if old {
		seenAt[c.ID] = time.Now()
	}
	seenMu.Unlock()
	if !old {
		return
	}
	if err := r.Core.SeenClient(context.Background(), c.ID, password); err != nil {
		r.Log.Warn("last contact not saved", "client", c.Name, "error", err)
	}
	r.Changed("clients")
}

// meet adds somebody new to the list, so that a person can decide. It returns nil if the list is full.
func (r *Relay) meet(ctx context.Context, ip netip.Addr) (*store.Client, error) {
	r.reload.Lock()
	defer r.reload.Unlock()
	s := r.state.Load()
	if c := r.byDevice(s, ip); c != nil {
		return c, nil // another connection was faster
	}
	state := pending
	if s.settings.AutoApprove {
		state = approved
	} else if s.clients.waiting >= maxPending {
		return nil, nil
	}
	c := &store.Client{Name: ip.String(), State: state, Networks: []string{netip.PrefixFrom(ip, ip.BitLen()).String()}}
	err := r.Core.SaveClient(ctx, c)
	if t, ok := err.(*store.Taken); ok && t.Field == "name" {
		c.ID, c.Name = 0, ip.String()+" ("+time.Now().Format("2006-01-02 15:04:05")+")"
		err = r.Core.SaveClient(ctx, c)
	}
	if err != nil {
		return nil, err
	}
	r.Log.Info("new client", "ip", ip, "state", state)
	if err := r.load(ctx); err != nil {
		return nil, err
	}
	r.Changed("clients")
	if state == pending {
		r.notify(EventClient, "client", "Somebody new wants to send mail", ip.String()+" waits for your answer under Clients.")
	}
	return c, nil
}

// Decide approves or denies a client and settles its held mail.
func (r *Relay) Decide(ctx context.Context, id int64, ok bool) error {
	state := denied
	if ok {
		state = approved
	}
	if err := r.Core.SetClientState(ctx, id, state); err != nil {
		return err
	}
	return r.Settle(ctx, id, state)
}

// Settle lets held mail go or fails it, after a client's state was saved.
func (r *Relay) Settle(ctx context.Context, id int64, state string) error {
	if err := r.Reload(ctx); err != nil {
		return err
	}
	if state == pending {
		return nil
	}
	to := store.Failed
	if state == approved {
		to = store.Queued
		if c := r.state.Load().clients.byID(id); c != nil && c.Capture {
			to = store.Captured
		}
	}
	if err := r.Mail.Release(ctx, id, to, GiveUp); err != nil {
		return err
	}
	r.queue.wake()
	r.Changed("mail")
	return nil
}
