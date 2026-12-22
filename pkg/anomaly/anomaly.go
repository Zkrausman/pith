package anomaly

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Anomaly struct {
	Timestamp time.Time
	Project   string
	Reason    string
	Severity  string // warning, critical
	Prompt    string
	Response  string
	Model     string
}

// DetectUnusualConsumption flags executions that exceed the average token usage in Pith's local DB.
func DetectUnusualConsumption(db *sql.DB) ([]Anomaly, error) {
	simpleQuery := `
		SELECT id, original_tokens, (SELECT AVG(original_tokens) FROM executions) as avg_t
		FROM executions
		WHERE original_tokens > (SELECT AVG(original_tokens) * 2 FROM executions)
		AND timestamp > datetime('now', '-24 hours')
		ORDER BY timestamp DESC;
	`

	rows, err := db.Query(simpleQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var anomalies []Anomaly
	for rows.Next() {
		var id int64
		var tokens, avg float64
		if err := rows.Scan(&id, &tokens, &avg); err != nil {
			return nil, err
		}
		anomalies = append(anomalies, Anomaly{
			Reason:   fmt.Sprintf("Token consumption (%.0f) is significantly higher than 24h average (%.0f)", tokens, avg),
			Severity: "warning",
		})
	}

	return anomalies, nil
}

// AuditOverseerLogs streams JSONL directly so the CLI (including the hook)
// needs no native DuckDB runtime or C toolchain.
func AuditOverseerLogs(lookback time.Duration) ([]Anomaly, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	root := filepath.Join(home, ".overseer", "vault")
	since := time.Now().Add(-lookback)
	var found []Anomaly
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		dec := json.NewDecoder(f)
		for {
			var row struct {
				Timestamp        string
				Project          string `json:"service_name"`
				Model            string `json:"model_name"`
				Prompt, Response string
			}
			if err := dec.Decode(&row); err == io.EOF {
				return nil
			} else if err != nil {
				return err
			}
			stamp, err := time.Parse(time.RFC3339, row.Timestamp)
			if err != nil {
				stamp, err = time.Parse(time.DateTime, row.Timestamp)
			}
			if err != nil || !stamp.After(since) {
				continue
			}
			for _, m := range []string{"As an AI model", "I am sorry", "I cannot fulfill", "internal error"} {
				if strings.Contains(row.Response, m) {
					found = append(found, Anomaly{Timestamp: stamp, Project: row.Project, Model: row.Model, Prompt: row.Prompt, Response: row.Response, Reason: "Lazy or unhelpful response marker detected.", Severity: "warning"})
					break
				}
			}
		}
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load overseer vault: %w", err)
	}
	return found, nil
}
