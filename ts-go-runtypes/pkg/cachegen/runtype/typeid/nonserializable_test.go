package typeid_test

import (
	"slices"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// "Not data" is decided two ways now, and neither is a list of names to keep up
// with. A type declared inside the bundled standard library is not data, whatever
// it is called. A type carrying the `ArrayBufferView` member shape is binary,
// wherever it was declared, which is what catches Node's `Buffer` and a user's
// own typed-array subclass. These tests pin both, plus the two places the rules
// must NOT reach: a class that merely extends a lib type is still the author's
// data, and a file the author called `lib.d.ts` is still the author's code.
// Getting any of it wrong is silent — the type still resolves, it is just
// classified as the wrong kind of value.

// TestNonSerializable_BaseMatchNeedsNoName — binary is recognised without a
// name. None of these appear in any list: the views match the `ArrayBufferView`
// member shape, and a raw-buffer subclass matches through what it extends.
func TestNonSerializable_BaseMatchNeedsNoName(t *testing.T) {
	for _, fixture := range []struct {
		label   string
		source  string
		builtin string
	}{
		{"Node's Buffer", nodeBufferDTS + `import {getRunTypeId} from '@mionjs/run-types';
export const id = getRunTypeId<Buffer>();
`, "Uint8Array"},
		{"a user typed-array subclass", `import {getRunTypeId} from '@mionjs/run-types';
class MyBytes extends Uint8Array {}
export const id = getRunTypeId<MyBytes>();
`, "Uint8Array"},
		{"a deeper typed-array subclass", `import {getRunTypeId} from '@mionjs/run-types';
class MyBytes extends Uint8Array {}
class TaggedBytes extends MyBytes {}
export const id = getRunTypeId<TaggedBytes>();
`, "Uint8Array"},
	} {
		root := rootUnderLib(t, "esnext", fixture.source)
		if root.SubKind != reflection.SubKindNonSerializable {
			t.Errorf("%s: expected SubKindNonSerializable, got %d", fixture.label, root.SubKind)
			continue
		}
		// The classRef must name a REAL global — the emitter writes
		// `classType = globalThis.<this>`, so a subclass's own name would be
		// undefined at runtime.
		if root.ClassRef == nil || root.ClassRef.Builtin != fixture.builtin {
			t.Errorf("%s: expected builtin %q, got %+v", fixture.label, fixture.builtin, root.ClassRef)
		}
	}
}

// TestNonSerializable_ErrorSubclassStaysAClass is the guard that shaped the
// split. `class RpcError extends Error` is real, serialisable model data that
// mion round-trips through registerClassSerializer. If inheriting from `Error`
// made a type non-serialisable, every such class would silently stop being
// data — a far worse break than the one the base rule fixes.
func TestNonSerializable_ErrorSubclassStaysAClass(t *testing.T) {
	root := rootUnderLib(t, "esnext", `import {getRunTypeId} from '@mionjs/run-types';
class RpcError extends Error {
  constructor(readonly statusCode: number, message: string) {super(message);}
}
export const id = getRunTypeId<RpcError>();
`)
	if root.SubKind == reflection.SubKindNonSerializable {
		t.Fatal("a class extending Error must stay a normal class, not become non-serialisable")
	}
	if root.ClassRef == nil || root.ClassRef.Name != "RpcError" {
		t.Fatalf("expected a name-keyed classRef for RpcError, got %+v", root.ClassRef)
	}
}

// TestNonSerializable_MapIsNotAWeakMap — the other reason WeakMap/WeakSet are
// exact-only: a real Map is structurally assignable to a WeakMap, so a rule
// looser than exact naming would wrongly strip Map and Set.
func TestNonSerializable_MapIsNotAWeakMap(t *testing.T) {
	root := rootUnderLib(t, "esnext", `import {getRunTypeId} from '@mionjs/run-types';
export const id = getRunTypeId<Map<string, number>>();
`)
	if root.SubKind != reflection.SubKindMap {
		t.Fatalf("Map must stay a Map, got subKind %d", root.SubKind)
	}
}

// TestNonSerializable_SubclassesKeepDistinctIds — the classRef collapses onto
// the shared base, but the ID must not: two subclasses are two types, and one
// shared cache entry would print one's arguments for the other.
func TestNonSerializable_SubclassesKeepDistinctIds(t *testing.T) {
	first := rootUnderLib(t, "esnext", `import {getRunTypeId} from '@mionjs/run-types';
class Alpha extends Uint8Array {}
export const id = getRunTypeId<Alpha>();
`)
	second := rootUnderLib(t, "esnext", `import {getRunTypeId} from '@mionjs/run-types';
class Beta extends Uint8Array {}
export const id = getRunTypeId<Beta>();
`)
	if first.ID == second.ID {
		t.Fatalf("two Uint8Array subclasses must not share a cache entry, both got %q", first.ID)
	}
}

// TestNonSerializable_FormEquivalence — marker coverage rule: a base-matched
// type reached through the VALUE lands on the static form's entry.
func TestNonSerializable_FormEquivalence(t *testing.T) {
	static := rootUnderLib(t, "esnext", nodeBufferDTS+`import {getRunTypeId} from '@mionjs/run-types';
export const id = getRunTypeId<{blob: Buffer}>();
`)
	reflected := rootUnderLib(t, "esnext", nodeBufferDTS+`import {getRunTypeId} from '@mionjs/run-types';
declare const row: {blob: Buffer};
export const id = getRunTypeId(row);
`)
	if static.ID != reflected.ID {
		t.Fatalf("static and value-first forms must share an id: %q vs %q", static.ID, reflected.ID)
	}
}

// TestPromiseLikeResolvesLikePromise — `Promise` matched by name and
// `PromiseLike` did not, so a PromiseLike field was walked as an ordinary
// interface and its `then<U, V>(): PromiseLike<U | V>` re-instantiated itself
// at every level, halting the build. Both are thenables, both project to
// KindPromise, and every emitter strips them (a promise is not data).
func TestPromiseLikeResolvesLikePromise(t *testing.T) {
	for _, spelling := range []string{"Promise<string>", "PromiseLike<string>"} {
		root := rootUnderLib(t, "esnext", `import {getRunTypeId} from '@mionjs/run-types';
export const id = getRunTypeId<{a: number; p: `+spelling+`}>();
`)
		if len(root.Children) != 2 {
			t.Fatalf("%s: expected both properties projected, got %d", spelling, len(root.Children))
		}
	}
}

// TestPromiseLike_FormEquivalence — marker coverage rule, paired call shapes.
func TestPromiseLike_FormEquivalence(t *testing.T) {
	static := rootUnderLib(t, "esnext", `import {getRunTypeId} from '@mionjs/run-types';
export const id = getRunTypeId<{p: PromiseLike<string>}>();
`)
	reflected := rootUnderLib(t, "esnext", `import {getRunTypeId} from '@mionjs/run-types';
declare const row: {p: PromiseLike<string>};
export const id = getRunTypeId(row);
`)
	if static.ID != reflected.ID {
		t.Fatalf("static and value-first forms must share an id: %q vs %q", static.ID, reflected.ID)
	}
}

// TestNonSerializable_LibSpiralIsTakenWholeNotWalked — the inversion pin.
//
// A standard-library type that re-instantiates itself used to reach the walk
// backstop and halt the build, which needed its own diagnostic to say "this gap
// is ours, not yours". The projection no longer walks a lib-declared type at
// all, so such a type cannot reach the backstop: it is taken whole and the build
// proceeds, and the diagnostic is gone with the failure mode. The fixture
// directory is STAGED as the standard library, because no shipping lib type can
// demonstrate this any more, which is the point.
func TestNonSerializable_LibSpiralIsTakenWholeNotWalked(t *testing.T) {
	cwd := tspath.NormalizePath(t.TempDir())
	defer typeid.SetBundledLibPrefixForTest(cwd)()

	staged := map[string]string{
		"lib.fixture.iterator.d.ts": `interface LibSpiral<T> {
  chain<U>(fn: (value: T) => U): LibSpiral<U>;
}
`,
	}
	res, response := scanUnderLibIn(t, cwd, "esnext", "", `import {getRunTypeId} from '@mionjs/run-types';
export const id = getRunTypeId<LibSpiral<string>>();
`, staged)
	codes := make([]string, 0, len(response.Diagnostics))
	for _, diagnostic := range response.Diagnostics {
		codes = append(codes, diagnostic.Code)
	}
	if len(response.Sites) != 1 {
		t.Fatalf("a lib type is taken whole, so the spiral never happens: got %d sites, %v", len(response.Sites), codes)
	}
	if slices.Contains(codes, "marker-type-too-deep") || slices.Contains(codes, "marker-self-instantiating-generic") {
		t.Errorf("the walk must never have descended into the lib type, got %v", codes)
	}
	// Taken whole, not merely surviving: no children, and tagged as non-data.
	var root *reflection.RunType
	for _, node := range res.Dispatch(protocol.Request{Op: protocol.OpDump}).RunTypes {
		if node.ID == response.Sites[0].ID {
			root = node
		}
	}
	if root == nil {
		t.Fatal("the site id must be in the dump")
	}
	if root.SubKind != reflection.SubKindNonSerializable {
		t.Fatalf("a lib-declared type must project atomically, got subKind %d", root.SubKind)
	}
	if len(root.Children) != 0 {
		t.Fatalf("its members must never be walked, got %d", len(root.Children))
	}
}

// TestNonSerializable_UserLibDtsIsNotOurGap — the pin that matters most to the
// inversion. "Not data" now keys on a declaration living inside the BUNDLED
// standard library, so a basename test alone (`lib.` + `.d.ts`) would swallow a
// consumer's own `src/lib.d.ts` and silently stop reflecting types they wrote.
// The author's own type stays data, and a spiral in it still gets marker-self-instantiating-generic's
// actionable advice.
func TestNonSerializable_UserLibDtsIsNotOurGap(t *testing.T) {
	_, response := scanUnderLibWith(t, "esnext", `import {getRunTypeId} from '@mionjs/run-types';
export const id = getRunTypeId<{feed: MySpiral<string>}>();
`, map[string]string{
		"lib.d.ts": `interface MySpiral<T> {chain<U>(fn: (value: T) => U): MySpiral<U>;}` + "\n",
	})
	codes := make([]string, 0, len(response.Diagnostics))
	for _, diagnostic := range response.Diagnostics {
		codes = append(codes, diagnostic.Code)
	}
	if !slices.Contains(codes, "marker-self-instantiating-generic") {
		t.Fatalf("expected marker-self-instantiating-generic's actionable advice for the author's own type, got %v", codes)
	}
}

// TestNonSerializable_IteratorSubclassKeepsItsData — the line between "this IS
// binary" and "this merely behaves like a lib type". Carrying the
// `ArrayBufferView` shape says the value IS bytes; extending `Iterator` is just
// how a data type becomes iterable, so the author's own fields must survive.
// An earlier attempt matched the iterator family through heritage and silently
// stripped them, which is the regression this pins.
func TestNonSerializable_IteratorSubclassKeepsItsData(t *testing.T) {
	root := rootUnderLib(t, "esnext", `import {getRunTypeId} from '@mionjs/run-types';
interface PagedCursor<T> extends Iterator<T> {total: number; pageSize: number}
export const id = getRunTypeId<PagedCursor<string>>();
`)
	if root.SubKind == reflection.SubKindNonSerializable {
		t.Fatal("a user type that merely extends Iterator must keep being data")
	}
	if len(root.Children) == 0 {
		t.Fatal("its own properties must survive the projection")
	}
}

// TestNonSerializable_OwnTypeKeepsMarkerSelfInstantiatingGeneric — the other side of the split: a
// self-instantiating generic the author actually wrote still gets marker-self-instantiating-generic, whose
// advice they can act on.
func TestNonSerializable_OwnTypeKeepsMarkerSelfInstantiatingGeneric(t *testing.T) {
	_, response := scanUnderLib(t, "esnext", `import {getRunTypeId} from '@mionjs/run-types';
interface Iter<T> {map<U>(fn: (x: T) => U): Iter<U>}
export const id = getRunTypeId<Iter<string>>();
`)
	codes := make([]string, 0, len(response.Diagnostics))
	for _, diagnostic := range response.Diagnostics {
		codes = append(codes, diagnostic.Code)
	}
	if !slices.Contains(codes, "marker-self-instantiating-generic") {
		t.Fatalf("a type the author wrote must keep marker-self-instantiating-generic, got %v", codes)
	}
}

const binaryHeader = `import {getRunTypeId} from '@mionjs/run-types';
class Bytes extends Uint8Array {}
class Raw extends ArrayBuffer {}
interface View<B> {readonly buffer: B; readonly byteLength: number; readonly byteOffset: number}
interface PackageBytes extends View<ArrayBuffer> {[index: number]: number; length: number}
interface Pair<B extends ArrayBuffer> {view: View<B>}
class Own {buffer = 'x'; byteLength = 1; byteOffset = 2}
class Reader {private buffer = new ArrayBuffer(1); byteLength = 1; byteOffset = 2}
`

var binaryViews = []string{
	"Int8Array", "Uint8Array", "Uint8ClampedArray", "Int16Array", "Uint16Array", "Int32Array", "Uint32Array", "Float32Array",
	"Float64Array", "DataView", "ArrayBufferView", "Bytes", "PackageBytes", "View<ArrayBuffer>", "View<Raw>", "View<any>",
	"Readonly<Uint8Array>", "Pair<ArrayBuffer>['view']",
}

// What a lib later than es2015 declares.
var newBinaryViews = []string{
	"BigInt64Array", "BigUint64Array", "Float16Array", "Uint8Array<ArrayBuffer>", "Uint8Array<SharedArrayBuffer>",
	"DataView<ArrayBuffer>", "View<SharedArrayBuffer>", "View<ArrayBuffer | SharedArrayBuffer>", "View<ArrayBufferLike>",
}

var notBinary = []string{
	"View<string>", "View<ArrayBuffer | string>", "View<{size: number}>", "Own", "Reader", "Partial<Uint8Array>",
	"{buffer?: ArrayBuffer; byteLength: number; byteOffset: number}", "{buffer: ArrayBuffer; byteLength: string; byteOffset: number}",
	"{buffer: ArrayBuffer; byteLength: number; byteOffset: bigint}", "{buffer: ArrayBuffer; byteLength: number}",
}

// binaryRoots resolves T through both call shapes and fails when they differ.
func binaryRoots(t *testing.T, lib, typeText string) *reflection.RunType {
	t.Helper()
	static := rootUnderLib(t, lib, binaryHeader+"export const id = getRunTypeId<"+typeText+">();\n")
	reflected := rootUnderLib(t, lib, binaryHeader+"declare const value: "+typeText+";\nexport const id = getRunTypeId(value);\n")
	if static.ID != reflected.ID {
		t.Errorf("%s on %s: the two call shapes differ, %q and %q", typeText, lib, static.ID, reflected.ID)
	}
	return static
}

func TestBinaryView_ReadByTheTypesOfItsMembers(t *testing.T) {
	check := func(lib string, typeTexts []string, want bool) {
		for _, typeText := range typeTexts {
			if got := binaryRoots(t, lib, typeText).SubKind == reflection.SubKindNonSerializable; got != want {
				t.Errorf("%s on %s: binary = %v, want %v", typeText, lib, got, want)
			}
		}
	}
	for _, lib := range []string{"es2015", "esnext"} {
		check(lib, binaryViews, true)
		check(lib, notBinary, false)
	}
	check("esnext", newBinaryViews, true)
}
