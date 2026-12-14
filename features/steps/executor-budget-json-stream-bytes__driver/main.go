package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/KogenAI/kogen-executor/agent"
	"github.com/KogenAI/kogen-loop/sys"
)

type fixture struct {
	Encoding string
	Record   string
}

type observation [4]any

func classify(f fixture) (observation, error) {
	var record map[string]any
	switch f.Encoding {
	case "Unmarshal":
		if err := json.Unmarshal([]byte(f.Record), &record); err != nil {
			return observation{}, err
		}
	case "UseNumber", "int", "int64":
		decoder := json.NewDecoder(strings.NewReader(f.Record))
		decoder.UseNumber()
		if err := decoder.Decode(&record); err != nil {
			return observation{}, err
		}
		if f.Encoding != "UseNumber" {
			n, err := record["stream_bytes"].(json.Number).Int64()
			if err != nil {
				return observation{}, err
			}
			if f.Encoding == "int" {
				record["stream_bytes"] = int(n)
			} else {
				record["stream_bytes"] = n
			}
		}
	default:
		return observation{}, fmt.Errorf("got record encoding %q, want Unmarshal, UseNumber, int or int64", f.Encoding)
	}
	err := sys.Fail("provider", "unavailable", "ChatGPT response wait exceeded 10m0s", 4)
	err.ProviderFailure = map[string]any{"existing": "kept"}
	got := agent.ClassifyResponseFailure(err, agent.BuildReviewBudget, []map[string]any{record})
	failure, ok := got.(*sys.Error)
	if !ok || failure == nil {
		return observation{}, fmt.Errorf("got %T (%v), want a non-nil *sys.Error", got, got)
	}
	return observation{failure.Error(), failure.Exit, failure.ProviderFailure, fmt.Sprintf("%T", failure.ProviderFailure["stream_bytes"])}, nil
}

func run() error {
	var fixtures []fixture
	if err := json.NewDecoder(os.Stdin).Decode(&fixtures); err != nil {
		return err
	}
	results := make([]observation, 0, len(fixtures))
	for _, f := range fixtures {
		result, err := classify(f)
		if err != nil {
			return fmt.Errorf("classify %s %s: %w", f.Encoding, f.Record, err)
		}
		results = append(results, result)
	}
	return json.NewEncoder(os.Stdout).Encode(results)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
