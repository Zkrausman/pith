// Package tee stores bounded recovery files independently of telemetry.
package tee

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	MaxBytes = 32_000_000
	MaxFiles = 64
)

var logName = regexp.MustCompile(`^[0-9]{13}-[0-9a-f]{8}\.log$`)

type Store struct {
	Dir     string
	Display string
}

func Default() (Store, error) {
	if dir := os.Getenv("PITH_TEE_DIR"); dir != "" {
		dir, err := filepath.Abs(dir)
		return Store{dir, dir}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Store{}, err
	}
	return Store{filepath.Join(home, ".pith", "tee"), "~/.pith/tee"}, nil
}

// Name includes a digest of the combined native stream, including ANSI codes,
// carriage returns and a partial final line.
func (s Store) Name(raw []byte, when time.Time) string {
	sum := sha256.Sum256(raw)
	return filepath.Join(s.Display, fmt.Sprintf("%013d-%x.log", when.UnixMilli(), sum[:4]))
}

func (s Store) Write(name string, raw []byte) error {
	base := filepath.Base(name)
	if len(raw) > MaxBytes || !logName.MatchString(base) || strings.ContainsAny(name, "\r\n") {
		return fmt.Errorf("invalid recovery file")
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(s.Dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 || !owned(info) {
		return fmt.Errorf("recovery directory must be private")
	}
	dir, err := os.Open(s.Dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	if opened, err := dir.Stat(); err != nil || !os.SameFile(info, opened) {
		return fmt.Errorf("recovery directory changed")
	}
	if err := lock(dir); err != nil {
		return err
	}
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return err
	}
	var logs []os.FileInfo
	total := len(raw)
	for _, e := range entries {
		if !logName.MatchString(e.Name()) {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			return err
		}
		if !fi.Mode().IsRegular() || !owned(fi) {
			return fmt.Errorf("unexpected recovery entry")
		}
		logs = append(logs, fi)
		total += int(fi.Size())
	}
	sort.Slice(logs, func(i, j int) bool {
		if logs[i].ModTime().Equal(logs[j].ModTime()) {
			return logs[i].Name() < logs[j].Name()
		}
		return logs[i].ModTime().Before(logs[j].ModTime())
	})
	// A collision or failed write falls back to native bytes, never an
	// existing file or a dangling pointer.
	path := filepath.Join(s.Dir, base)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			_ = os.Remove(path)
		}
	}()
	if _, err = file.Write(raw); err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	for len(logs) >= MaxFiles || total > MaxBytes {
		victim := logs[0]
		if err := os.Remove(filepath.Join(s.Dir, victim.Name())); err != nil {
			return err
		}
		total -= int(victim.Size())
		logs = logs[1:]
	}
	published = true
	return nil
}
