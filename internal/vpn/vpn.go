// Package vpn runs OpenVPN as root (through pkexec) and drives it over
// OpenVPN's management interface, so the GUI asks for the VPN username and
// password, shows the connection state and can disconnect — no terminal.
//
// OpenVPN keeps running when the app quits; the next start re-attaches to
// the same management socket (see Attach).
package vpn

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Handler receives what OpenVPN reports. Calls come from a background
// goroutine; the GUI must hop to its own thread.
type Handler struct {
	// State is an OpenVPN state: CONNECTING, WAIT, AUTH, GET_CONFIG,
	// ASSIGN_IP, ADD_ROUTES, CONNECTED, RECONNECTING, EXITING… detail is
	// the reason (RECONNECTING/EXITING) or the tunnel IP (CONNECTED).
	State func(state, detail string)
	// NeedAuth asks for the VPN username/password; answer with Session.Auth
	// or Session.Disconnect. retry is true after a rejected login.
	NeedAuth func(retry bool)
	// NeedKey asks for the private key (.p12) password; answer with
	// Session.KeyPassword. retry is true after a wrong one.
	NeedKey func(retry bool)
	// Done is called once, when OpenVPN has exited (or could not start).
	Done func(Result)
}

// Result is how a session ended.
type Result struct {
	Stopped   bool  // Disconnect was called
	Connected bool  // the tunnel was up at least once
	Err       error // could not start, or OpenVPN failed (nil after Stopped)
}

// ErrDismissed: the pkexec authorization dialog was cancelled.
var ErrDismissed = errors.New("authorization was cancelled")

// Options for Start.
type Options struct {
	Elevate    []string // command that runs OpenVPN as root, e.g. {"/usr/bin/pkexec"}
	OpenVPN    string   // absolute path to openvpn
	Dir        string   // folder with the .ovpn and its key files
	Config     string   // file name of the .ovpn inside Dir
	Socket     string   // management socket path
	ClientUser string   // only this user may use the socket ("" = no check)
	LogPath    string   // OpenVPN's output (no passwords in it)
}

// Session is one running OpenVPN.
type Session struct {
	Name string

	cmd     *exec.Cmd // nil when attached to an OpenVPN started earlier
	mu      sync.Mutex
	conn    net.Conn
	stopped atomic.Bool
	up      atomic.Bool
}

// Args are OpenVPN's arguments: run from inside Dir (--cd first) so the
// relative pkcs12/ca/tls-auth paths in the config resolve as written;
// credentials come over the management socket, and a rejected login asks
// again (auth-retry interact) instead of exiting.
func Args(o Options) []string {
	a := []string{o.OpenVPN,
		"--cd", o.Dir, "--config", filepath.Join(o.Dir, o.Config),
		"--providers", "legacy", "default",
		"--management", o.Socket, "unix",
		"--management-hold", "--management-query-passwords",
		"--auth-retry", "interact", "--auth-nocache",
	}
	if o.ClientUser != "" {
		a = append(a, "--management-client-user", o.ClientUser)
	}
	return a
}

// Start runs OpenVPN and talks to it in the background.
func Start(name string, o Options, h Handler) (*Session, error) {
	if len(o.Elevate) == 0 {
		return nil, errors.New("no command to run OpenVPN as root")
	}
	_ = os.Remove(o.Socket) // stale socket of an OpenVPN that was killed
	log, err := os.OpenFile(o.LogPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	defer log.Close()
	_ = log.Chmod(0o600) // OpenFile keeps the mode of an existing file
	args := append(append([]string{}, o.Elevate[1:]...), Args(o)...)
	cmd := exec.Command(o.Elevate[0], args...)
	// Output goes straight to the file, not through a pipe: OpenVPN keeps
	// running after the app quits and must not die of SIGPIPE. Own session:
	// closing the terminal the app was started from doesn't hang it up.
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	_ = os.WriteFile(o.Socket+".name", []byte(name), 0o600)
	s := &Session{Name: name, cmd: cmd}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	go s.run(o, exited, h)
	return s, nil
}

// Attach connects to an OpenVPN started by an earlier run of the app.
func Attach(socket string, h Handler) (*Session, error) {
	conn, err := net.Dial("unix", socket)
	if err != nil {
		if errors.Is(err, syscall.ECONNREFUSED) {
			_ = os.Remove(socket) // OpenVPN is gone
		}
		return nil, err
	}
	name, _ := os.ReadFile(socket + ".name")
	s := &Session{Name: strings.TrimSpace(string(name)), conn: conn}
	if s.Name == "" {
		s.Name = "VPN"
	}
	go s.talk(socket, nil, h, "state on\nstate\nhold off\nhold release\n")
	return s, nil
}

// run waits for the management socket (OpenVPN starts only after the pkexec
// dialog), then talks to OpenVPN until it exits.
func (s *Session) run(o Options, exited chan error, h Handler) {
	for {
		if conn, err := net.Dial("unix", o.Socket); err == nil {
			s.mu.Lock()
			s.conn = conn
			stopped := s.stopped.Load()
			s.mu.Unlock()
			cmds := "state on\nhold off\nhold release\n"
			if stopped { // Disconnect came while we were still waiting
				cmds = "signal SIGTERM\n"
			}
			s.talk(o.Socket, exited, h, cmds)
			return
		}
		select {
		case err := <-exited:
			h.Done(s.result(exitError(err, o.LogPath)))
			return
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func (s *Session) talk(socket string, exited chan error, h Handler, first string) {
	var fatal string
	authRetry, keyRetry := false, false
	s.send(first)
	sc := bufio.NewScanner(s.conn)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		switch {
		case strings.HasPrefix(line, ">STATE:"):
			s.state(strings.TrimPrefix(line, ">STATE:"), h)
		case isStateLine(line): // reply to "state" after Attach
			s.state(line, h)
		case strings.HasPrefix(line, ">HOLD:"):
			s.send("hold release\n")
		case strings.HasPrefix(line, ">PASSWORD:Verification Failed: 'Auth'"):
			authRetry = true
		case strings.HasPrefix(line, ">PASSWORD:Verification Failed: 'Private Key'"):
			keyRetry = true
		case strings.HasPrefix(line, ">PASSWORD:Need 'Auth'"):
			h.NeedAuth(authRetry)
		case strings.HasPrefix(line, ">PASSWORD:Need 'Private Key'"):
			h.NeedKey(keyRetry)
		case strings.HasPrefix(line, ">FATAL:"):
			fatal = strings.TrimPrefix(line, ">FATAL:")
		}
	}
	s.conn.Close()
	var err error
	if exited != nil {
		err = exitError(<-exited, "")
	}
	if fatal != "" {
		err = errors.New(fatal)
	}
	_ = os.Remove(socket + ".name")
	h.Done(s.result(err))
}

func (s *Session) result(err error) Result {
	r := Result{Stopped: s.stopped.Load(), Connected: s.up.Load()}
	if !r.Stopped {
		r.Err = err
	}
	return r
}

// state handles "time,NAME,detail,local-ip,..." from OpenVPN.
func (s *Session) state(line string, h Handler) {
	f := strings.Split(line, ",")
	if len(f) < 2 {
		return
	}
	detail := ""
	if len(f) > 2 {
		detail = f[2]
	}
	if f[1] == "CONNECTED" {
		s.up.Store(true)
		if len(f) > 3 && f[3] != "" {
			detail = f[3]
		}
	}
	h.State(f[1], detail)
}

func isStateLine(line string) bool {
	i := strings.IndexByte(line, ',')
	if i <= 0 {
		return false
	}
	for _, c := range line[:i] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// exitError turns the elevate/OpenVPN exit status into a message.
func exitError(err error, logPath string) error {
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return err
	}
	switch ee.ExitCode() {
	case 126:
		return ErrDismissed
	case 127:
		return errors.New("not authorized to run OpenVPN as root (wrong password?)")
	}
	msg := fmt.Sprintf("OpenVPN exited with code %d", ee.ExitCode())
	if logPath != "" {
		msg += ". See " + logPath
	}
	return errors.New(msg)
}

func (s *Session) send(cmd string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		_, _ = s.conn.Write([]byte(cmd))
	}
}

// Quote escapes a value for the management interface.
func Quote(v string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
}

// Auth sends the VPN username and password (never stored).
func (s *Session) Auth(user, password string) {
	s.send("username \"Auth\" " + Quote(user) + "\npassword \"Auth\" " + Quote(password) + "\n")
}

// KeyPassword sends the private key password.
func (s *Session) KeyPassword(password string) {
	s.send("password \"Private Key\" " + Quote(password) + "\n")
}

// Disconnect stops OpenVPN. Before OpenVPN is up (pkexec dialog still open)
// it stops pkexec instead.
func (s *Session) Disconnect() {
	s.mu.Lock()
	s.stopped.Store(true)
	conn := s.conn
	s.mu.Unlock()
	if conn != nil {
		s.send("signal SIGTERM\n")
		return
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Signal(syscall.SIGTERM)
	}
}

// Connected reports whether the tunnel has been up.
func (s *Session) Connected() bool { return s.up.Load() }
