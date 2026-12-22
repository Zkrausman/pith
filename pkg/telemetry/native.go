package telemetry

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"pith/pkg/rewrite"
)

// Native totals are a bounded set of counters. There are no invocation IDs,
// paths, command text, timestamps, recovery pointers or output columns here.
const nativeSchema = `CREATE TABLE IF NOT EXISTS native_totals (
    family TEXT NOT NULL, parser TEXT NOT NULL, decision_reason TEXT NOT NULL,
    executions INTEGER NOT NULL, input_bytes INTEGER NOT NULL, output_bytes INTEGER NOT NULL,
    input_tokens INTEGER NOT NULL, output_tokens INTEGER NOT NULL,
    rewrite_bytes INTEGER NOT NULL, duration_ms INTEGER NOT NULL,
    PRIMARY KEY(family, parser, decision_reason)
) WITHOUT ROWID`

// Local gain includes the native counters. Sync, history and export operate on
// the legacy executions table alone.
const accountingRows = `(SELECT command, original_tokens, compressed_tokens, source, harness, model, input_cost_per_million FROM executions
    UNION ALL SELECT family, input_tokens, output_tokens, 'codex-wrapper-private', 'codex', 'unknown', NULL FROM native_totals)`

type NativeTotals struct {
	Parser, Reason                          string
	InputBytes, OutputBytes                 int64
	InputTokens, OutputTokens, RewriteBytes int
	DurationMS                              int64
}

func RecordNative(argv []string, m NativeTotals) error {
	family := rewrite.Family(argv)
	if family == "" || !slices.Contains([]string{"tests", "search", "outline", "checks", "diff", "status", "log", "listing"}, m.Parser) ||
		!slices.Contains([]string{"reduced", "unchanged", "below_threshold", "tee_unavailable", "oversize"}, m.Reason) {
		return errors.New("invalid accounting labels")
	}
	storage := os.Getenv("PITH_STORAGE_PATH")
	if storage == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		storage = filepath.Join(home, ".pith")
	}
	if err := os.MkdirAll(storage, 0700); err != nil {
		return err
	}
	fi, err := os.Lstat(storage)
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0022 != 0 {
		return errors.New("unsafe storage directory")
	}
	path := filepath.Join(storage, "pith.db")
	if _, err := ensurePrivateFile(path); err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if err := requirePrivateIfPresent(path + suffix); err != nil {
			return err
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA busy_timeout=500"); err != nil {
		return err
	}
	if _, err = db.Exec(nativeSchema); err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO native_totals
        (family,parser,decision_reason,executions,input_bytes,output_bytes,input_tokens,output_tokens,rewrite_bytes,duration_ms)
        VALUES(?,?,?,1,?,?,?,?,?,?) ON CONFLICT(family,parser,decision_reason) DO UPDATE SET
        executions=executions+1,
        input_bytes=input_bytes+excluded.input_bytes, output_bytes=output_bytes+excluded.output_bytes,
        input_tokens=input_tokens+excluded.input_tokens, output_tokens=output_tokens+excluded.output_tokens,
        rewrite_bytes=rewrite_bytes+excluded.rewrite_bytes, duration_ms=duration_ms+excluded.duration_ms`,
		family, m.Parser, m.Reason, m.InputBytes, m.OutputBytes, m.InputTokens, m.OutputTokens, m.RewriteBytes, m.DurationMS)
	return err
}
