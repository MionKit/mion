package runtype

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestVersionEmbedded_HashesDifferAcrossVersions — the same structural
// type, hashed by two Caches built under different constants.Version
// values, must produce different short hashes. This is the contract
// that lets the on-disk RT cache key by typeID without an extra
// per-version path component.
func TestVersionEmbedded_HashesDifferAcrossVersions(t *testing.T) {
	originalVersion := constants.Version
	t.Cleanup(func() { constants.Version = originalVersion })

	constants.Version = "v-test-A"
	cacheA := NewCache(nil, Options{})
	idA := cacheA.SerializeAtomicKind(reflection.KindString)

	constants.Version = "v-test-B"
	cacheB := NewCache(nil, Options{})
	idB := cacheB.SerializeAtomicKind(reflection.KindString)

	if idA == "" || idB == "" {
		t.Fatalf("expected non-empty ids, got %q / %q", idA, idB)
	}
	if idA == idB {
		t.Errorf("typeID stable across versions: both %q (version embedding broken)", idA)
	}
}

// TestCompositeKey_DiffersAcrossVersions — the emitted runtime cache key is the
// composite `<fnHash>_<typeId>`. Since operations.FnHashFor is now
// version-INDEPENDENT (operations.TestFnHash_StableAcrossVersions), the fnHash
// half is identical across versions; cross-version invalidation must therefore
// ride entirely on the typeId half. This asserts exactly that: the fnHash is
// stable while the composite key still moves across versions through its typeId.
func TestCompositeKey_DiffersAcrossVersions(t *testing.T) {
	originalVersion := constants.Version
	t.Cleanup(func() { constants.Version = originalVersion })

	constants.Version = "v-composite-A"
	fnHashA := operations.PlainHash("validate")
	cacheA := NewCache(nil, Options{})
	keyA := fnHashA + "_" + cacheA.SerializeAtomicKind(reflection.KindString)

	constants.Version = "v-composite-B"
	fnHashB := operations.PlainHash("validate")
	cacheB := NewCache(nil, Options{})
	keyB := fnHashB + "_" + cacheB.SerializeAtomicKind(reflection.KindString)

	if fnHashA != fnHashB {
		t.Errorf("fnHash half leaked the version: %q != %q (fnHash must be version-independent)", fnHashA, fnHashB)
	}
	if keyA == keyB {
		t.Errorf("composite key stable across versions: both %q (typeId half not invalidating)", keyA)
	}
}

// TestVersionEmbedded_IdempotentWithinVersion — within a single
// constants.Version, repeat serializations must still produce the
// same short hash (the idempotence invariant the disk cache relies on).
func TestVersionEmbedded_IdempotentWithinVersion(t *testing.T) {
	originalVersion := constants.Version
	t.Cleanup(func() { constants.Version = originalVersion })

	constants.Version = "v-idem-fixture"
	cache := NewCache(nil, Options{})
	first := cache.SerializeAtomicKind(reflection.KindString)
	second := cache.SerializeAtomicKind(reflection.KindString)
	if first == "" {
		t.Fatal("empty id")
	}
	if first != second {
		t.Errorf("non-idempotent typeID: first=%q second=%q", first, second)
	}
}

// TestStructuralForHash_Roundtrip — the reverse map the disk-cache
// layer relies on must return the unsalted structural id for every
// interned wire id, even though dict.Unique sees the version-salted
// form.
func TestStructuralForHash_Roundtrip(t *testing.T) {
	originalVersion := constants.Version
	t.Cleanup(func() { constants.Version = originalVersion })
	constants.Version = "v-roundtrip"

	cache := NewCache(nil, Options{})
	id := cache.SerializeAtomicKind(reflection.KindString)
	structural := cache.StructuralForHash(id)
	if structural == "" {
		t.Fatalf("StructuralForHash(%q) returned empty", id)
	}
	if back := cache.HashForStructural(structural); back != id {
		t.Errorf("HashForStructural roundtrip failed: %q → %q → %q", id, structural, back)
	}
	// Crucially: the structural string must NOT contain the version
	// prefix. The disk layer compares structural ids across builds, so
	// any version leakage here would break cross-version verification.
	if testContains(structural, constants.Version) {
		t.Errorf("structural id leaked version prefix: %q (Version=%q)", structural, constants.Version)
	}
}

// testContains is a local substring check kept here (instead of
// importing strings) so the file's import block stays minimal.
func testContains(haystack, needle string) bool {
	if needle == "" {
		return false
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}

// TestFixedTuples_SaltsEveryId — the fixedTuples wire moves every id, like a version bump, so the two modes never share
// an id, a cache entry or a build version; off keeps the plain version salt.
func TestFixedTuples_SaltsEveryId(t *testing.T) {
	originalVersion := constants.Version
	t.Cleanup(func() { constants.Version = originalVersion })
	constants.Version = "v-fixed-tuples"

	off := NewCache(nil, Options{}).SerializeAtomicKind(reflection.KindString)
	on := NewCache(nil, Options{FixedTuples: true}).SerializeAtomicKind(reflection.KindString)
	if off == on {
		t.Errorf("fixedTuples on and off share the id %q", off)
	}
	if again := NewCache(nil, Options{FixedTuples: true}).SerializeAtomicKind(reflection.KindString); again != on {
		t.Errorf("fixedTuples id not stable: %q then %q", on, again)
	}
	if versionSalt(false) != constants.Version+"|" {
		t.Errorf("off must keep the plain version salt, got %q", versionSalt(false))
	}
}
