package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Store is an in-memory list of profiles backed by a JSON file.
type Store struct {
	path     string
	profiles []Profile
}

// Open loads the store at path. If the file does not exist, an empty store is
// returned (call ImportLegacy to seed it).
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.profiles); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// Exists reports whether the backing file is present on disk.
func (s *Store) Exists() bool {
	_, err := os.Stat(s.path)
	return err == nil
}

// List returns all profiles sorted by protocol, then case-insensitive name.
func (s *Store) List() []Profile {
	out := append([]Profile(nil), s.profiles...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func (s *Store) Get(id string) (Profile, bool) {
	for _, p := range s.profiles {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

// Upsert validates p, assigns an ID if it has none, replaces the profile with
// the same ID (so renaming never duplicates), and saves. Names must be unique
// per protocol. Returns the stored profile.
func (s *Store) Upsert(p Profile) (Profile, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Host = strings.TrimSpace(p.Host)
	p.User = strings.TrimSpace(p.User)
	p.Domain = strings.TrimSpace(p.Domain)
	if err := p.Validate(); err != nil {
		return Profile{}, err
	}
	for _, q := range s.profiles {
		if q.ID != p.ID && q.Type == p.Type && strings.EqualFold(q.Name, p.Name) {
			return Profile{}, fmt.Errorf("A %s profile named %q already exists", p.Type.Label(), q.Name)
		}
	}
	if p.ID == "" {
		p.ID = newID()
	}
	next := make([]Profile, 0, len(s.profiles)+1)
	replaced := false
	for _, q := range s.profiles {
		if q.ID == p.ID {
			next = append(next, p)
			replaced = true
		} else {
			next = append(next, q)
		}
	}
	if !replaced {
		next = append(next, p)
	}
	if err := s.write(next); err != nil {
		return Profile{}, err
	}
	return p, nil
}

func (s *Store) Delete(id string) error {
	next := make([]Profile, 0, len(s.profiles))
	for _, q := range s.profiles {
		if q.ID != id {
			next = append(next, q)
		}
	}
	return s.write(next)
}

// write saves atomically (temp file + rename, mode 0600) and only then
// updates the in-memory list, so a failed save leaves state unchanged.
func (s *Store) write(list []Profile) error {
	if list == nil {
		list = []Profile{}
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".profiles-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after successful rename
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		return err
	}
	s.profiles = list
	return nil
}
