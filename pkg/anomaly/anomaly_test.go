package anomaly

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAnomalyStructure(t *testing.T) {
	a := Anomaly{
		Timestamp: time.Now(),
		Reason:    "test reason",
		Severity:  "warning",
	}
	if a.Severity != "warning" {
		t.Error("expected warning severity")
	}
}

func TestAuditOverseerLogs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".overseer", "vault", "nested")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	data := ""
	for _, sample := range []struct{ stamp, text string }{
		{now.Format(time.RFC3339), "I am sorry, internal error"},
		{now.Format(time.DateTime), "I cannot fulfill the request"},
		{now.Format(time.DateTime), "Ready"},
		{now.Add(-48 * time.Hour).Format(time.RFC3339), "internal error"},
		{"unparseable", "internal error"},
	} {
		data += fmt.Sprintf(`{"timestamp":%q,"service_name":"demo","model_name":"sample","prompt":"hello","response":%q}`+"\n", sample.stamp, sample.text)
	}
	if err := os.WriteFile(filepath.Join(dir, "stream.jsonl"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "unrelated.log"), []byte("invalid ignored"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := AuditOverseerLogs(time.Hour)
	if err != nil || len(got) != 2 {
		t.Fatalf("found %v: %v", got, err)
	}
	for _, row := range got {
		if !row.Timestamp.Equal(now) || row.Project != "demo" || row.Prompt != "hello" || row.Model != "sample" || row.Severity != "warning" {
			t.Fatalf("incorrect row: %+v", row)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.jsonl"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := AuditOverseerLogs(time.Hour); err == nil {
		t.Fatal("malformed capture ignored")
	}
}
