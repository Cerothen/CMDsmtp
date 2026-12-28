package neighbor

import (
	"net/netip"
	"testing"
)

// The system's table can be read, whatever is in it.
func TestRead(t *testing.T) {
	list, err := read()
	if err != nil {
		t.Fatal(err)
	}
	for ip, mac := range list {
		if len(mac) != 17 || !ip.IsValid() {
			t.Error(ip, mac)
		}
	}
	t.Log(len(list), "devices")
	if mac := New().MAC(netip.MustParseAddr("127.0.0.1")); mac != "" {
		t.Error("this computer is its own neighbour:", mac)
	}
}
