package vpn

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestQuote(t *testing.T) {
	if got := Quote(`pa"ss \word`); got != `"pa\"ss \\word"` {
		t.Fatalf("Quote = %s", got)
	}
}

func TestIsStateLine(t *testing.T) {
	for line, want := range map[string]bool{
		"1733212345,CONNECTED,SUCCESS,10.0.0.2,1.2.3.4,1194,,": true,
		"END":                  false,
		"SUCCESS: hold flag=0": false,
		">STATE:1,WAIT,,":      false,
	} {
		if isStateLine(line) != want {
			t.Errorf("isStateLine(%q) != %v", line, want)
		}
	}
}

func TestArgs(t *testing.T) {
	a := strings.Join(Args(Options{OpenVPN: "/usr/sbin/openvpn", Dir: "/v", Config: "x.ovpn", Socket: "/s", ClientUser: "me"}), " ")
	for _, want := range []string{
		"/usr/sbin/openvpn --cd /v --config /v/x.ovpn --providers legacy default",
		"--management /s unix", "--management-hold", "--management-query-passwords",
		"--auth-retry interact", "--management-client-user me",
	} {
		if !strings.Contains(a, want) {
			t.Errorf("args %q missing %q", a, want)
		}
	}
}

func TestUsers(t *testing.T) {
	u := Users{Path: filepath.Join(t.TempDir(), "sub", "vpn-users.json")}
	if u.Get("a.ovpn") != "" {
		t.Fatal("empty store should return no user")
	}
	if err := u.Set("a.ovpn", "alice"); err != nil {
		t.Fatal(err)
	}
	if u.Get("a.ovpn") != "alice" {
		t.Fatal("user not remembered")
	}
	if fi, _ := os.Stat(u.Path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", fi.Mode().Perm())
	}
}

func TestDismissed(t *testing.T) {
	dir := t.TempDir()
	done := make(chan Result, 1)
	_, err := Start("x", Options{Elevate: []string{"sh", "-c", "exit 126", "sh"}, OpenVPN: "openvpn",
		Dir: dir, Config: "x.ovpn", Socket: filepath.Join(dir, "s"), LogPath: filepath.Join(dir, "log")},
		Handler{State: func(string, string) {}, NeedAuth: func(bool) {}, NeedKey: func(bool) {}, Done: func(r Result) { done <- r }})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-done:
		if r.Err != ErrDismissed {
			t.Fatalf("got %+v, want ErrDismissed", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no result")
	}
}

// lab is a real OpenVPN server and client in a user + network namespace
// (no root needed): the "elevate" command starts the server there, then
// runs the client as the app would through pkexec.
type lab struct {
	dir     string
	elevate []string
}

func newLab(t *testing.T) lab {
	t.Helper()
	ovpn := "/usr/sbin/openvpn"
	for _, need := range []string{ovpn} {
		if _, err := os.Stat(need); err != nil {
			t.Skip("openvpn not installed")
		}
	}
	for _, tool := range []string{"openssl", "unshare", "ip"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " not installed")
		}
	}
	if err := exec.Command("unshare", "-Urn", "true").Run(); err != nil {
		t.Skip("user namespaces not available")
	}
	d := t.TempDir()
	run := func(args ...string) {
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	write := func(name, body string, mode os.FileMode) {
		if err := os.WriteFile(filepath.Join(d, name), []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	p := func(n string) string { return filepath.Join(d, n) }
	run("openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-keyout", p("ca.key"), "-out", p("ca.crt"), "-days", "2", "-subj", "/CN=labca")
	run("openssl", "req", "-newkey", "rsa:2048", "-nodes", "-keyout", p("srv.key"), "-out", p("srv.csr"), "-subj", "/CN=server")
	write("ext", "basicConstraints=CA:FALSE\nkeyUsage=digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth\n", 0o644)
	run("openssl", "x509", "-req", "-in", p("srv.csr"), "-CA", p("ca.crt"), "-CAkey", p("ca.key"), "-CAcreateserial", "-out", p("srv.crt"), "-days", "2", "-extfile", p("ext"))
	write("check.sh", "#!/bin/sh\nu=$(sed -n 1p \"$1\"); p=$(sed -n 2p \"$1\")\n[ \"$u\" = alice ] && [ \"$p\" = 'pa\"ss \\word' ]\n", 0o755)
	write("server.conf", strings.Join([]string{"mode server", "tls-server", "dev tun", "proto udp4",
		"local 127.0.0.1", "port 21194", "ca ca.crt", "cert srv.crt", "key srv.key", "dh none",
		"verify-client-cert none", "script-security 2", "auth-user-pass-verify " + p("check.sh") + " via-file",
		"username-as-common-name", "topology subnet", "ifconfig 10.99.0.1 255.255.255.0",
		"ifconfig-pool 10.99.0.10 10.99.0.20", "verb 3"}, "\n")+"\n", 0o644)
	write("client.ovpn", "client\ndev tun\nproto udp4\nremote 127.0.0.1 21194\nca ca.crt\nauth-user-pass\nnobind\nverb 3\nconnect-retry 1\n", 0o644)
	script := "ip link set lo up; cd " + d + "; " + ovpn + " --config server.conf >server.log 2>&1 & S=$!; sleep 0.3; \"$@\"; rc=$?; kill $S; exit $rc"
	return lab{dir: d, elevate: []string{"unshare", "-Urn", "sh", "-c", script, "sh"}}
}

func (l lab) options() Options {
	return Options{Elevate: l.elevate, OpenVPN: "/usr/sbin/openvpn", Dir: l.dir, Config: "client.ovpn",
		Socket: filepath.Join(l.dir, "mgmt.sock"), LogPath: filepath.Join(l.dir, "client.log")}
}

type events struct {
	states chan string
	auth   chan bool
	done   chan Result
}

func newEvents() (events, Handler) {
	e := events{make(chan string, 50), make(chan bool, 5), make(chan Result, 1)}
	return e, Handler{
		State:    func(s, _ string) { e.states <- s },
		NeedAuth: func(retry bool) { e.auth <- retry },
		NeedKey:  func(bool) {},
		Done:     func(r Result) { e.done <- r },
	}
}

func (e events) waitState(t *testing.T, want string) {
	t.Helper()
	timeout := time.After(15 * time.Second)
	for {
		select {
		case s := <-e.states:
			if s == want {
				return
			}
		case r := <-e.done:
			t.Fatalf("ended before %s: %+v", want, r)
		case <-timeout:
			t.Fatalf("no %s state", want)
		}
	}
}

func (e events) waitAuth(t *testing.T) bool {
	t.Helper()
	select {
	case retry := <-e.auth:
		return retry
	case r := <-e.done:
		t.Fatalf("ended before auth: %+v", r)
	case <-time.After(15 * time.Second):
		t.Fatal("no auth request")
	}
	return false
}

func (e events) waitDone(t *testing.T) Result {
	t.Helper()
	select {
	case r := <-e.done:
		return r
	case <-time.After(15 * time.Second):
		t.Fatal("not done")
	}
	return Result{}
}

// Wrong password → asked again with retry → right password → CONNECTED →
// Disconnect.
func TestLabLoginRetryConnectDisconnect(t *testing.T) {
	l := newLab(t)
	e, h := newEvents()
	s, err := Start("lab", l.options(), h)
	if err != nil {
		t.Fatal(err)
	}
	if e.waitAuth(t) {
		t.Fatal("first request must not be a retry")
	}
	s.Auth("alice", "wrong")
	if !e.waitAuth(t) {
		t.Fatal("second request must be a retry")
	}
	s.Auth("alice", `pa"ss \word`)
	e.waitState(t, "CONNECTED")
	if !s.Connected() {
		t.Fatal("Connected() false after CONNECTED")
	}
	s.Disconnect()
	r := e.waitDone(t)
	if !r.Stopped || !r.Connected || r.Err != nil {
		t.Fatalf("got %+v, want stopped+connected", r)
	}
}

// The app quits while connected (socket closed, OpenVPN keeps running);
// the next start attaches, sees CONNECTED, and can disconnect.
func TestLabAttach(t *testing.T) {
	l := newLab(t)
	e, h := newEvents()
	s, err := Start("lab", l.options(), h)
	if err != nil {
		t.Fatal(err)
	}
	e.waitAuth(t)
	s.Auth("alice", `pa"ss \word`)
	e.waitState(t, "CONNECTED")
	s.conn.Close() // what quitting the app does

	var a *Session
	for i := 0; ; i++ {
		e2, h2 := newEvents()
		if a, err = Attach(l.options().Socket, h2); err == nil {
			if a.Name != "lab" {
				t.Errorf("attached name %q, want lab", a.Name)
			}
			e2.waitState(t, "CONNECTED")
			a.Disconnect()
			if r := e2.waitDone(t); !r.Stopped {
				t.Fatalf("got %+v, want stopped", r)
			}
			break
		}
		if i > 20 {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	e.waitDone(t) // the first session sees OpenVPN exit too
}

// Cancel while OpenVPN is still starting (pkexec dialog open).
func TestLabCancelEarly(t *testing.T) {
	l := newLab(t)
	e, h := newEvents()
	s, err := Start("lab", l.options(), h)
	if err != nil {
		t.Fatal(err)
	}
	s.Disconnect()
	if r := e.waitDone(t); !r.Stopped || r.Err != nil {
		t.Fatalf("got %+v, want stopped", r)
	}
}
