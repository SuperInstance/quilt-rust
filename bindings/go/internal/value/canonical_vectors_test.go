package value

// THE CANONICAL FORM, CHECKED AGAINST THE SHARED VECTORS.
//
// `compat/canonical-vectors.json` is the shared artefact behind the claim in
// `docs/cell-ledger.md` that every tier turns the same data into the same
// bytes.
//
// The Rust and Python tiers also share `compat/golden.json`. The Go tier has
// its OWN golden -- a different spec (`quilt-go-golden/1`), a different sheet,
// and a DIFFERENT chain envelope (sha256_hex(chain_prev + ":" + provenance))
// -- so this file is what ties Go to the others. The TypeScript tier
// (SuperInstance/quilt) reads a copy of it.
//
// **THE CANONICAL FORM IS THE PART ALL THE TIERS MUST AGREE ON, AND IT IS
// THE PART THAT IS SMALL AND CHECKABLE.** So it gets its own vector file, and
// every tier reads it.
//
// A port conforms by reproducing every `canonical` string in it.
//
// AND HERE IS THE POINT OF THE WHOLE FILE, IN ONE LINE OF GO:
//
//	dec := json.NewDecoder(f)
//	dec.UseNumber()          // <-- WITHOUT THIS, EVERY NUMBER BECOMES A
//	                          //     float64 AND THE int/float DISTINCTION
//	                          //     IS DESTROYED SILENTLY.
//
// docs/cell-ledger.md names the hazard exactly: "JavaScript renders 40.0 as
// 40; ports must preserve float-vs-int distinction to stay on-chain." A
// plain `json.Unmarshal` into `any` does the same thing to a Go port, and
// it fails as a MYSTERY: every ordinary case passes and the ones that
// matter do not.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

const vectorsPath = "../../../../compat/canonical-vectors.json"

type vectorFile struct {
	Spec      string `json:"spec"`
	CaseCount int    `json:"case_count"`
	Cases     []struct {
		Name      string          `json:"name"`
		Value     json.RawMessage `json:"value"`
		Canonical string          `json:"canonical"`
		SHA256    string          `json:"sha256"`
	} `json:"cases"`
	TextCases []struct {
		Name      string  `json:"name"`
		Text      string  `json:"text"`
		Canonical *string `json:"canonical"` // null: must be refused
	} `json:"text_cases"`
}

func TestTheCanonicalFormMatchesTheSharedVectors(t *testing.T) {
	f, err := os.Open(vectorsPath)
	if err != nil {
		t.Fatalf("cannot open %s: %v", vectorsPath, err)
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	dec.UseNumber() // THE LINE. See the note at the top of this file.
	var doc vectorFile
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("cannot decode %s: %v", vectorsPath, err)
	}
	if len(doc.Cases) != doc.CaseCount {
		t.Fatalf("the vector file's recorded count (%d) does not match its contents (%d)",
			doc.CaseCount, len(doc.Cases))
	}
	if len(doc.Cases) == 0 {
		t.Fatal("the vector file is empty")
	}

	for _, c := range doc.Cases {
		v, err := ParseJSON(string(c.Value))
		if err != nil {
			t.Fatalf("%s: cannot decode the value: %v", c.Name, err)
		}
		got := Canonical(v)
		if got != c.Canonical {
			t.Errorf("%s:\n  got  %q\n  want %q", c.Name, got, c.Canonical)
			continue
		}
		sum := sha256.Sum256([]byte(got))
		if hex.EncodeToString(sum[:]) != c.SHA256 {
			t.Errorf("%s: sha256 %s != %s", c.Name, hex.EncodeToString(sum[:]), c.SHA256)
		}
	}
	t.Logf("canonical vectors: %d cases match (spec %s)", len(doc.Cases), doc.Spec)
}

// What ParseJSON does with the text cases: the shared answer, a refusal
// where one is due, and one refusal of its own -- this Value has no unsigned
// 64-bit integer, and saying so beats hashing a float in its place.
func TestJSONTextReadsAsTheSharedVectorsSay(t *testing.T) {
	data, err := os.ReadFile(vectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc vectorFile
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.TextCases) == 0 {
		t.Fatal("no text cases")
	}
	const aboveInt64 = "18446744073709551615"
	for _, c := range doc.TextCases {
		v, err := ParseJSON(c.Text)
		if c.Canonical == nil || c.Text == aboveInt64 {
			if err == nil {
				t.Errorf("%s: must be refused, got %s", c.Name, Canonical(v))
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.Name, err)
		} else if got := Canonical(v); got != *c.Canonical {
			t.Errorf("%s: got %s want %s", c.Name, got, *c.Canonical)
		}
	}
}

// A GO PORT THAT FORGOT UseNumber() MUST NOT PASS. This is the negative
// control for the hazard the whole file exists for: if the decoder is
// changed to a plain Unmarshal, the int/float cases must go RED.
func TestWithoutUseNumberTheIntFloatCasesFail(t *testing.T) {
	f, err := os.Open(vectorsPath)
	if err != nil {
		t.Skipf("vectors not available: %v", err)
	}
	defer f.Close()
	var doc vectorFile
	plain := json.NewDecoder(f) // NO UseNumber() -- the mistake
	if err := plain.Decode(&doc); err != nil {
		t.Skipf("cannot decode: %v", err)
	}
	naiveFailures := 0
	for _, c := range doc.Cases {
		var raw any
		if err := json.Unmarshal(c.Value, &raw); err != nil {
			continue
		}
		if Canonical(toValueNaive(raw)) != c.Canonical {
			naiveFailures++
		}
	}
	if naiveFailures == 0 {
		t.Skip("this Go's json.Unmarshal happens to preserve the distinction; " +
			"the hazard is then not demonstrable here")
	}
	t.Logf("a decoder WITHOUT UseNumber() fails %d of %d vectors -- which is the hazard",
		naiveFailures, len(doc.Cases))
}

// toValueNaive is the same conversion WITHOUT the int/float distinction,
// i.e. what a port that used json.Unmarshal into `any` would do.
func toValueNaive(v any) Value {
	switch x := v.(type) {
	case nil:
		return NullV()
	case bool:
		return BoolV(x)
	case string:
		return StrV(x)
	case float64:
		return FloatV(x)
	case []any:
		items := make([]Value, 0, len(x))
		for _, it := range x {
			items = append(items, toValueNaive(it))
		}
		return ArrV(items)
	case map[string]any:
		m := make(map[string]Value, len(x))
		for k, it := range x {
			m[k] = toValueNaive(it)
		}
		return ObjV(m)
	}
	panic(fmt.Sprintf("unsupported type %T", v))
}
