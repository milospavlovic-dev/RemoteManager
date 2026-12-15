package launch

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"remotemanager/internal/profile"
)

func TestQuoteRoundTripsThroughBash(t *testing.T) {
	inputs := []string{"plain", "with space", `it's`, `$(rm -rf /)`, "`x`", `a"b\c`, ""}
	for _, in := range inputs {
		out, err := exec.Command("bash", "-c", "printf %s "+Quote(in)).Output()
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != in {
			t.Errorf("Quote(%q) -> bash gave %q", in, out)
		}
	}
}

func TestSSHScript(t *testing.T) {
	p := profile.Profile{Type: profile.SSH, Name: "x", Host: "-oProxyCommand=evil", Port: 2222, User: "ro'ot"}
	s := SSHScript(p)
	want := `'ssh' '-p' '2222' '--' 'ro'\''ot@-oProxyCommand=evil'`
	if !strings.HasPrefix(s, want+"\n") {
		t.Fatalf("got %q", s)
	}
}

func TestSSHScriptWithKeyFile(t *testing.T) {
	p := profile.Profile{Type: profile.SSH, Host: "h", Port: 22, User: "u", KeyFile: "/home/u/.ssh/my key"}
	want := `'ssh' '-p' '22' '-i' '/home/u/.ssh/my key' '-o' 'IdentitiesOnly=yes' '--' 'u@h'`
	if s := SSHScript(p); !strings.HasPrefix(s, want+"\n") {
		t.Fatalf("got %q", s)
	}
}

func TestCheckKeyFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("key"), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil { // WriteFile honours umask
			t.Fatal(err)
		}
		return p
	}
	if err := CheckKeyFile(write("ok", 0o600)); err != nil {
		t.Errorf("0600: %v", err)
	}
	if err := CheckKeyFile(write("ro", 0o400)); err != nil {
		t.Errorf("0400: %v", err)
	}
	if err := CheckKeyFile(write("open", 0o644)); !errors.Is(err, ErrKeyTooOpen) {
		t.Errorf("0644: want ErrKeyTooOpen, got %v", err)
	}
	if err := CheckKeyFile(write("id.pub", 0o644)); err == nil || errors.Is(err, ErrKeyTooOpen) {
		t.Errorf(".pub: want public-key error, got %v", err)
	}
	if err := CheckKeyFile(filepath.Join(dir, "missing")); err == nil {
		t.Error("missing file: want error")
	}
	if err := CheckKeyFile(dir); err == nil {
		t.Error("directory: want error")
	}
}

func TestVPNConfigs(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"b.ovpn", "a.ovpn", "a.p12", "README.txt"} {
		os.WriteFile(filepath.Join(dir, f), nil, 0o600)
	}
	os.Mkdir(filepath.Join(dir, "sub.ovpn"), 0o700)
	got, err := VPNConfigs(dir)
	if err != nil || !reflect.DeepEqual(got, []string{"a.ovpn", "b.ovpn"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestIsTunnelName(t *testing.T) {
	for name, want := range map[string]bool{
		"tun0": true, "tap12": true, "ppp0": true,
		"tun": false, "tunnel": false, "eth0": false, "tailscale0": false, "wg0": false,
	} {
		if isTunnelName(name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}

func TestRDPArgs(t *testing.T) {
	p := profile.Profile{Type: profile.RDP, Name: "n", Host: "10.0.0.1", Port: 3390, User: "admin"}
	args, err := RDPArgs(p, "p@ss word", "/home/u/RDPShare", -1)
	if err != nil {
		t.Fatal(err)
	}
	if args[0] != "/v:10.0.0.1:3390" || args[1] != "/u:admin" || args[2] != "/p:p@ss word" {
		t.Fatalf("unexpected head: %v", args[:3])
	}
	has := func(args []string, a string) bool {
		for _, x := range args {
			if x == a || (strings.HasSuffix(a, ":") && strings.HasPrefix(x, a)) {
				return true
			}
		}
		return false
	}
	// Windowed: no /f, floatbar or monitor pin, even if a monitor is known.
	args, _ = RDPArgs(p, "x", "/s", 1)
	for _, a := range []string{"/d:", "/f", "/floatbar:", "/monitors:"} {
		if has(args, a) {
			t.Errorf("windowed args must not contain %s: %v", a, args)
		}
	}
	if !has(args, "-toggle-fullscreen") {
		t.Errorf("runtime toggle must be disabled: %v", args)
	}
	// Fullscreen on monitor 1, with domain.
	p.Domain, p.Fullscreen = "corp", true
	args, _ = RDPArgs(p, "x", "/s", 1)
	if args[2] != "/d:corp" {
		t.Fatalf("domain missing: %v", args)
	}
	for _, a := range []string{"/f", "/floatbar:", "/monitors:1", "-toggle-fullscreen"} {
		if !has(args, a) {
			t.Errorf("fullscreen args missing %s: %v", a, args)
		}
	}
	// Unknown monitor: fullscreen without a pin.
	if args, _ = RDPArgs(p, "x", "/s", -1); has(args, "/monitors:") {
		t.Errorf("no pin expected: %v", args)
	}
	if _, err := RDPArgs(p, "a\nb", "/s", -1); err == nil {
		t.Fatal("newline in password must be rejected")
	}
	if args, _ = RDPArgs(p, "x", "/home/u", -1); !has(args, "/drive:share,/home/u") {
		t.Errorf("shared folder missing: %v", args)
	}
	if _, err := RDPArgs(p, "x", "/home/u/a,b", -1); err == nil {
		t.Fatal("comma in shared folder must be rejected")
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		code int
		log  string
		want Outcome
	}{
		{0, "", Ended},
		{2, "", Ended},
		{11, "", Ended},
		{134, "", AuthFailed},
		{147, "ERRCONNECT_LOGON_FAILURE", AuthFailed},
		{131, "Authentication failure, check credentials.", AuthFailed},
		{0, "Authentication failure", Ended}, // clean exit wins over stale log text
		{147, "ERRCONNECT_CONNECT_TRANSPORT_FAILED", Lost},
		{130, "", Lost}, // FreeRDP PROTOCOL error, not SIGINT
	}
	for _, c := range cases {
		if got := Classify(c.code, c.log); got != c.want {
			t.Errorf("Classify(%d, %q) = %v, want %v", c.code, c.log, got, c.want)
		}
	}
}

func TestTailBufferKeepsLastBytesAcrossTrims(t *testing.T) {
	tb := &tailBuffer{max: 10}
	for i := 0; i < 100; i++ {
		tb.Write([]byte{byte('0' + i%10)})
	}
	if got := tb.String(); got != "0123456789" {
		t.Errorf("got %q", got)
	}
	if len(tb.buf) >= 2*tb.max {
		t.Errorf("buffer not trimmed: %d bytes", len(tb.buf))
	}
}

func TestRDPArgsIPv6Host(t *testing.T) {
	for host, want := range map[string]string{
		"fe80::1":   "/v:[fe80::1]:3389",
		"[fe80::1]": "/v:[fe80::1]:3389",
		"srv.local": "/v:srv.local:3389",
	} {
		p := profile.Profile{Type: profile.RDP, Name: "n", Host: host, Port: 3389, User: "u"}
		args, err := RDPArgs(p, "x", "/s", -1)
		if err != nil {
			t.Fatal(err)
		}
		if args[0] != want {
			t.Errorf("%s: got %s, want %s", host, args[0], want)
		}
	}
}

func TestTailBuffer(t *testing.T) {
	tb := &tailBuffer{max: 5}
	tb.Write([]byte("abc"))
	tb.Write([]byte("defg"))
	if tb.String() != "cdefg" {
		t.Fatalf("got %q", tb.String())
	}
}

func TestTerminalCommand(t *testing.T) {
	only := func(names ...string) func(string) (string, error) {
		return func(n string) (string, error) {
			for _, x := range names {
				if x == n {
					return "/usr/bin/" + n, nil
				}
			}
			return "", errors.New("not found")
		}
	}
	noEnv := func(string) string { return "" }

	got := terminalCommand("T", "/run/s.sh", only("kgx", "xterm"), noEnv)
	if !reflect.DeepEqual(got, []string{"kgx", "--title=T", "--", "/run/s.sh"}) {
		t.Fatalf("kgx: %v", got)
	}
	got = terminalCommand("T", "s", only("xdg-terminal-exec", "x-terminal-emulator", "kgx"), noEnv)
	if !reflect.DeepEqual(got, []string{"xdg-terminal-exec", "s"}) {
		t.Fatalf("xdg first: %v", got)
	}
	got = terminalCommand("T", "s", only("alacritty", "x-terminal-emulator", "kgx"), func(string) string { return "alacritty" })
	if !reflect.DeepEqual(got, []string{"alacritty", "-e", "s"}) {
		t.Fatalf("$TERMINAL: %v", got)
	}
	// System default (Debian alternatives) beats our own list.
	got = terminalCommand("T", "s", only("x-terminal-emulator", "kgx"), noEnv)
	if !reflect.DeepEqual(got, []string{"x-terminal-emulator", "-e", "s"}) {
		t.Fatalf("x-terminal-emulator: %v", got)
	}
	if terminalCommand("T", "s", only(), noEnv) != nil {
		t.Fatal("want nil when nothing installed")
	}
}

// RunRDP against a fake FreeRDP binary: checks args arrive on stdin (not
// argv) and the exit code is classified.
func TestRunRDPUsesStdin(t *testing.T) {
	dir := t.TempDir()
	argvFile := filepath.Join(dir, "argv")
	stdinFile := filepath.Join(dir, "stdin")
	fake := filepath.Join(dir, "fakerdp")
	os.WriteFile(fake, []byte("#!/bin/bash\n"+
		"printf '%s\\n' \"$@\" > "+Quote(argvFile)+"\n"+
		"cat > "+Quote(stdinFile)+"\n"+
		"echo \"level=$WLOG_LEVEL\"\n"+
		"echo 'leak check: secret'\n"+
		"echo 'ERRCONNECT_LOGON_FAILURE [0x00020014]' >&2\n"+
		"exit 134\n"), 0o700)

	logPath := filepath.Join(dir, "logs", "last-rdp.log")
	res, err := RunRDP(context.Background(), fake, []string{"/v:h:3389", "/p:secret"}, RDPOptions{LogPath: logPath})
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != AuthFailed || res.ExitCode != 134 || res.Reason != "ERRCONNECT_LOGON_FAILURE" {
		t.Fatalf("res = %+v", res)
	}
	argv, _ := os.ReadFile(argvFile)
	if string(argv) != "/args-from:stdin\n" {
		t.Fatalf("argv leaked: %q", argv)
	}
	stdin, _ := os.ReadFile(stdinFile)
	if string(stdin) != "/v:h:3389\n/p:secret\n" {
		t.Fatalf("stdin = %q", stdin)
	}
	saved, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), "secret") || !strings.Contains(string(saved), "leak check: ***") {
		t.Errorf("password not masked in saved log: %q", saved)
	}
	if !strings.Contains(string(saved), "level=INFO") || !strings.Contains(string(saved), "ERRCONNECT_LOGON_FAILURE") {
		t.Errorf("saved log incomplete: %q", saved)
	}
	if fi, _ := os.Stat(logPath); fi == nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("log mode = %v, want 0600", fi.Mode().Perm())
	}
}

func TestParseMonitorsAndMonitorAt(t *testing.T) {
	// Real `xfreerdp3 /list:monitor` output from a two-monitor X11 setup.
	out := "      * [0] 1920x1200\t+1920+0\n        [1] 1920x1200\t+0+0\n"
	ms := ParseMonitors(out)
	want := []Monitor{{ID: 0, X: 1920, Y: 0, W: 1920, H: 1200}, {ID: 1, X: 0, Y: 0, W: 1920, H: 1200}}
	if !reflect.DeepEqual(ms, want) {
		t.Fatalf("got %+v", ms)
	}
	for _, c := range []struct{ x, y, want int }{
		{960, 600, 1},   // left (HDMI-3)
		{2880, 600, 0},  // right (DP-2, primary)
		{1920, 0, 0},    // boundary belongs to the right monitor
		{5000, 600, -1}, // outside
	} {
		if got := MonitorAt(ms, c.x, c.y); got != c.want {
			t.Errorf("MonitorAt(%d,%d) = %d, want %d", c.x, c.y, got, c.want)
		}
	}
	if ParseMonitors("garbage") != nil {
		t.Error("want nil for unparsable output")
	}
}

// InTerminal end to end with a fake terminal: the script runs (quoting
// intact) and its temp file removes itself.
func TestInTerminalRunsScriptAndCleansUp(t *testing.T) {
	bin, run, out := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "out")
	fake := "#!/bin/sh\nexec \"$1\"\n" // xdg-terminal-exec <path>
	if err := os.WriteFile(filepath.Join(bin, "xdg-terminal-exec"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("XDG_RUNTIME_DIR", run)

	if err := InTerminal("T", "echo "+QuoteArgs("a b", "it's")+" > "+Quote(out)); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, _ := os.ReadFile(out)
		left, _ := os.ReadDir(run)
		if string(b) == "a b it's\n" && len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("out=%q, left in runtime dir: %d files", b, len(left))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestTailBufferMatchSplitAcrossWrites(t *testing.T) {
	n := 0
	tb := &tailBuffer{max: 1 << 10, watch: []byte("Local framebuffer format"), onMatch: func() { n++ }}
	tb.Write([]byte("[INFO] gdi_init_ex: Local frame"))
	tb.Write([]byte("buffer format BGRA32\n"))
	tb.Write([]byte("Local framebuffer format again\n"))
	if n != 1 || !tb.sawMatch() {
		t.Fatalf("onMatch ran %d times, sawMatch=%v; want once", n, tb.sawMatch())
	}
}

// fakeRDP writes a script that prints the connected marker, then sleeps.
func fakeRDP(t *testing.T, afterConnect string) string {
	t.Helper()
	fake := filepath.Join(t.TempDir(), "fakerdp")
	script := "#!/bin/bash\ncat >/dev/null\n" +
		"echo '[INFO][com.freerdp.gdi] - [gdi_init_ex]: Local framebuffer format  PIXEL_FORMAT_BGRA32'\n" +
		afterConnect + "\n"
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return fake
}

func TestRunRDPReportsConnected(t *testing.T) {
	fake := fakeRDP(t, "echo 'ERRINFO_LOGOFF_BY_USER [0x0000000C]'; exit 12")
	called := 0
	res, err := RunRDP(context.Background(), fake, nil, RDPOptions{OnConnected: func() { called++ }})
	if err != nil {
		t.Fatal(err)
	}
	if called != 1 || !res.Connected || res.Outcome == Cancelled || res.Reason != "ERRINFO_LOGOFF_BY_USER" {
		t.Fatalf("called=%d res=%+v", called, res)
	}
}

func TestRunRDPCancel(t *testing.T) {
	fake := fakeRDP(t, "exec sleep 30") // exec: SIGTERM reaches it directly, like FreeRDP
	ctx, cancel := context.WithCancel(context.Background())
	start := time.Now()
	res, err := RunRDP(ctx, fake, nil, RDPOptions{OnConnected: cancel})
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != Cancelled || !res.Connected {
		t.Fatalf("res = %+v, want Cancelled after connect", res)
	}
	if d := time.Since(start); d > 3*time.Second { // SIGTERM, not the 5 s SIGKILL fallback
		t.Fatalf("cancel took %v", d)
	}
}

func TestDescribe(t *testing.T) {
	got := Describe(Result{ExitCode: 141, Reason: "ERRCONNECT_CONNECT_FAILED"})
	if !strings.HasPrefix(got, "The server did not answer.") || !strings.Contains(got, "(ERRCONNECT_CONNECT_FAILED, exit code 141)") {
		t.Errorf("known reason: %q", got)
	}
	if got := Describe(Result{ExitCode: 9}); got != "(exit code 9)" {
		t.Errorf("no reason: %q", got)
	}
}

func TestRDPCommandIsLineBuffered(t *testing.T) {
	if _, err := exec.LookPath("stdbuf"); err != nil {
		t.Skip("stdbuf not installed")
	}
	cmd := rdpCommand(context.Background(), "xfreerdp3")
	got := strings.Join(cmd.Args[1:], " ")
	if filepath.Base(cmd.Args[0]) != "stdbuf" || got != "-oL -eL xfreerdp3 /args-from:stdin" {
		t.Fatalf("args = %q", cmd.Args)
	}
}
