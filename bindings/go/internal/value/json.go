package value

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ParseJSON parses JSON text for hashing, keeping the int/float distinction
// that a plain json.Unmarshal into any destroys, and refusing numbers it
// cannot carry faithfully:
//
//   - 40 is an Int and 40.0 a Float; -0 is the Float -0.0, since no integer
//     has a sign on zero;
//   - an integer outside int64 is an error. The other tiers share the range
//     up to u64::MAX; this Value holds int64 only, so it stops earlier. It
//     never turns a large integer into a float, which would hash differently;
//   - a float too large for a float64 is an error.
func ParseJSON(text string) (Value, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber() // without this every number is a float64 already
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return Value{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return Value{}, fmt.Errorf("text after the JSON value")
	}
	return fromJSON(raw)
}

func fromJSON(raw any) (Value, error) {
	switch x := raw.(type) {
	case nil:
		return NullV(), nil
	case bool:
		return BoolV(x), nil
	case string:
		return StrV(x), nil
	case json.Number:
		s := x.String()
		if s == "-0" || strings.ContainsAny(s, ".eE") {
			f, err := strconv.ParseFloat(s, 64)
			return FloatV(f), err
		}
		i, err := strconv.ParseInt(s, 10, 64)
		return IntV(i), err
	case []any:
		items := make([]Value, len(x))
		for i, it := range x {
			v, err := fromJSON(it)
			if err != nil {
				return Value{}, err
			}
			items[i] = v
		}
		return ArrV(items), nil
	case map[string]any:
		m := make(map[string]Value, len(x))
		for k, it := range x {
			v, err := fromJSON(it)
			if err != nil {
				return Value{}, err
			}
			m[k] = v
		}
		return ObjV(m), nil
	}
	return Value{}, fmt.Errorf("unsupported JSON type %T", raw)
}
