package tunnel

import (
	"net"
	"testing"
)

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("listen for free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestChooseDirectDownloadPort(t *testing.T) {
	// A free requested port is kept as-is.
	free := freePort(t)
	if got, ok := ChooseDirectDownloadPort(free, nil); !ok || got != free {
		t.Fatalf("free requested port not kept: got=%d ok=%v want=%d", got, ok, free)
	}
	// A requested port excluded for another tunnel is replaced.
	if got, ok := ChooseDirectDownloadPort(free, map[int]bool{free: true}); !ok || got == free || !PortIsFree(got) {
		t.Fatalf("excluded requested port not replaced: got=%d ok=%v", got, ok)
	}
	// An occupied port is replaced with a free fallback.
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("occupy port: %v", err)
	}
	defer ln.Close()
	busy := ln.Addr().(*net.TCPAddr).Port
	got, ok := ChooseDirectDownloadPort(busy, nil)
	if !ok || got == busy || got < 1 || got > 65535 {
		t.Fatalf("busy requested port not replaced: got=%d ok=%v busy=%d", got, ok, busy)
	}
	if !PortIsFree(got) {
		t.Fatalf("chosen fallback port %d is not free", got)
	}
}
