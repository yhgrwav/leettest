// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository
// for the full terms, including the restriction on selling the software.
// You may not use this file except in compliance with those terms.
//
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package metrics

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"strings"
	"testing"
)

func histogramsUnderTest() []Histogram {
	all := snapshotsUnderTest()
	return []Histogram{
		{KindMethod, "pkg.Svc/Get", all["censored tail"]},
		{KindMethod, "pkg.Svc/Get (call 2)", all["measured only"]},
		{KindMethod, "pkg.Svc/Пусто", all["empty"]},
		{KindScenario, "pkg.Svc/Get", all["two thresholds"]},
	}
}

// Ground: contract — a file reads back as the same entries in the same order,
// each the same distribution.
func TestHistograms_RoundTrip(t *testing.T) {
	want := histogramsUnderTest()
	data, err := MarshalHistograms(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UnmarshalHistograms(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("%d entries, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Kind != want[i].Kind || got[i].Name != want[i].Name {
			t.Errorf("entry %d = %s %q, want %s %q", i, got[i].Kind, got[i].Name, want[i].Kind, want[i].Name)
		}
		sameDistribution(t, want[i].Name, got[i].Snapshot, want[i].Snapshot)
	}

	// No entries is a valid file too.
	data, err = MarshalHistograms(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := UnmarshalHistograms(data); err != nil || len(got) != 0 {
		t.Errorf("empty file: %d entries, %v", len(got), err)
	}
}

// Ground: boundary — a damaged, cut or extended file, and a version this
// build does not know, are errors and never panic.
func TestHistograms_DamageIsRefused(t *testing.T) {
	data, err := MarshalHistograms(histogramsUnderTest())
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), data...)
	for i := range len(bad) * 8 {
		bad[i/8] ^= 1 << (i % 8)
		if _, err := UnmarshalHistograms(bad); err == nil {
			t.Fatalf("bit %d of byte %d flipped: nil error", i%8, i/8)
		}
		bad[i/8] ^= 1 << (i % 8)
	}
	for n := range len(data) {
		if _, err := UnmarshalHistograms(data[:n]); err == nil {
			t.Fatalf("first %d of %d bytes: nil error", n, len(data))
		}
	}
	if _, err := UnmarshalHistograms(append(append([]byte(nil), data...), 0)); err == nil {
		t.Error("a trailing byte: nil error")
	}

	v2 := append([]byte(nil), data...)
	v2[len(histogramsMagic)] = 2
	if _, err := UnmarshalHistograms(v2); err == nil || !strings.Contains(err.Error(), "version 2") {
		t.Errorf("version 2: err = %v, want one naming the version", err)
	}
	if _, err := UnmarshalHistograms([]byte("LTSNAP\x01")); err == nil {
		t.Error("a snapshot instead of a histograms file: nil error")
	}
}

// sealedEntries builds a version-1 file by hand: entries are raw (kind, name,
// snapshot bytes), for inputs Marshal refuses to write.
func sealedEntries(entries ...[3][]byte) []byte {
	b := append([]byte(histogramsMagic), histogramsVersion)
	b = binary.AppendUvarint(b, uint64(len(entries)))
	for _, e := range entries {
		b = append(b, e[0]...)
		b = binary.AppendUvarint(b, uint64(len(e[1])))
		b = append(b, e[1]...)
		b = binary.AppendUvarint(b, uint64(len(e[2])))
		b = append(b, e[2]...)
	}
	return binary.BigEndian.AppendUint32(b, crc32.Checksum(b, castagnoli))
}

// resealed appends extra bytes inside a sealed file and seals it again.
func resealed(sealed []byte, extra ...byte) []byte {
	return seal(append(sealed[:len(sealed)-checksumLen:len(sealed)-checksumLen], extra...))
}

// Ground: boundary — well-sealed files with content Marshal never writes:
// each is an error.
func TestHistograms_MalformedIsRefused(t *testing.T) {
	snap, err := snapshotsUnderTest()["censored tail"].MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	method := []byte{1}
	cases := map[string][]byte{
		"unknown kind":       sealedEntries([3][]byte{{3}, []byte("a"), snap}),
		"empty name":         sealedEntries([3][]byte{method, nil, snap}),
		"non-UTF-8 name":     sealedEntries([3][]byte{method, {0xff}, snap}),
		"repeated":           sealedEntries([3][]byte{method, []byte("a"), snap}, [3][]byte{method, []byte("a"), snap}),
		"bad snapshot":       sealedEntries([3][]byte{method, []byte("a"), snap[:len(snap)-1]}),
		"no snapshot":        sealedEntries([3][]byte{method, []byte("a"), nil}),
		"byte after the end": resealed(sealedEntries([3][]byte{method, []byte("a"), snap}), 0),
		"name past the end":  seal(append([]byte(histogramsMagic), histogramsVersion, 1, 1, 9, 'a')),
	}
	for name, data := range cases {
		if _, err := UnmarshalHistograms(data); err == nil {
			t.Errorf("%s: nil error", name)
		}
	}

	// The same name under the other kind is two entries, as a scenario named
	// like a method is.
	ok := sealedEntries([3][]byte{method, []byte("a"), snap}, [3][]byte{{2}, []byte("a"), snap})
	if hs, err := UnmarshalHistograms(ok); err != nil || len(hs) != 2 {
		t.Errorf("method and scenario of one name: %d entries, %v", len(hs), err)
	}

	for name, hs := range map[string][]Histogram{
		"unknown kind": {{Kind: "row", Name: "a", Snapshot: snapshotsUnderTest()["empty"]}},
		"empty name":   {{Kind: KindMethod, Snapshot: snapshotsUnderTest()["empty"]}},
		"repeated":     {{KindMethod, "a", snapshotsUnderTest()["empty"]}, {KindMethod, "a", snapshotsUnderTest()["empty"]}},
		"no histogram": {{Kind: KindMethod, Name: "a", Snapshot: Merge()}},
		"nil snapshot": {{Kind: KindMethod, Name: "a"}},
	} {
		if _, err := MarshalHistograms(hs); err == nil {
			t.Errorf("Marshal, %s: nil error", name)
		}
	}
}

// Ground: boundary — whatever the bytes, UnmarshalHistograms returns, and what
// it reads saves back to the same bytes.
func FuzzUnmarshalHistograms(f *testing.F) {
	data, err := MarshalHistograms(histogramsUnderTest())
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
	f.Add([]byte{})

	f.Fuzz(func(t *testing.T, data []byte) {
		hs, err := UnmarshalHistograms(data)
		if err != nil {
			return
		}
		again, err := MarshalHistograms(hs)
		if err != nil {
			t.Fatalf("a file that read does not save: %v", err)
		}
		if !bytes.Equal(again, data) {
			t.Fatal("read then saved differs")
		}
	})
}
