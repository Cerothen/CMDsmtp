// Package neighbor looks up the MAC address of a device in the same network segment, in the table that the
// system keeps for its own traffic. Devices behind a router have none here.
package neighbor

import (
	"bytes"
	"net"
	"net/netip"
	"sync"
	"time"
)

// Table keeps what the system said for a few seconds, so that many connections cost little.
type Table struct {
	mu   sync.Mutex
	at   time.Time
	list map[netip.Addr]string
	read func() (map[netip.Addr]string, error)
}

const fresh = 5 * time.Second

func New() *Table { return &Table{read: read} }

// Fake is a table for tests.
func Fake(list map[netip.Addr]string) *Table {
	return &Table{read: func() (map[netip.Addr]string, error) { return list, nil }}
}

// MAC returns "" if nothing is known about the address.
func (t *Table) MAC(ip netip.Addr) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if time.Since(t.at) > fresh {
		list, err := t.read()
		if err != nil {
			list = nil // recognizing somebody by the MAC address is an extra; without it the address counts
		}
		t.list, t.at = list, time.Now()
	}
	return t.list[ip.Unmap().WithZone("")]
}

func usable(mac []byte) bool {
	return len(mac) == 6 && mac[0]&1 == 0 && !bytes.Equal(mac, make([]byte, 6))
}

func text(mac []byte) string { return net.HardwareAddr(mac).String() }
