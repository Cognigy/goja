package goja

import "testing"

// A non-ASCII name is not comparable in Go, so it cannot be a map key as a Value.
func TestObjectRestWithNonASCIINames(t *testing.T) {
	const SCRIPT = `
	const {a, ...rest} = {a: 1, "ü": 2};
	const {"ü": u, ...others} = {"ü": 3, b: 4};
	const key = "é";
	const {[key]: e, ...last} = JSON.parse('{"é": 5, "c": 6}');
	assert.sameValue(JSON.stringify([rest, u, others, e, last]), '[{"ü":2},3,{"b":4},5,{"c":6}]');
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}
