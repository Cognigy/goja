package goja

import (
	"runtime"
	"strings"
	"testing"
)

func TestMarshalJSONWithLimit(t *testing.T) {
	const limit = 1 << 10

	for name, tc := range map[string]struct {
		script string
		fits   bool
	}{
		"small object":      {`({a: [1, "b", null], t: new Uint8Array(3)})`, true},
		"long string":       {`"a".repeat(2000)`, false},
		"nested string":     {`({a: "a".repeat(2000)})`, false},
		"escaped string":    {`"\u0001".repeat(500)`, false},
		"long key":          {`({["k".repeat(2000)]: 1})`, false},
		"many elements":     {`new Array(2000).fill(1)`, false},
		"huge sparse array": {`var a = []; a.length = 4e9; a`, false},
		"large typed array": {`new Uint8Array(1000)`, false},
		// {"0":0,...} of 100 elements is 691 bytes, which fits alone but not after the string
		"typed array":              {`new Uint8Array(100)`, true},
		"typed array after output": {`["a".repeat(400), new Uint8Array(100)]`, false},
		"exactly at limit":         {`"a".repeat(1022)`, true},
		"one over the limit":       {`"a".repeat(1023)`, false},
	} {
		t.Run(name, func(t *testing.T) {
			r := New()
			v, err := r.RunString(tc.script)
			if err != nil {
				t.Fatal(err)
			}

			b, err := r.MarshalJSONWithLimit(v, limit, nil)

			if tc.fits && (err != nil || len(b) == 0 || len(b) > limit) {
				t.Fatalf("got %d bytes, error %v", len(b), err)
			}
			if !tc.fits && (err == nil || !strings.HasPrefix(err.Error(), "RangeError: JSON output is larger")) {
				t.Fatalf("got %d bytes, error %v", len(b), err)
			}
		})
	}
}

func TestMarshalJSONWithLimitRejectsTypedArrayBeforeListingKeys(t *testing.T) {
	r := New()
	v, err := r.RunString(`new Uint8Array(64 << 20)`)
	if err != nil {
		t.Fatal(err)
	}

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err = r.MarshalJSONWithLimit(v, 16<<20, nil)
	runtime.ReadMemStats(&after)

	if err == nil {
		t.Fatal("expected an error")
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 1<<20 {
		t.Fatalf("allocated %d bytes to reject the array", allocated)
	}
}

func TestMarshalJSONWithLimitRejectsBeforeBuilding(t *testing.T) {
	for name, script := range map[string]string{
		"a long string":           `"a".repeat(64 << 20)`,
		"a long key":              `({["a".repeat(64 << 20)]: 1})`,
		"a proxied typed array":   `new Proxy(new Uint8Array(8 << 20), {})`,
		"a proxied String object": `new Proxy(new String("a".repeat(8 << 20)), {})`,
		"a twice proxied one":     `new Proxy(new Proxy(new Uint8Array(8 << 20), {}), {})`,
	} {
		t.Run(name, func(t *testing.T) {
			r := New()
			v, err := r.RunString(script)
			if err != nil {
				t.Fatal(err)
			}

			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err = r.MarshalJSONWithLimit(v, 1<<20, nil)
			runtime.ReadMemStats(&after)

			if err == nil {
				t.Fatal("expected an error")
			}
			if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 1<<20 {
				t.Fatalf("allocated %d bytes to reject it", allocated)
			}
		})
	}
}

func TestMarshalJSONWithLimitReplacerRunsQueuedJobs(t *testing.T) {
	r := New()
	v, err := r.RunString(`var x = 0; ({toJSON() { Promise.resolve().then(() => { x = 1 }); return 1 }})`)
	if err != nil {
		t.Fatal(err)
	}

	_, err = r.MarshalJSONWithLimit(v, 1<<10, func(v Value) Value { return v })

	if err != nil || r.Get("x").ToInteger() != 1 {
		t.Fatalf("x = %v, error %v", r.Get("x"), err)
	}
}

func TestMinTypedArrayJSONLength(t *testing.T) {
	r := New()
	for _, n := range []int{1, 9, 10, 11, 100, 101, 1234, 100001} {
		v, err := r.RunString(`new Uint8Array(` + Value(intToValue(int64(n))).String() + `)`)
		if err != nil {
			t.Fatal(err)
		}
		b, err := r.MarshalJSONWithLimit(v, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := minTypedArrayJSONLength(n); got != int64(len(b)) {
			t.Fatalf("n=%d: got %d, JSON is %d bytes", n, got, len(b))
		}
	}
}

func TestMarshalJSONWithLimitReplacer(t *testing.T) {
	r := New()
	v, err := r.RunString(`({a: "x", f: function() {}})`)
	if err != nil {
		t.Fatal(err)
	}

	b, err := r.MarshalJSONWithLimit(v, 1<<10, func(v Value) Value {
		if s, ok := v.(String); ok {
			return asciiString(s.String() + "y")
		}
		return v
	})

	if err != nil || string(b) != `{"a":"xy"}` {
		t.Fatalf("got %s, error %v", b, err)
	}
	if b, err := r.MarshalJSONWithLimit(_undefined, 1<<10, nil); b != nil || err != nil {
		t.Fatalf("got %s, error %v", b, err)
	}
}

func TestJSONStringifyOfAScriptIsNotLimited(t *testing.T) {
	v, err := New().RunString(`JSON.stringify("a".repeat(32 << 20)).length`)
	if err != nil || v.ToInteger() != 32<<20+2 {
		t.Fatalf("got %v, error %v", v, err)
	}
}

func TestMarshalJSONWithLimitRejectsNegativeLimit(t *testing.T) {
	r := New()
	v, err := r.RunString(`var x = 0; ({get a() { x = 1; return 1 }})`)
	if err != nil {
		t.Fatal(err)
	}

	_, err = r.MarshalJSONWithLimit(v, -1, nil)

	if err == nil || r.Get("x").ToInteger() != 0 {
		t.Fatalf("x = %v, error %v", r.Get("x"), err)
	}
}

type longMarshaler struct{}

func (longMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`"` + strings.Repeat("a", 4<<20) + `"`), nil
}

func TestMarshalJSONWithLimitChecksBeforeCopying(t *testing.T) {
	for name, tc := range map[string]struct {
		value func(r *Runtime) Value
		// the most the export may allocate before it gives up
		allocated uint64
	}{
		// the marshaler's own 4 MiB, and no second copy of it
		"a Go marshaler":        {func(r *Runtime) Value { return r.ToValue(longMarshaler{}) }, 9 << 20},
		"a non-ASCII Go string": {func(r *Runtime) Value { return r.ToValue(strings.Repeat("ü", 4<<20)) }, 1 << 20},
		"a string that grows when escaped": {func(r *Runtime) Value {
			return r.ToValue(strings.Repeat("\x01", 1<<20))
		}, 9 << 20},
	} {
		t.Run(name, func(t *testing.T) {
			r := New()
			v := tc.value(r)

			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err := r.MarshalJSONWithLimit(v, 1<<20, nil)
			runtime.ReadMemStats(&after)

			if err == nil {
				t.Fatal("expected an error")
			}
			if allocated := after.TotalAlloc - before.TotalAlloc; allocated > tc.allocated {
				t.Fatalf("allocated %d bytes before failing", allocated)
			}
		})
	}
}

func TestMinTypedArrayJSONLengthDoesNotOverflow(t *testing.T) {
	if got := minTypedArrayJSONLength(1<<31 - 1); got <= 1<<32 {
		t.Fatalf("got %d", got)
	}
}

func TestMarshalJSONWithLimitTypedArrayExactlyAtLimit(t *testing.T) {
	r := New()
	v, err := r.RunString(`new Uint8Array(100)`)
	if err != nil {
		t.Fatal(err)
	}

	exact := int(minTypedArrayJSONLength(100))

	if b, err := r.MarshalJSONWithLimit(v, exact, nil); err != nil || len(b) != exact {
		t.Fatalf("got %d bytes, error %v", len(b), err)
	}
}
