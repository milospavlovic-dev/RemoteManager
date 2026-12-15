package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func tempStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cfg", "profiles.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return s, path
}

func TestUpsertRenameDoesNotDuplicate(t *testing.T) {
	s, path := tempStore(t)
	p, err := s.Upsert(Profile{Type: RDP, Name: "srv", Host: "10.0.0.1", Port: 3389})
	if err != nil {
		t.Fatal(err)
	}
	p.Name = "srv-renamed"
	if _, err := s.Upsert(p); err != nil {
		t.Fatal(err)
	}
	if got := s.List(); len(got) != 1 || got[0].Name != "srv-renamed" {
		t.Fatalf("want one renamed profile, got %+v", got)
	}

	// Persisted and reloadable, with private permissions.
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := s2.List(); len(got) != 1 || got[0].ID != p.ID {
		t.Fatalf("reload mismatch: %+v", got)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestUpsertRejectsDuplicateNameSameType(t *testing.T) {
	s, _ := tempStore(t)
	if _, err := s.Upsert(Profile{Type: RDP, Name: "A", Host: "h", Port: 3389}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Upsert(Profile{Type: RDP, Name: "a", Host: "h2", Port: 3389}); err == nil {
		t.Fatal("expected duplicate-name error")
	}
	// Same name under another protocol is fine.
	if _, err := s.Upsert(Profile{Type: SSH, Name: "A", Host: "h", Port: 22, User: "u"}); err != nil {
		t.Fatal(err)
	}
}

func TestValidate(t *testing.T) {
	bad := []Profile{
		{Type: RDP, Name: "", Host: "h", Port: 3389},
		{Type: RDP, Name: "n", Host: "", Port: 3389},
		{Type: RDP, Name: "n", Host: "h", Port: 0},
		{Type: RDP, Name: "n", Host: "h", Port: 70000},
		{Type: SSH, Name: "n", Host: "h", Port: 22, User: ""},
		{Type: RDP, Name: "a\nb", Host: "h", Port: 3389},
		{Type: SSH, Name: "a", Host: "h", Port: 22, User: "u", KeyFile: "/k\nx"},
		{Type: RDP, Name: "a", Host: "h", Port: 3389, ShareDir: "/s\nx"},
		{Type: "vnc", Name: "n", Host: "h", Port: 1},
	}
	for _, p := range bad {
		if p.Validate() == nil {
			t.Errorf("expected error for %+v", p)
		}
	}
	// Pipes are fine now — JSON has no delimiter problem.
	ok := Profile{Type: RDP, Name: "a|b", Host: "h", Port: 3389}
	if err := ok.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestDelete(t *testing.T) {
	s, _ := tempStore(t)
	a, _ := s.Upsert(Profile{Type: RDP, Name: "a", Host: "h", Port: 3389})
	b, _ := s.Upsert(Profile{Type: RDP, Name: "b", Host: "h", Port: 3389})
	if err := s.Delete(a.ID); err != nil {
		t.Fatal(err)
	}
	if got := s.List(); len(got) != 1 || got[0].ID != b.ID {
		t.Fatalf("got %+v", got)
	}
}

func TestImportLegacy(t *testing.T) {
	dir := t.TempDir()
	rdp := filepath.Join(dir, "rdp.txt")
	ssh := filepath.Join(dir, "ssh.txt")
	os.WriteFile(rdp, []byte(
		"10.0.0.1|3389|admin|corp|Server One\n"+
			"10.0.0.2|3390|bob||Server Two\r\n"+
			"broken line\n"+
			"10.0.0.9|3389|x|y|Server One\n"+ // duplicate name: first wins
			"10.0.0.3|notaport|u|d|Bad Port\n"+
			"\n"), 0o600)
	os.WriteFile(ssh, []byte("box|192.168.1.5|2222|root\n"), 0o600)

	s, path := tempStore(t)
	n, err := s.ImportLegacy(rdp, ssh)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("imported %d, want 3", n)
	}
	want := map[string]Profile{
		"Server One": {Type: RDP, Host: "10.0.0.1", Port: 3389, User: "admin", Domain: "corp"},
		"Server Two": {Type: RDP, Host: "10.0.0.2", Port: 3390, User: "bob"},
		"box":        {Type: SSH, Host: "192.168.1.5", Port: 2222, User: "root"},
	}
	for _, p := range s.List() {
		w, ok := want[p.Name]
		if !ok || p.Type != w.Type || p.Host != w.Host || p.Port != w.Port || p.User != w.User || p.Domain != w.Domain {
			t.Errorf("unexpected %+v", p)
		}
		if p.ID == "" {
			t.Errorf("missing ID for %s", p.Name)
		}
	}
	if !s.Exists() {
		t.Fatalf("store file %s not written", path)
	}
	// Legacy files untouched.
	if b, _ := os.ReadFile(ssh); string(b) != "box|192.168.1.5|2222|root\n" {
		t.Fatal("legacy file modified")
	}
}

func TestImportLegacyMissingFiles(t *testing.T) {
	s, _ := tempStore(t)
	n, err := s.ImportLegacy("/nonexistent/a", "/nonexistent/b")
	if err != nil || n != 0 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if !s.Exists() {
		t.Fatal("empty store should still be written so import runs once")
	}
}
