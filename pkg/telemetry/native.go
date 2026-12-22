package telemetry

import (
	"cmp"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"pith/pkg/rewrite"
)

// Native totals are a bounded set of counters. There are no invocation IDs,
// paths, command text, timestamps, recovery pointers or output columns here.
const nativeSchema = `CREATE TABLE IF NOT EXISTS native_totals (
    family TEXT NOT NULL, parser TEXT NOT NULL, decision_reason TEXT NOT NULL,
    executions INTEGER NOT NULL, input_bytes INTEGER NOT NULL, output_bytes INTEGER NOT NULL,
    input_tokens INTEGER NOT NULL, output_tokens INTEGER NOT NULL,
    rewrite_bytes INTEGER NOT NULL, duration_ms INTEGER NOT NULL,
    rewrite_tokens INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY(family, parser, decision_reason)
) WITHOUT ROWID`

// Local gain includes the native counters. Sync, history and export operate on
// the legacy executions table alone.
func (t *Telemetry) accountingRows() (string, []any) {
	const base = `(SELECT command, original_tokens, compressed_tokens, source, harness, model, input_cost_per_million FROM executions
    UNION ALL SELECT family, input_tokens, output_tokens + rewrite_tokens, 'codex-wrapper-private', 'codex', 'unknown', NULL FROM native_totals`
	if len(t.extraNative) == 0 {
		return base + ")", nil
	}
	// Include the other store's bounded snapshot as query parameters. No
	// cross-database writes, persistent attachments or connection-local state.
	args := make([]any, 0, 3*len(t.extraNative))
	for _, r := range t.extraNative {
		args = append(args, r.Family, r.Input, r.Delivered())
	}
	placeholders := strings.TrimSuffix(strings.Repeat("(?,?,?),", len(t.extraNative)), ",")
	return base + ` UNION ALL SELECT column1, column2, column3, 'codex-wrapper-private', 'codex', 'unknown', NULL FROM (VALUES ` + placeholders + "))", args
}

type NativeTotals struct {
	Parser, Reason                                         string
	InputBytes, OutputBytes                                int64
	InputTokens, OutputTokens, RewriteBytes, RewriteTokens int
	DurationMS                                             int64
}

// Old totals contain bytes but no prefix text. Leave their unknown token charge
// at zero. New writers always specify the column and old writers use its default.
func ensureNative(db *sql.DB) error {
	if _, err := db.Exec(nativeSchema); err != nil {
		return err
	}
	const hasTokens = `SELECT EXISTS(SELECT 1 FROM pragma_table_info('native_totals') WHERE name='rewrite_tokens')`
	var present bool
	if err := db.QueryRow(hasTokens).Scan(&present); err != nil || present {
		return err
	}
	_, err := db.Exec("ALTER TABLE native_totals ADD COLUMN rewrite_tokens INTEGER NOT NULL DEFAULT 0")
	if err != nil {
		// Another exec process can finish the same migration between statements.
		if check := db.QueryRow(hasTokens).Scan(&present); check == nil && present {
			return nil
		}
	}
	return err
}

// NativeRow represents one aggregate, never a command sample.
type NativeRow struct {
	Family, Parser, Reason             string
	Executions, Input, Output, Rewrite int64
}

func (r NativeRow) Delivered() int64 { return r.Output + r.Rewrite }
func (r NativeRow) Saved() int64     { return r.Input - r.Delivered() }

func (t *Telemetry) NativeRows() ([]NativeRow, error) {
	rows, err := nativeRows(t.DB, true)
	if err != nil {
		return nil, err
	}
	return mergeNative(rows, t.extraNative), nil
}

// NewAccounting opens the selected legacy store and includes native counters
// from a separate store in reporting queries only. History is never copied.
func NewAccounting(storage, native string) (*Telemetry, error) {
	t, err := NewTelemetry(storage)
	if err != nil {
		return nil, err
	}
	t.extraNative, err = additionalNative(storage, native)
	if err != nil {
		t.Close()
		return nil, err
	}
	return t, nil
}

// ReadAccountingNative combines both stores without initializing either one.
func ReadAccountingNative(storage, native string) ([]NativeRow, error) {
	rows, err := ReadNativeRows(storage)
	if err != nil {
		return nil, err
	}
	extra, err := additionalNative(storage, native)
	if err != nil {
		return nil, err
	}
	return mergeNative(rows, extra), nil
}

// additionalNative recognizes directory aliases and hard links, so a single
// physical database never contributes twice.
func additionalNative(storage, native string) ([]NativeRow, error) {
	if native == "" || storage == "" || filepath.Clean(storage) == filepath.Clean(native) {
		return nil, nil
	}
	a, err := os.Stat(filepath.Join(storage, "pith.db"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	b, err := os.Stat(filepath.Join(native, "pith.db"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if a != nil && os.SameFile(a, b) {
		return nil, nil
	}
	return ReadNativeRows(native)
}

func mergeNative(rows, extra []NativeRow) []NativeRow {
	if len(extra) == 0 {
		return rows
	}
	type key struct{ family, parser, reason string }
	totals := make(map[key]NativeRow)
	for _, r := range append(rows, extra...) {
		k := key{r.Family, r.Parser, r.Reason}
		old := totals[k]
		r.Executions += old.Executions
		r.Input += old.Input
		r.Output += old.Output
		r.Rewrite += old.Rewrite
		totals[k] = r
	}
	merged := make([]NativeRow, 0, len(totals))
	for _, r := range totals {
		merged = append(merged, r)
	}
	slices.SortFunc(merged, func(a, b NativeRow) int {
		return cmp.Or(cmp.Compare(b.Input, a.Input), cmp.Compare(a.Family, b.Family), cmp.Compare(a.Parser, b.Parser), cmp.Compare(a.Reason, b.Reason))
	})
	return merged
}

// ReadNativeRows is for offline discovery. It must not create or upgrade a DB,
// export commands, or initialize legacy history and full-text tables.
func ReadNativeRows(storage string) ([]NativeRow, error) {
	path, err := filepath.Abs(filepath.Join(storage, "pith.db"))
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("cannot read native counters")
	}
	urlPath := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" && urlPath[0] != '/' {
		urlPath = "/" + urlPath
	}
	u := url.URL{Scheme: "file", Path: urlPath, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var columns, hasTokens int
	if err := db.QueryRow(`SELECT count(*), count(CASE WHEN name='rewrite_tokens' THEN 1 END) FROM pragma_table_info('native_totals')`).Scan(&columns, &hasTokens); err != nil || columns == 0 {
		return nil, err
	}
	return nativeRows(db, hasTokens != 0)
}

func nativeRows(db *sql.DB, hasTokens bool) ([]NativeRow, error) {
	charge := "0"
	if hasTokens {
		charge = "rewrite_tokens"
	}
	rows, err := db.Query(`SELECT family,parser,decision_reason,executions,input_tokens,output_tokens,` + charge + ` FROM native_totals ORDER BY input_tokens DESC, family, parser, decision_reason`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []NativeRow
	for rows.Next() {
		var r NativeRow
		if err := rows.Scan(&r.Family, &r.Parser, &r.Reason, &r.Executions, &r.Input, &r.Output, &r.Rewrite); err != nil {
			return nil, err
		}
		if !validNativeLabel(r.Parser, r.Reason) || !rewrite.KnownFamily(r.Family) {
			return nil, errors.New("invalid native counter labels")
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func validNativeLabel(parser, reason string) bool {
	return slices.Contains([]string{"tests", "search", "outline", "checks", "diff", "status", "log", "listing"}, parser) &&
		slices.Contains([]string{"reduced", "unchanged", "below_threshold", "tee_unavailable", "oversize"}, reason)
}

// NativeStorage is shared by the writer and accounting commands. Native exec
// need not read legacy config.json to locate its private counters.
func NativeStorage() (string, error) {
	if dir := os.Getenv("PITH_STORAGE_PATH"); dir != "" {
		return dir, nil
	}
	if dir := os.Getenv("PITH_STORAGE"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".pith"), nil
}

func RecordNative(argv []string, m NativeTotals) error {
	family := rewrite.Family(argv)
	if family == "" || !validNativeLabel(m.Parser, m.Reason) {
		return errors.New("invalid accounting labels")
	}
	storage, err := NativeStorage()
	if err != nil {
		return err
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
	if err = ensureNative(db); err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO native_totals
        (family,parser,decision_reason,executions,input_bytes,output_bytes,input_tokens,output_tokens,rewrite_bytes,rewrite_tokens,duration_ms)
        VALUES(?,?,?,1,?,?,?,?,?,?,?) ON CONFLICT(family,parser,decision_reason) DO UPDATE SET
        executions=executions+1,
        input_bytes=input_bytes+excluded.input_bytes, output_bytes=output_bytes+excluded.output_bytes,
        input_tokens=input_tokens+excluded.input_tokens, output_tokens=output_tokens+excluded.output_tokens,
        rewrite_bytes=rewrite_bytes+excluded.rewrite_bytes, rewrite_tokens=rewrite_tokens+excluded.rewrite_tokens,
        duration_ms=duration_ms+excluded.duration_ms`,
		family, m.Parser, m.Reason, m.InputBytes, m.OutputBytes, m.InputTokens, m.OutputTokens, m.RewriteBytes, m.RewriteTokens, m.DurationMS)
	return err
}
