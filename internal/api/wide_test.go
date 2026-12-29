package api

import "testing"

func TestWide(t *testing.T) {
	for network, want := range map[string]bool{"0.0.0.0/0": true, "::/0": true, "8.0.0.0/8": true, "10.0.0.0/8": false, "127.0.0.0/8": false, "172.16.0.0/12": false, "192.168.0.0/16": false, "198.51.100.0/24": false, "fd00::/8": false, "2001:db8::/29": true, "2001:db8::/48": false, "192.0.2.1/32": false} {
		if wide(network) != want {
			t.Error(network, !want)
		}
	}
}
