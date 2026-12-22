package telemetry

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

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
