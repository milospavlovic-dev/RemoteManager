package launch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"remotemanager/internal/profile"
)

// FreeRDPBinary picks the client to use. xfreerdp3 (via XWayland on Wayland)
// has the most mature GFX path, so it is preferred everywhere; wlfreerdp3 and
// sdl-freerdp3 are fallbacks. Returns "" if none is installed.
func FreeRDPBinary(wayland bool) string {
	have := func(n string) bool { _, err := exec.LookPath(n); return err == nil }
	switch {
	case have("xfreerdp3"):
		return "xfreerdp3"
	case wayland && have("wlfreerdp3"):
		return "wlfreerdp3"
	case have("sdl-freerdp3"):
		return "sdl-freerdp3"
	}
	return ""
}

// RDPArgs builds the FreeRDP arguments, one per element. They are sent via
// /args-from:stdin, one per line, so the password never appears in argv.
//
// Window vs fullscreen is chosen up front (p.Fullscreen). Switching at
// runtime is disabled (-toggle-fullscreen): with xfreerdp3 3.15 on GNOME/X11
// with two monitors, Ctrl+Alt+Enter always jumps to the left monitor and
// often gets stuck in fullscreen with the floatbar gone (reproduced against a
// local freerdp-shadow server). Starting with /f /monitors:N is reliable.
//
// monitor is the FreeRDP monitor index for fullscreen (-1: FreeRDP decides).
func RDPArgs(p profile.Profile, password, shareDir string, monitor int) ([]string, error) {
	if strings.Contains(shareDir, ",") {
		// FreeRDP splits /drive:NAME,PATH on commas.
		return nil, errors.New("Shared folder path cannot contain a comma")
	}
	host := p.Host
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]" // IPv6: /v:[addr]:port
	}
	args := []string{
		"/v:" + host + ":" + strconv.Itoa(p.Port),
		"/u:" + p.User,
	}
	if p.Domain != "" {
		args = append(args, "/d:"+p.Domain)
	}
	args = append(args,
		"/p:"+password,
		"/cert:ignore", "/sound:sys:pulse", "/gfx",
		"/drive:share,"+shareDir, "+clipboard", "/network:lan",
		"/cache:glyph:on", "/dynamic-resolution", "/prevent-session-lock",
		"+auto-reconnect",
		"-toggle-fullscreen",
	)
	if p.Fullscreen {
		// show:always, not show:fullscreen: the floatbar's own "restore"
		// button hits the same FreeRDP bug (session jumps to the left
		// monitor and stays fullscreen); with show:fullscreen the bar would
		// then vanish. Minimize and close on the bar work reliably.
		args = append(args, "/f", "/floatbar:sticky:off,default:visible,show:always")
		if monitor >= 0 {
			args = append(args, "/monitors:"+strconv.Itoa(monitor))
		}
	}
	for _, a := range args {
		if strings.ContainsAny(a, "\r\n") {
			return nil, errors.New("Fields and password cannot contain line breaks")
		}
	}
	return args, nil
}

// Monitor is one entry of `xfreerdp3 /list:monitor`.
type Monitor struct {
	ID, X, Y, W, H int
}

var monitorLine = regexp.MustCompile(`\[(\d+)\]\s+(\d+)x(\d+)\s+([+-]\d+)([+-]\d+)`)

// ParseMonitors parses `/list:monitor` output, e.g. "* [0] 1920x1200 +1920+0".
func ParseMonitors(out string) []Monitor {
	var ms []Monitor
	for _, m := range monitorLine.FindAllStringSubmatch(out, -1) {
		n := make([]int, 5)
		for i := range n {
			n[i], _ = strconv.Atoi(strings.TrimPrefix(m[i+1], "+"))
		}
		ms = append(ms, Monitor{ID: n[0], W: n[1], H: n[2], X: n[3], Y: n[4]})
	}
	return ms
}

// MonitorAt returns the ID of the monitor containing point (x, y), or -1.
func MonitorAt(ms []Monitor, x, y int) int {
	for _, m := range ms {
		if x >= m.X && x < m.X+m.W && y >= m.Y && y < m.Y+m.H {
			return m.ID
		}
	}
	return -1
}

// FreeRDPMonitorAt asks FreeRDP how it numbers the monitors and returns the
// one containing (x, y), or -1 if it cannot tell.
func FreeRDPMonitorAt(bin string, x, y int) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, bin, "/list:monitor").CombinedOutput()
	return MonitorAt(ParseMonitors(string(out)), x, y)
}

// Outcome of a finished RDP session.
type Outcome int

const (
	Ended      Outcome = iota // normal end: closed, logged off, disconnected
	AuthFailed                // wrong credentials, locked or expired account
	Lost                      // anything else: network drop, server error…
	Cancelled                 // stopped by us (Cancel while connecting)
)

// FreeRDP 3 client exit codes (client/common: *_EXIT_*). 147 verified
// locally (CONNECT_TRANSPORT_FAILED); the rest follow the same table.
var (
	normalExit = map[int]bool{
		0:  true, // success / window closed
		1:  true, // disconnected (by admin / RPC)
		2:  true, // logged off
		5:  true, // session replaced by another logon
		11: true, // user chose Disconnect in Windows
		12: true, // logoff by user
	}
	authExit = map[int]bool{
		132: true, // AUTH_FAILURE
		134: true, // LOGON_FAILURE
		135: true, // ACCOUNT_LOCKED_OUT
		148: true, // CONNECT_PASSWORD_EXPIRED
	}
	authLog = regexp.MustCompile(`(?i)authentication failure|logon failure|ERRCONNECT_LOGON_FAILURE|ERRCONNECT_AUTHENTICATION_FAILED|ERRCONNECT_ACCOUNT_LOCKED_OUT|PASSWORD_EXPIRED`)
	errLine = regexp.MustCompile(`ERRCONNECT_[A-Z_]+|ERRINFO_[A-Z_]+`)
)

// Classify maps an exit code and the session log to an Outcome.
func Classify(code int, log string) Outcome {
	if authExit[code] || (code != 0 && authLog.MatchString(log)) {
		return AuthFailed
	}
	if normalExit[code] {
		return Ended
	}
	return Lost
}

// Result describes a finished RDP session.
type Result struct {
	Outcome   Outcome
	ExitCode  int
	Reason    string // last ERRCONNECT_/ERRINFO_ token in the log, if any
	Connected bool   // the session got past login (see connectedMarker)
}

// reasonText explains the FreeRDP reasons users actually hit.
var reasonText = map[string]string{
	"ERRCONNECT_CONNECT_TRANSPORT_FAILED":     "The server refused the connection. Check the address and port.",
	"ERRCONNECT_CONNECT_FAILED":               "The server did not answer. Check the address, and whether the VPN is connected.",
	"ERRCONNECT_DNS_NAME_NOT_FOUND":           "The server name was not found. Check the address, and whether the VPN is connected.",
	"ERRCONNECT_TLS_CONNECT_FAILED":           "The secure connection to the server failed.",
	"ERRCONNECT_SECURITY_NEGO_CONNECT_FAILED": "The server and client could not agree on security settings.",
	"ERRCONNECT_LOGON_FAILURE":                "Wrong user name or password.",
	"ERRCONNECT_AUTHENTICATION_FAILED":        "Wrong user name or password.",
	"ERRCONNECT_ACCOUNT_LOCKED_OUT":           "The account is locked.",
	"ERRCONNECT_PASSWORD_EXPIRED":             "The password has expired.",
	"ERRCONNECT_PASSWORD_CERTAINLY_EXPIRED":   "The password has expired.",
	"ERRCONNECT_CONNECT_CANCELLED":            "The RDP window was closed.",
	"ERRINFO_LOGOFF_BY_USER":                  "You signed out of Windows.",
	"ERRINFO_RPC_INITIATED_DISCONNECT_BYUSER": "The session was disconnected from Windows.",
	"ERRINFO_RPC_INITIATED_DISCONNECT":        "An administrator disconnected the session.",
	"ERRINFO_DISCONNECTED_BY_OTHERCONNECTION": "Someone else signed in to this session.",
	"ERRINFO_IDLE_TIMEOUT":                    "The session timed out (idle).",
	"ERRINFO_LOGON_TIMEOUT":                   "The session timed out (logon time limit).",
}

// Describe returns a human explanation of how the session ended, followed
// by the FreeRDP reason and exit code for reference.
func Describe(r Result) string {
	code := fmt.Sprintf("exit code %d", r.ExitCode)
	if r.Reason != "" {
		code = r.Reason + ", " + code
	}
	if text := reasonText[r.Reason]; text != "" {
		return text + "\n(" + code + ")"
	}
	return "(" + code + ")"
}

// connectedMarker is logged by FreeRDP's gdi_init in post_connect: login and
// capability exchange are done and the remote screen is about to show. Same
// line for xfreerdp3, wlfreerdp3 and sdl-freerdp3 (checked locally against
// freerdp-shadow).
var connectedMarker = []byte("Local framebuffer format")

// tailBuffer keeps the last max bytes written to it. It trims only when the
// buffer reaches twice max, so a full buffer costs one copy per max bytes
// written instead of one per write. If watch is set, onMatch runs once
// (synchronously, outside the lock) when it first appears.
type tailBuffer struct {
	mu      sync.Mutex
	max     int
	buf     []byte
	watch   []byte
	onMatch func()
	matched bool
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	t.buf = append(t.buf, p...)
	fire := false
	if t.watch != nil && !t.matched {
		// Look at the new bytes plus enough of the old to catch a match
		// split across two writes.
		from := max(0, len(t.buf)-len(p)-len(t.watch))
		if bytes.Contains(t.buf[from:], t.watch) {
			t.matched, fire = true, true
		}
	}
	if len(t.buf) >= 2*t.max {
		t.buf = append(make([]byte, 0, 2*t.max), t.buf[len(t.buf)-t.max:]...)
	}
	t.mu.Unlock()
	if fire && t.onMatch != nil {
		t.onMatch()
	}
	return len(p), nil
}

func (t *tailBuffer) sawMatch() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.matched
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf[max(0, len(t.buf)-t.max):])
}

// rdpCommand runs bin with its arguments on stdin. FreeRDP logs through C
// stdio, which a pipe makes fully buffered: the connected marker then only
// arrives when 4 KB pile up or FreeRDP exits (measured: never within 10 s
// of a running session). stdbuf -oL makes it line-buffered (marker after
// 0.1 s); stdbuf execs FreeRDP, so signals still reach it directly.
func rdpCommand(ctx context.Context, bin string) *exec.Cmd {
	if stdbuf, err := exec.LookPath("stdbuf"); err == nil {
		return exec.CommandContext(ctx, stdbuf, "-oL", "-eL", bin, "/args-from:stdin")
	}
	return exec.CommandContext(ctx, bin, "/args-from:stdin")
}

// RDPOptions are the optional parts of RunRDP.
type RDPOptions struct {
	LogPath     string // save the end of the session log here (0600, password masked)
	OnConnected func() // called once, from FreeRDP's output goroutine, when the session is up
}

// RunRDP runs FreeRDP and blocks until the session ends. Cancelling ctx
// stops FreeRDP (SIGTERM, then SIGKILL after 5 s) and yields Cancelled.
func RunRDP(ctx context.Context, bin string, args []string, opt RDPOptions) (Result, error) {
	cmd := rdpCommand(ctx, bin)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	cmd.Stdin = strings.NewReader(strings.Join(args, "\n") + "\n")
	cmd.Env = append(os.Environ(), "WLOG_LEVEL=INFO")
	log := &tailBuffer{max: 1 << 20, watch: connectedMarker, onMatch: opt.OnConnected}
	cmd.Stdout, cmd.Stderr = log, log
	if opt.LogPath != "" {
		defer saveLog(opt.LogPath, log.String, args)
	}

	err := cmd.Run()
	if ctx.Err() != nil {
		return Result{Outcome: Cancelled, Connected: log.sawMatch()}, nil
	}
	code := 0
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		code = exitErr.ExitCode()
	case err != nil:
		return Result{}, err // could not start at all
	}
	out := log.String()
	reason := ""
	if m := errLine.FindAllString(out, -1); len(m) > 0 {
		reason = m[len(m)-1]
	}
	return Result{Outcome: Classify(code, out), ExitCode: code, Reason: reason, Connected: log.sawMatch()}, nil
}

// saveLog writes the session log with every password occurrence masked.
// FreeRDP doesn't log the password at these levels; this is a safety net.
func saveLog(path string, text func() string, args []string) {
	out := text()
	for _, a := range args {
		if pw, ok := strings.CutPrefix(a, "/p:"); ok && pw != "" {
			out = strings.ReplaceAll(out, pw, "***")
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	os.WriteFile(path, []byte(out), 0o600)
	os.Chmod(path, 0o600) // WriteFile keeps the mode of an existing file
}
