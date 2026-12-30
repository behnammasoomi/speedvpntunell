package system

import "testing"

const sampleNetDev = `Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo: 1000000 100 0 0 0 0 0 0 1000000 100 0 0 0 0 0 0
  eth0: 5000 50 0 0 0 0 0 0 3000 30 0 0 0 0 0 0
  ens3: 700 7 0 0 0 0 0 0 900 9 0 0 0 0 0 0
svpabc123: 4000 40 0 0 0 0 0 0 2000 20 0 0 0 0 0 0
  gre0: 999 9 0 0 0 0 0 0 888 8 0 0 0 0 0 0
docker0: 600 6 0 0 0 0 0 0 500 5 0 0 0 0 0 0
 veth12: 300 3 0 0 0 0 0 0 200 2 0 0 0 0 0 0
`

func TestParseNetDevExcludesTunnelAndVirtualInterfaces(t *testing.T) {
	rx, tx, ok := parseNetDev(sampleNetDev)
	if !ok {
		t.Fatal("parseNetDev returned ok=false for valid input")
	}
	if rx != 5700 || tx != 3900 {
		t.Fatalf("parseNetDev = rx %d tx %d, want rx 5700 tx 3900", rx, tx)
	}
}

func TestParseNetDevMalformed(t *testing.T) {
	if _, _, ok := parseNetDev("garbage\nno colon here\n"); ok {
		t.Fatal("parseNetDev accepted invalid input")
	}
	// Short lines inside /proc/net/dev format are ignored.
	if _, _, ok := parseNetDev("eth0: 1 2 3\n"); ok {
		t.Fatal("parseNetDev accepted a short interface line")
	}
}
