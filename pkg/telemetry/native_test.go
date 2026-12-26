package telemetry

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativePrefixMigration(t *testing.T) {
	for _, first := range []string{"exec", "gain"} {
		t.Run(first, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "private")
			t.Setenv("PITH_STORAGE_PATH", dir)
			if rows, err := ReadNativeRows(dir); err != nil || len(rows) != 0 {
				t.Fatal(rows, err)
			}
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Fatal("offline lookup created storage")
			}
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "pith.db")
			if err := os.WriteFile(path, nil, 0600); err != nil {
				t.Fatal(err)
			}
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			old := strings.Replace(nativeSchema, "rewrite_tokens INTEGER NOT NULL DEFAULT 0,", "", 1)
			if _, err := db.Exec(old + `; INSERT INTO native_totals VALUES ('cat','outline','unchanged',2,8,8,2,2,32,7)`); err != nil {
				t.Fatal(err)
			}
			rows, err := ReadNativeRows(dir)
			if err != nil || len(rows) != 1 || rows[0].Delivered() != 2 {
				t.Fatal(rows, err)
			}
			var n int
			if err := db.QueryRow("SELECT count(*) FROM pragma_table_info('native_totals') WHERE name='rewrite_tokens'").Scan(&n); err != nil || n != 0 {
				t.Fatal("offline discovery mutated schema", n, err)
			}
			db.Close()
			open := func() *Telemetry {
				t.Helper()
				tel, err := NewTelemetry(dir)
				if err != nil {
					t.Fatal(err)
				}
				return tel
			}
			if first == "gain" {
				open().Close()
			}
			for range 2 {
				if err := RecordNative([]string{"cat", "file"}, NativeTotals{Parser: "outline", Reason: "unchanged", InputTokens: 1, OutputTokens: 1, RewriteTokens: 7, RewriteBytes: 16}); err != nil {
					t.Fatal(err)
				}
			}
			tel := open()
			defer tel.Close()
			rows, err = ReadNativeRows(dir)
			if err != nil || len(rows) != 1 || rows[0].Rewrite != 14 || rows[0].Executions != 4 || rows[0].Delivered() != 18 || rows[0].Saved() != -14 {
				t.Fatal(rows, err)
			}
			if x, y, err := tel.GetStats(""); err != nil || x != 4 || y != 18 {
				t.Fatal(x, y, err)
			}
			if r, err := tel.GetSavingsByModel(); err != nil || len(r) != 1 || r[0].FallbackTokens != -14 {
				t.Fatal(r, err)
			}
			if r, err := tel.GetStatsByHarness(); err != nil || len(r) != 1 || r[0].Compressed != 18 {
				t.Fatal(r, err)
			}
			if r, err := tel.GetStatsByCommand(""); err != nil || len(r) != 1 || r[0].Compressed != 18 {
				t.Fatal(r, err)
			}
			if _, err := tel.DB.Exec("UPDATE native_totals SET family='private-unexpected-value'"); err != nil {
				t.Fatal(err)
			}
			if r, err := ReadNativeRows(dir); err == nil || len(r) > 0 || strings.Contains(err.Error(), "private-unexpected-value") {
				t.Fatal("unsafe labels")
			}
		})
	}
}

func TestRetiredListingCounters(t *testing.T) {
	dir := t.TempDir()
	tel, err := NewTelemetry(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer tel.Close()
	families := []string{"gh pr view", "gh run view", "gh pr list", "du", "git branch"}
	for _, family := range families {
		_, err := tel.DB.Exec(`INSERT INTO native_totals
			(family,parser,decision_reason,executions,input_bytes,output_bytes,input_tokens,output_tokens,rewrite_bytes,duration_ms,rewrite_tokens)
			VALUES (?, 'listing', 'unchanged', 1, 24, 24, 6, 6, 16, 1, 4)`, family)
		if err != nil {
			t.Fatal(err)
		}
	}
	rows, err := ReadNativeRows(dir)
	if err != nil || len(rows) != len(families) {
		t.Fatal(rows, err)
	}
	for _, row := range rows {
		if row.Saved() != -4 {
			t.Errorf("lost historical wrapper cost for %s", row.Family)
		}
	}
	if input, delivered, err := tel.GetStats(""); err != nil || input != 30 || delivered != 50 {
		t.Fatal(input, delivered, err)
	}
}

func TestNativeAggregatesAreClosedAndPrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	t.Setenv("PITH_STORAGE_PATH", dir)
	m := NativeTotals{Parser: "outline", Reason: "reduced", InputBytes: 1200, OutputBytes: 200, InputTokens: 300, OutputTokens: 50, RewriteBytes: 16, DurationMS: 5}
	for range 3 {
		if err := RecordNative([]string{"cat", "do-not-retain-sensitive-file.txt"}, m); err != nil {
			t.Fatal(err)
		}
	}
	m.Reason = "do-not-retain"
	if err := RecordNative([]string{"cat", "file"}, m); err == nil {
		t.Fatal("accepted arbitrary reason")
	}
	data, err := os.ReadFile(filepath.Join(dir, "pith.db"))
	if err != nil || bytes.Contains(data, []byte("do-not-retain")) || bytes.Contains(data, []byte("original_content")) || bytes.Contains(data, []byte("executions_fts")) {
		t.Fatal("text stored", err)
	}
	tel, err := NewTelemetry(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer tel.Close()
	var count, read, written, delta, duration int
	if err := tel.DB.QueryRow("SELECT executions,input_bytes,output_bytes,rewrite_bytes,duration_ms FROM native_totals").Scan(&count, &read, &written, &delta, &duration); err != nil {
		t.Fatal(err)
	}
	if count != 3 || read != 3600 || written != 600 || delta != 48 || duration != 15 {
		t.Fatal(count, read, written, delta, duration)
	}
	if x, y, err := tel.GetStats(""); err != nil || x != 900 || y != 150 {
		t.Fatal(x, y, err)
	}
	if rows, err := tel.GetStatsByCommand(""); err != nil || len(rows) != 1 || rows[0].Command != "cat" || rows[0].Original != 900 {
		t.Fatal("command aggregates", rows, err)
	}
	if rows, err := tel.GetStatsByHarness(); err != nil || len(rows) != 1 || rows[0].Harness != "codex" || rows[0].Compressed != 150 {
		t.Fatal("harness aggregates", rows, err)
	}
	var exported bytes.Buffer
	if err := tel.ExportJSONL(&exported); err != nil || exported.Len() > 0 {
		t.Fatal("native counters exported", err)
	}
	if err := tel.ResetAll(); err != nil {
		t.Fatal(err)
	}
	if x, y, err := tel.GetStats(""); err != nil || x+y != 0 {
		t.Fatal(x, y, err)
	}
}

func TestLegacyOutputMigration(t *testing.T) {
	dir := t.TempDir()
	tel, err := NewTelemetry(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tel.DB.Exec(`
        DROP TRIGGER command_ai;
        DROP TRIGGER command_ad;
        DROP TRIGGER command_au;
        DROP TABLE command_fts;
        ALTER TABLE executions ADD COLUMN original_content TEXT;
        ALTER TABLE executions ADD COLUMN compressed_content TEXT;
        CREATE VIRTUAL TABLE executions_fts USING fts5(command, original_content, compressed_content, content='executions',content_rowid='id');
        CREATE TRIGGER executions_ai AFTER INSERT ON executions BEGIN
            INSERT INTO executions_fts(rowid,command,original_content,compressed_content)
            VALUES(new.id,new.command,new.original_content,new.compressed_content);
        END;
        INSERT INTO executions(command,original_content,compressed_content,original_tokens,compressed_tokens,duration_ms)
            VALUES('git log','private original','private result',200,32,1);`)
	if err != nil {
		t.Fatal(err)
	}
	tel.Close()
	for range 2 {
		tel, err = NewTelemetry(dir)
		if err != nil {
			t.Fatal(err)
		}
		var n int
		if err := tel.DB.QueryRow("SELECT count(*) FROM pragma_table_info('executions') WHERE name LIKE '%content'").Scan(&n); err != nil || n != 0 {
			t.Fatal("retained text columns", n, err)
		}
		if err := tel.DB.QueryRow("SELECT count(*) FROM sqlite_master WHERE name LIKE 'executions_fts%'").Scan(&n); err != nil || n != 0 {
			t.Fatal("retained output index", n, err)
		}
		entries, err := tel.SearchExecutions("git", "", 5)
		if err != nil || len(entries) != 1 || entries[0].OriginalTokens != 200 {
			t.Fatal(entries, err)
		}
		tel.Close()
	}
}

func TestAdditionalNativeAccountsOnce(t *testing.T) {
	base := t.TempDir()
	a, b := filepath.Join(base, "one"), filepath.Join(base, "two")
	record := func(dir string) {
		t.Helper()
		t.Setenv("PITH_STORAGE_PATH", dir)
		if err := RecordNative([]string{"cat", "private"}, NativeTotals{Parser: "outline", Reason: "unchanged", InputTokens: 10, OutputTokens: 10, RewriteTokens: 6}); err != nil {
			t.Fatal(err)
		}
	}
	record(a)
	record(b)
	for _, pair := range []struct {
		other string
		n     int
	}{{a, 1}, {b, 2}, {filepath.Join(base, "absent"), 1}} {
		tel, err := NewAccounting(a, pair.other)
		if err != nil {
			t.Fatal(err)
		}
		n := pair.n
		if x, y, err := tel.GetStats(SourceCodexWrapperPrivate); err != nil || x != n*10 || y != n*16 {
			t.Fatal(x, y, err)
		}
		if x, y, err := tel.GetStats("pi"); err != nil || x != 0 || y != 0 {
			t.Fatal(x, y, err)
		}
		if rows, err := tel.GetStatsByCommand(SourceCodexWrapperPrivate); err != nil || len(rows) != 1 || rows[0].Compressed != n*16 {
			t.Fatal(rows, err)
		}
		if rows, err := tel.GetHarnesses(); err != nil || len(rows) != 1 || rows[0] != "codex" {
			t.Fatal(rows, err)
		}
		if rows, err := tel.GetSources(); err != nil || len(rows) != 1 || rows[0] != SourceCodexWrapperPrivate {
			t.Fatal(rows, err)
		}
		if rows, err := tel.NativeRows(); err != nil || len(rows) != 1 || rows[0].Executions != int64(n) || rows[0].Saved() != int64(-6*n) {
			t.Fatal(rows, err)
		}
		tel.Close()
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(a, alias); err == nil {
		rows, err := ReadAccountingNative(alias, a)
		if err != nil || len(rows) != 1 || rows[0].Input != 10 {
			t.Fatal(rows, err)
		}
	}
}
