package runner

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/tiktoken-go/tokenizer/codec"
	"golang.org/x/term"

	"pith/pkg/parser"
	"pith/pkg/rewrite"
	"pith/pkg/tee"
	"pith/pkg/telemetry"
)

var encoder = sync.OnceValue(codec.NewO200kBase)

// EstimateBPE uses an offline BPE vocabulary. Bound work on huge blobs and long
// unbroken runs. The benchmark independently tokenizes every byte in full.
func EstimateBPE(s string) int {
	if len(s) == 0 {
		return 0
	}
	const sample = 16 << 10
	if len(s) > sample*3 {
		tokens := 0
		for _, i := range []int{0, (len(s) - sample) / 2, len(s) - sample} {
			tokens += EstimateBPE(s[i : i+sample])
		}
		return (tokens*len(s) + 3*sample/2) / (3 * sample)
	}
	count := 0
	for len(s) > 0 {
		n := min(1024, len(s))
		if n < len(s) {
			if j := strings.LastIndexByte(s[:n], '\n'); j > n/2 {
				n = j + 1
			}
			for n > 0 && !utf8.RuneStart(s[n]) {
				n--
			}
			if n == 0 {
				n = 1024
			}
		}
		k, _ := encoder().Count(s[:n])
		count += k
		s = s[n:]
	}
	return count
}

type Delivery struct {
	Output   []byte
	Recovery string
	Metrics  telemetry.NativeTotals
}

// Preview is the exact selection step shared with the offline replay. A caller
// publishing its result must store Recovery first. No command is executed here.
func Preview(argv []string, raw []byte, exit int, store tee.Store, when time.Time) Delivery {
	p := parser.Native{Argv: argv, Exit: exit}
	text := string(raw)
	original := EstimateBPE(text)
	d := Delivery{Output: raw, Metrics: telemetry.NativeTotals{
		Parser: p.NameForOutput(text), Reason: "unchanged", InputBytes: int64(len(raw)), OutputBytes: int64(len(raw)), InputTokens: original, OutputTokens: original,
	}}
	if len(raw) > tee.MaxBytes {
		d.Metrics.Reason = "oversize"
		return d
	}
	if len(raw) < 80 {
		return d
	}
	body := p.Parse(text)
	if body == text || body == "" {
		return d
	}
	d.Metrics.Reason = "below_threshold"
	if !worthwhile(len(raw), len(body)) {
		return d
	}
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	name := store.Name(raw, when)
	// Include the footer in the size decision and accounting. Iterate briefly
	// because the displayed digits can change the footer's BPE length.
	tokens := EstimateBPE(body)
	var output string
	for range 4 {
		percent := 100 * float64(original-tokens) / float64(max(1, original))
		output = fmt.Sprintf("%s[pith: %d -> %d tok (-%.1f%%) | raw: %s]\n", body, original, tokens, percent, name)
		n := EstimateBPE(output)
		if n == tokens {
			break
		}
		tokens = n
	}
	if !worthwhile(len(raw), len(output)) || tokens >= original {
		return d
	}
	d.Output = []byte(output)
	d.Recovery = name
	d.Metrics.Reason = "reduced"
	d.Metrics.OutputBytes = int64(len(output))
	d.Metrics.OutputTokens = tokens
	return d
}

func worthwhile(before, after int) bool {
	return before-after >= 80 && int64(after)*100 <= int64(before)*85
}

func choose(argv []string, raw []byte, exit int) Delivery {
	store, err := tee.Default()
	d := Preview(argv, raw, exit, store, time.Now())
	if d.Recovery != "" && (err != nil || store.Write(d.Recovery, raw) != nil) {
		d.Output = raw
		d.Recovery = ""
		d.Metrics.Reason = "tee_unavailable"
		d.Metrics.OutputBytes = d.Metrics.InputBytes
		d.Metrics.OutputTokens = d.Metrics.InputTokens
	}
	return d
}

// A shared writer makes os/exec use one kernel pipe for both file descriptors.
// Once the ring cannot hold a capture, flush it and stream the rest unchanged.
type capture struct {
	buffer    bytes.Buffer
	dst       io.Writer
	size      int64
	streaming bool
}

func (c *capture) Write(p []byte) (int, error) {
	c.size += int64(len(p))
	if !c.streaming && c.size > tee.MaxBytes {
		c.streaming = true
		if _, err := c.dst.Write(c.buffer.Bytes()); err != nil {
			return 0, err
		}
	}
	if c.streaming {
		return c.dst.Write(p)
	}
	return c.buffer.Write(p)
}

func commandError(err error) int {
	fmt.Fprintln(os.Stderr, "pith exec:", err)
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return 127
	}
	return 126
}

// Exec is intentionally not a general shell escape. Recheck argv after Bash
// expansion even for direct invocations under a trusted prefix rule.
func Exec(argv []string, executable string) int {
	if rewrite.Family(argv) == "" {
		return commandError(errors.New("expected an eligible native command after --"))
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	if cmd.Err != nil {
		return commandError(cmd.Err)
	}
	cmd.Stdin = os.Stdin
	if os.Getenv("PITH_RAW") == "1" || term.IsTerminal(int(os.Stdout.Fd())) {
		return direct(cmd)
	}
	cap := &capture{dst: os.Stdout}
	cmd.Stdout, cmd.Stderr = cap, cap
	started := time.Now()
	if err := cmd.Start(); err != nil {
		return commandError(err)
	}
	stop := forward(cmd.Process)
	err := cmd.Wait()
	stop()
	if cmd.ProcessState == nil {
		return commandError(err)
	}
	code := cmd.ProcessState.ExitCode()
	elapsed := time.Since(started).Milliseconds()
	if code < 0 {
		if !cap.streaming {
			_, _ = os.Stdout.Write(cap.buffer.Bytes())
		}
		return propagate(cmd.ProcessState)
	}
	var metrics telemetry.NativeTotals
	if cap.streaming {
		tokens := int(float64(EstimateBPE(cap.buffer.String())) * float64(cap.size) / float64(max(1, cap.buffer.Len())))
		metrics = telemetry.NativeTotals{Parser: parser.Native{Argv: argv}.Name(), Reason: "oversize", InputBytes: cap.size, OutputBytes: cap.size, InputTokens: tokens, OutputTokens: tokens}
	} else {
		d := choose(argv, cap.buffer.Bytes(), code)
		if _, err := os.Stdout.Write(d.Output); err != nil {
			return code
		}
		metrics = d.Metrics
	}
	metrics.DurationMS = elapsed
	prefix := rewrite.Prefix(executable)
	metrics.RewriteBytes = len(prefix)
	metrics.RewriteTokens = EstimateBPE(prefix)
	_ = telemetry.RecordNative(argv, metrics)
	return code
}
