package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"pith/pkg/rewrite"
	"pith/pkg/tee"
	"pith/pkg/telemetry"
)

func TestExecChargesQuotedPrefixOnEmptyOutput(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("POSIX cat")
	}
	dir := filepath.Join(t.TempDir(), "private")
	t.Setenv("PITH_STORAGE_PATH", dir)
	t.Setenv("PITH_RAW", "")
	const executable = "/example/folder with 'quotes/pith"
	if code := Exec([]string{"cat", os.DevNull}, executable); code != 0 {
		t.Fatal(code)
	}
	rows, err := telemetry.ReadNativeRows(dir)
	want := int64(EstimateBPE(rewrite.Prefix(executable)))
	if err != nil || len(rows) != 1 || rows[0].Input != 0 || rows[0].Rewrite != want || rows[0].Saved() != -want {
		t.Fatal(rows, want, err)
	}
}

func TestNativeThresholdAndTeeFailure(t *testing.T) {
	if !worthwhile(1000, 850) || worthwhile(1000, 851) || worthwhile(200, 121) || !worthwhile(200, 120) {
		t.Fatal("threshold is inclusive and conjunctive")
	}
	raw := []byte(strings.Repeat("ok  example.test/worker  0.026s\n", 50))
	dir := filepath.Join(t.TempDir(), "ring")
	t.Setenv("PITH_TEE_DIR", dir)
	if err := os.WriteFile(dir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	d := choose([]string{"go", "test"}, raw, 0)
	if !bytes.Equal(d.Output, raw) || d.Recovery != "" || d.Metrics.Reason != "tee_unavailable" {
		t.Fatal(d.Metrics)
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return
	}
	t.Setenv("PITH_TEE_DIR", dir+"-private")
	d = choose([]string{"go", "test"}, raw, 0)
	got, err := os.ReadFile(d.Recovery)
	if err != nil || !bytes.Equal(raw, got) || !bytes.Contains(d.Output, []byte(d.Recovery)) || !worthwhile(len(raw), len(d.Output)) {
		t.Fatal(d.Metrics, err)
	}
}

func TestGitShowParserAccounting(t *testing.T) {
	argv := []string{"git", "-C", "repo", "show", "HEAD:go.sum"}
	body := strings.Repeat("example.test/dependency v1.2.3\n", 500)
	for _, tc := range []struct{ header, parser string }{
		{"", "outline"},
		{"diff --git a/go.sum b/go.sum\n", "diff"},
		{"commit summary\n\ndiff --git a/go.sum b/go.sum\n", "diff"},
	} {
		d := Preview(argv, []byte(tc.header+body), 0, tee.Store{}, time.Now())
		if d.Metrics.Parser != tc.parser {
			t.Errorf("parser for %q: %s, want %s", tc.header, d.Metrics.Parser, tc.parser)
		}
	}
}

func TestBPEAndRaw(t *testing.T) {
	if EstimateBPE("hello world") != 2 || EstimateBPE("") != 0 {
		t.Fatal("unexpected token count")
	}
	for _, text := range []string{"tiny\r\n", strings.Repeat("ok  foo  0.1s\n", 6), strings.Repeat("ok  foo  0.1s\n", 20) + "\x00"} {
		d := Preview([]string{"go", "test"}, []byte(text), 0, tee.Store{}, time.Now())
		if string(d.Output) != text || d.Recovery != "" {
			t.Fatalf("changed raw text %q", text)
		}
	}
}

func TestCaptureOverflowIsLossless(t *testing.T) {
	var dst bytes.Buffer
	// Exercise the exact boundary without allocating a 32 MB fixture.
	c := capture{dst: &dst, size: tee.MaxBytes - 3}
	write := func(input string) {
		t.Helper()
		if n, err := c.Write([]byte(input)); err != nil || n != len(input) {
			t.Fatal(n, err)
		}
	}
	write("one")
	if c.streaming || dst.Len() > 0 {
		t.Fatal("raw fallback before limit")
	}
	write("two\x00")
	write("three\r\n")
	if !c.streaming || dst.String() != "onetwo\x00three\r\n" || c.buffer.String() != "one" || c.size != tee.MaxBytes+11 {
		t.Fatal("capture prefix was lost, duplicated or retained after overflow")
	}
}
