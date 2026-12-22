package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateReceipt(t *testing.T) {
	var r validation
	r.Gates = map[string]bool{"race": true, "fidelity": true, "savings": true, "replay": true, "parity": true, "latency": true}
	r.Fast = fingerprint{strings.Repeat("1", 64), strings.Repeat("a", 64), strings.Repeat("e", 64)}
	r.Race.Binary, r.LLM.Binary, r.Latency.Binary = r.Fast.Binary, r.Fast.Binary, r.Fast.Binary
	r.Replay.Validation = r.Fast
	check := func(want bool) {
		t.Helper()
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		_, err = validateReceipt(data)
		if (err == nil) != want {
			t.Fatalf("unexpected decision %v", err)
		}
	}
	check(true)
	for name := range r.Gates {
		r.Gates[name] = false
		check(false)
		r.Gates[name] = true
	}
	for _, field := range []*string{&r.Fast.Binary, &r.Race.Binary, &r.Latency.Binary, &r.LLM.Binary, &r.Replay.Validation.Binary, &r.Replay.Validation.Legacy, &r.Replay.Validation.Adapter} {
		before := *field
		*field = strings.Repeat("f", 64)
		check(false)
		*field = before
	}
	r.Fast, r.Replay.Validation = fingerprint{}, fingerprint{}
	check(false)
}
