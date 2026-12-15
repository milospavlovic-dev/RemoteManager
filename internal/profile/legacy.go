package profile

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"
)

// ImportLegacy reads the bash-era pipe-separated files and saves their
// profiles into the store. The legacy files are only read, never modified.
//
//	rdp_connections.txt: IP|port|user|domain|label
//	ssh_connections.txt: label|IP|port|user
//
// Malformed lines and duplicate names (first one wins, as in the bash
// version's lookup) are skipped. Returns the number of profiles imported.
func (s *Store) ImportLegacy(rdpFile, sshFile string) (int, error) {
	var parsed []Profile
	for _, src := range []struct {
		path string
		typ  Type
	}{{rdpFile, RDP}, {sshFile, SSH}} {
		lines, err := readLines(src.path)
		if err != nil {
			return 0, err
		}
		for _, line := range lines {
			if p, ok := parseLegacy(src.typ, line); ok {
				parsed = append(parsed, p)
			}
		}
	}

	next := append([]Profile(nil), s.profiles...)
	seen := map[string]bool{}
	for _, q := range next {
		seen[string(q.Type)+"\x00"+strings.ToLower(q.Name)] = true
	}
	n := 0
	for _, p := range parsed {
		key := string(p.Type) + "\x00" + strings.ToLower(p.Name)
		if seen[key] || p.Validate() != nil {
			continue
		}
		seen[key] = true
		p.ID = newID()
		next = append(next, p)
		n++
	}
	if err := s.write(next); err != nil {
		return 0, err
	}
	return n, nil
}

func parseLegacy(t Type, line string) (Profile, bool) {
	f := strings.Split(strings.TrimRight(line, "\r"), "|")
	var p Profile
	var port string
	switch {
	case t == RDP && len(f) == 5:
		p = Profile{Type: RDP, Host: f[0], User: f[2], Domain: f[3], Name: f[4]}
		port = f[1]
	case t == SSH && len(f) == 4:
		p = Profile{Type: SSH, Name: f[0], Host: f[1], User: f[3]}
		port = f[2]
	default:
		return Profile{}, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(port))
	if err != nil {
		return Profile{}, false
	}
	p.Port = n
	p.Name = strings.TrimSpace(p.Name)
	p.Host = strings.TrimSpace(p.Host)
	p.User = strings.TrimSpace(p.User)
	p.Domain = strings.TrimSpace(p.Domain)
	return p, true
}

func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			out = append(out, sc.Text())
		}
	}
	return out, sc.Err()
}
