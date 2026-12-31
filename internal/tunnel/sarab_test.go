package tunnel

import (
	"context"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"speedvpntunell/internal/model"
)

func startEchoServer(t *testing.T) (int, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	done := make(chan struct{})
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func(c net.Conn) {
				defer wg.Done()
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()
	cleanup := func() {
		close(done)
		_ = ln.Close()
		wg.Wait()
	}
	return ln.Addr().(*net.TCPAddr).Port, cleanup
}

func sarabTunnel(publicPort, targetPort, servicePort int, paths string) model.Tunnel {
	return model.Tunnel{
		ID:           "tun_sarab_real",
		Name:         "Sarab Test",
		Engine:       string(model.EngineSarab),
		Protocol:     "tcp",
		Enabled:      true,
		PublicPort:   publicPort,
		TargetPort:   targetPort,
		Secret:       "0123456789abcdef0123456789abcdef",
		TargetHost:   "127.0.0.1",
		HubPublicIP:  "203.0.113.10",
		EngineConfig: map[string]any{"service_port": servicePort, "service_host": "127.0.0.1", "sarab_paths": paths},
	}
}

func TestSarabParsePaths(t *testing.T) {
	paths, err := ParseSarabPaths(" 1.2.3.4:443, 5.6.7.8:8443; 1.2.3.4:443\n[2001:db8::1]:443 ")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 3 || paths[0] != "1.2.3.4:443" || paths[1] != "5.6.7.8:8443" || paths[2] != "[2001:db8::1]:443" {
		t.Fatalf("unexpected paths: %v", paths)
	}
	if _, err := ParseSarabPaths("not-a-path"); err == nil {
		t.Fatal("expected error for missing port")
	}
	if _, err := ParseSarabPaths("1.2.3.4:99999"); err == nil {
		t.Fatal("expected error for invalid port")
	}
	if _, err := ParseSarabPaths("bad host:443"); err == nil {
		t.Fatal("expected error for invalid host")
	}
}

func TestSarabValidate(t *testing.T) {
	e := &SarabEngine{}
	valid := sarabTunnel(2022, 2023, 22, "198.51.100.20:2023, 198.51.100.21:2023")
	if err := e.Validate(valid); err != nil {
		t.Fatalf("valid sarab rejected: %v", err)
	}
	cases := []struct {
		name string
		mut  func(*model.Tunnel)
	}{
		{"udp", func(x *model.Tunnel) { x.Protocol = "udp" }},
		{"bad public", func(x *model.Tunnel) { x.PublicPort = 0 }},
		{"bad target", func(x *model.Tunnel) { x.TargetPort = 70000 }},
		{"missing service port", func(x *model.Tunnel) { delete(x.EngineConfig, "service_port") }},
		{"same service and target", func(x *model.Tunnel) { x.EngineConfig["service_port"] = x.TargetPort }},
		{"bad service host", func(x *model.Tunnel) { x.EngineConfig["service_host"] = "bad host!" }},
		{"bad paths", func(x *model.Tunnel) { x.EngineConfig["sarab_paths"] = "nope" }},
	}
	for _, tc := range cases {
		tun := valid
		cfg := map[string]any{}
		for k, v := range valid.EngineConfig {
			cfg[k] = v
		}
		tun.EngineConfig = cfg
		tc.mut(&tun)
		if err := e.Validate(tun); err == nil {
			t.Errorf("%s: expected validation error", tc.name)
		}
	}
}

func TestSarabRelayEndToEndAndAuth(t *testing.T) {
	echoPort, stopEcho := startEchoServer(t)
	defer stopEcho()
	nodePort := freePort(t)
	hubPort := freePort(t)
	tun := sarabTunnel(hubPort, nodePort, echoPort, "127.0.0.1:"+strconv.Itoa(nodePort))

	hubEnv := Env{DataDir: t.TempDir(), Role: model.RoleHub, Relays: NewRelayManager(false), DryRun: false, Now: time.Now}
	nodeEnv := Env{DataDir: t.TempDir(), Role: model.RoleNode, Relays: NewRelayManager(false), DryRun: false, Now: time.Now}
	hubEnv.Settings.PublicIP = "203.0.113.10"
	e := &SarabEngine{}
	ctx := context.Background()
	in := ApplyInput{Tunnel: tun, HubPublicIP: "203.0.113.10", NodePublicIP: "198.51.100.20"}

	msg, err := e.Apply(ctx, nodeEnv, in)
	if err != nil {
		t.Fatalf("node apply: %v", err)
	}
	if !strings.Contains(msg, "127.0.0.1:"+strconv.Itoa(echoPort)) {
		t.Fatalf("unexpected node apply message: %s", msg)
	}
	if _, err := e.Apply(ctx, hubEnv, in); err != nil {
		t.Fatalf("hub apply: %v", err)
	}
	defer e.Stop(ctx, nodeEnv, in)
	defer e.Stop(ctx, hubEnv, in)

	// Status should report running on both sides.
	nodeSt, err := e.Status(ctx, nodeEnv, in)
	if err != nil || !nodeSt.Active || nodeSt.State != model.StatusRunning {
		t.Fatalf("node status: %+v err=%v", nodeSt, err)
	}
	hubSt, err := e.Status(ctx, hubEnv, in)
	if err != nil || !hubSt.Active || hubSt.State != model.StatusRunning {
		t.Fatalf("hub status: %+v err=%v", hubSt, err)
	}

	// A user connection through the hub must be relayed to the upstream service.
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(hubPort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial hub: %v", err)
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte("hello-sarab")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len("hello-sarab"))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("read echo: %v", err)
	}
	if string(buf) != "hello-sarab" {
		t.Fatalf("unexpected echo %q", buf)
	}
	_ = conn.Close()

	// An unauthenticated client talking directly to the node listener must be
	// rejected and must not reach the upstream service.
	raw, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(nodePort), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = raw.SetDeadline(time.Now().Add(3 * time.Second))
	_, _ = raw.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n"))
	resp := make([]byte, 16)
	n, _ := raw.Read(resp)
	if n != 0 {
		t.Fatalf("unauthenticated node connection got response %q", resp[:n])
	}
	_ = raw.Close()

	// Wrong secret must fail the handshake.
	if _, err := sarabDialNode(ctx, "127.0.0.1:"+strconv.Itoa(nodePort), "wrong-secret"); err == nil {
		t.Fatal("expected handshake failure with wrong secret")
	}
}

func TestSarabPathPickerRoundRobinAndCooldown(t *testing.T) {
	p := newSarabPathPicker([]string{"a:1", "b:2", "c:3"}, 10*time.Second)
	now := time.Unix(1000, 0)
	p.now = func() time.Time { return now }

	got := p.order()
	if strings.Join(got, ",") != "a:1,b:2,c:3" {
		t.Fatalf("first order: %v", got)
	}
	got = p.order()
	if strings.Join(got, ",") != "b:2,c:3,a:1" {
		t.Fatalf("second order should rotate: %v", got)
	}
	// Mark b:2 failed; next rotation starts at c:3 and pushes b:2 to the end.
	got = p.order()
	if strings.Join(got, ",") != "c:3,a:1,b:2" {
		t.Fatalf("third order should start at rotating index but healthy first: %v", got)
	}

	// While cooling down, b:2 is always last.
	p.markFailure("b:2")
	got = p.order()
	if strings.Join(got, ",") != "a:1,c:3,b:2" {
		t.Fatalf("cooling path should be last: %v", got)
	}
	// After the cooldown it re-enters the normal rotation.
	now = now.Add(11 * time.Second)
	got = p.order()
	if strings.Join(got, ",") != "b:2,c:3,a:1" {
		t.Fatalf("path should return to rotation after cooldown: %v", got)
	}

	// A picked failing path falls back to another path automatically: only one
	// node listener exists (a:1) and b/c are unreachable.
	nodePort := freePort(t)
	echoPort, stopEcho := startEchoServer(t)
	defer stopEcho()
	hubPort := freePort(t)
	tun := sarabTunnel(hubPort, nodePort, echoPort, "127.0.0.1:"+strconv.Itoa(nodePort)+", 127.0.0.1:1")
	hubEnv := Env{DataDir: t.TempDir(), Role: model.RoleHub, Relays: NewRelayManager(false), DryRun: false, Now: time.Now}
	nodeEnv := Env{DataDir: t.TempDir(), Role: model.RoleNode, Relays: NewRelayManager(false), DryRun: false, Now: time.Now}
	e := &SarabEngine{}
	ctx := context.Background()
	in := ApplyInput{Tunnel: tun, HubPublicIP: "203.0.113.10", NodePublicIP: "198.51.100.20"}
	if _, err := e.Apply(ctx, nodeEnv, in); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(ctx, hubEnv, in); err != nil {
		t.Fatal(err)
	}
	defer e.Stop(ctx, hubEnv, in)
	defer e.Stop(ctx, nodeEnv, in)
	for i := 0; i < 4; i++ {
		conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(hubPort), 3*time.Second)
		if err != nil {
			t.Fatalf("conn %d dial: %v", i, err)
		}
		_ = conn.SetDeadline(time.Now().Add(6 * time.Second))
		msg := "fallback-" + strconv.Itoa(i)
		if _, err := conn.Write([]byte(msg)); err != nil {
			_ = conn.Close()
			t.Fatalf("conn %d write: %v", i, err)
		}
		buf := make([]byte, len(msg))
		if _, err := io.ReadFull(conn, buf); err != nil {
			_ = conn.Close()
			t.Fatalf("conn %d read (path fallback failed): %v", i, err)
		}
		if string(buf) != msg {
			t.Fatalf("conn %d echo mismatch: %q", i, buf)
		}
		_ = conn.Close()
	}
}

func TestSarabDryRunApplyStatusStop(t *testing.T) {
	ctx := context.Background()
	for _, role := range []string{model.RoleHub, model.RoleNode} {
		env := dryEnv(t, role)
		env.Settings.PublicIP = "203.0.113.10"
		e := &SarabEngine{}
		tun := sarabTunnel(2022, 2023, 22, "198.51.100.20:2023")
		in := ApplyInput{Tunnel: tun, HubPublicIP: "203.0.113.10", NodePublicIP: "198.51.100.20"}
		if _, err := e.Apply(ctx, env, in); err != nil {
			t.Fatalf("%s dry apply: %v", role, err)
		}
		st, err := e.Status(ctx, env, in)
		if err != nil || !st.Active || st.State != model.StatusRunning {
			t.Fatalf("%s dry status: %+v err=%v", role, st, err)
		}
		if err := e.Stop(ctx, env, in); err != nil {
			t.Fatalf("%s stop: %v", role, err)
		}
		st, _ = e.Status(ctx, env, in)
		if st.Active || st.State != model.StatusStopped {
			t.Fatalf("%s should be stopped: %+v", role, st)
		}
	}
}

func TestSarabDefaultPathUsesNodePublicIP(t *testing.T) {
	env := dryEnv(t, model.RoleHub)
	tun := sarabTunnel(2022, 2023, 22, "")
	e := &SarabEngine{}
	in := ApplyInput{Tunnel: tun, HubPublicIP: "203.0.113.10", NodePublicIP: "198.51.100.20"}
	msg, err := e.Apply(context.Background(), env, in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "198.51.100.20:2023") {
		t.Fatalf("default path should target node public ip: %s", msg)
	}
}
