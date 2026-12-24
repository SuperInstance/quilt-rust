package ledger

import (
	"encoding/json"
	"os"
	"testing"

	"quilt-go/internal/value"
)

// This package keeps its own chain envelope (see the package doc), so it does
// not WRITE the quilt-cell-ledger/1 entries that Rust and Python do. The
// canonical form is shared, though, and that is enough to CHECK them: this
// recomputes every seal and link of the ledgers stored in compat/golden.json,
// including the entries that are scored against null.
func TestTheSealsOfTheRustLedgersRecomputeHere(t *testing.T) {
	data, err := os.ReadFile("../../../../compat/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		NullPrior struct {
			Transcripts []struct {
				Name   string          `json:"name"`
				Ledger json.RawMessage `json:"ledger"`
			} `json:"transcripts"`
		} `json:"op_e_null_prior"`
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.NullPrior.Transcripts) == 0 {
		t.Fatal("no stored ledgers")
	}
	for _, tr := range golden.NullPrior.Transcripts {
		parsed, err := value.ParseJSON(string(tr.Ledger))
		if err != nil {
			t.Fatalf("%s: %v", tr.Name, err)
		}
		head := Hash(value.Canonical(value.ObjV(map[string]value.Value{
			"kind":       value.StrV("quilt-cell-ledger/1"),
			"cell_id":    parsed.O["cell_id"],
			"genesis":    parsed.O["genesis"],
			"genesis_ts": parsed.O["genesis_ts"],
		})))
		for i, entry := range parsed.O["entries"].A {
			hash := entry.O["hash"].S
			delete(entry.O, "hash")
			if got := entry.O["prev_hash"].S; got != head {
				t.Errorf("%s: entry %d links to %s, want %s", tr.Name, i+1, got, head)
			}
			if got := Hash(value.Canonical(entry)); got != hash {
				t.Errorf("%s: entry %d seal %s, want %s", tr.Name, i+1, got, hash)
			}
			head = hash
		}
	}
}
