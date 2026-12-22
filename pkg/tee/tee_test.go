//go:build linux || darwin

package tee

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestPrivateLosslessRing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PITH_TEE_DIR", "")
	s, err := Default()
	if err != nil || s.Display != "~/.pith/tee" {
		t.Fatal(s, err)
	}
	raw := []byte("one\r\n\x1b[1msecond\x00\xff")
	stamp := time.UnixMilli(1700000000000)
	name := s.Name(raw, stamp)
	if name != fmt.Sprintf("~/.pith/tee/1700000000000-%.4x.log", sha256.Sum256(raw)) {
		t.Fatal(name)
	}
	if err := s.Write(name, raw); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Dir, filepath.Base(name))
	if err := s.Write(name, raw); err == nil {
		t.Fatal("collision overwrote capture")
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, raw) {
		t.Fatal(err)
	}
	for path, mode := range map[string]os.FileMode{path: 0600, s.Dir: 0700} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
			t.Fatalf("wrong permissions for %s", path)
		}
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "unrelated.log"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 1; i <= 80; i++ {
		wg.Go(func() {
			if err := s.Write(s.Name(raw, stamp.Add(time.Duration(i)*time.Millisecond)), raw); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	entries, err := os.ReadDir(s.Dir)
	if err != nil || len(entries) != MaxFiles+1 {
		t.Fatal(len(entries), err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "unrelated.log")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(s.Dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(name, raw); err == nil {
		t.Fatal("public directory accepted")
	}
}

func TestByteLimitAndSymlink(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ring")
	s := Store{dir, dir}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	old := s.Name(nil, time.UnixMilli(1700000000000))
	if err := os.WriteFile(old, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(old, MaxBytes); err != nil {
		t.Fatal(err)
	}
	data := []byte("new")
	name := s.Name(data, time.Now())
	if err := s.Write(name, data); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("did not evict by byte size")
	}
	if err := os.Symlink(dir, dir+"-link"); err != nil {
		t.Fatal(err)
	}
	s.Dir += "-link"
	if err := s.Write(old, nil); err == nil {
		t.Fatal("followed directory symlink")
	}
}
