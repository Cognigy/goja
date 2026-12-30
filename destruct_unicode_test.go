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

// JSON.stringify returns a new string on each call, so equal names must be matched by content, not identity.
func TestProxyDuplicateImportedNames(t *testing.T) {
	const SCRIPT = `
	const proxy = new Proxy({}, {ownKeys: () => [JSON.stringify("ü"), JSON.stringify("ü")]});
	assert.throws(TypeError, () => Reflect.ownKeys(proxy));
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

func TestObjectRestExcludesImportedName(t *testing.T) {
	const SCRIPT = `
	const name = () => JSON.stringify("ü".repeat(20));
	const source = new Proxy({}, {
		ownKeys: () => [name(), "kept"],
		getOwnPropertyDescriptor: () => ({value: 1, enumerable: true, configurable: true}),
		get: () => 1,
	});
	const {[name()]: excluded, ...rest} = source;
	assert.sameValue(JSON.stringify(rest), '{"kept":1}');
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}
