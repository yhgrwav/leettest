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
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"unicode/utf8"
)

// Kind says what a Histogram measures.
type Kind string

const (
	// KindMethod is one row of a run: a method's call latency after the warm-up.
	KindMethod Kind = "method"
	// KindScenario is a scenario's iteration latency after the warm-up.
	KindScenario Kind = "scenario"
	// KindStreamFirstMessage measures scheduled tick to the first message.
	KindStreamFirstMessage Kind = "stream_first_message"
	// KindStreamDuration measures scheduled tick to the observed terminal status.
	KindStreamDuration Kind = "stream_duration"
	// KindStreamGap measures the interval between consecutive messages.
	KindStreamGap Kind = "stream_gap"
)

// Histogram is one named distribution of a run, as a histograms file holds it.
type Histogram struct {
	Kind     Kind
	Name     string
	Snapshot *Snapshot
}

// The histograms file, versions 1 and 2:
//
//	"LTHIST" version (1 byte: 1 unary/scenario only, 2 with streams)
//	number of entries
//	per entry: kind (1 method, 2 scenario; v2 only: 3 first message,
//	           4 duration, 5 gap), name length, name (UTF-8),
//	           snapshot length, snapshot (Snapshot.MarshalBinary)
//	CRC-32C (Castagnoli) of every byte before it, 4 bytes big-endian
//
// Numbers are minimal unsigned varints. A kind and name appear once. Files
// with no stream kinds retain the original v1 bytes; a file with any stream
// kind is v2, so a v1-only reader refuses it rather than merging unlike data.
const (
	histogramsMagic         = "LTHIST"
	histogramsVersion       = 1
	histogramsStreamVersion = 2
)

var errHistogramsData = errors.New("metrics: not a valid histograms file")

var kindCodes = map[Kind]byte{
	KindMethod: 1, KindScenario: 2, KindStreamFirstMessage: 3, KindStreamDuration: 4, KindStreamGap: 5,
}

func streamKind(code byte) bool {
	return code >= kindCodes[KindStreamFirstMessage] && code <= kindCodes[KindStreamGap]
}

// MarshalHistograms writes the histograms in the file format above, in the
// order given.
func MarshalHistograms(hs []Histogram) ([]byte, error) {
	b := append([]byte(histogramsMagic), histogramsVersion)
	b = binary.AppendUvarint(b, uint64(len(hs)))
	seen := make(map[Histogram]bool, len(hs))
	for _, h := range hs {
		code, ok := kindCodes[h.Kind]
		if !ok || h.Name == "" || !utf8.ValidString(h.Name) {
			return nil, fmt.Errorf("metrics: histogram %q of kind %q cannot be saved", h.Name, h.Kind)
		}
		if streamKind(code) {
			b[len(histogramsMagic)] = histogramsStreamVersion
		}
		key := Histogram{Kind: h.Kind, Name: h.Name}
		if seen[key] {
			return nil, fmt.Errorf("metrics: %s %q appears twice", h.Kind, h.Name)
		}
		seen[key] = true

		if h.Snapshot == nil {
			return nil, fmt.Errorf("metrics: %s %q has no snapshot", h.Kind, h.Name)
		}
		snap, err := h.Snapshot.MarshalBinary()
		if err != nil {
			return nil, fmt.Errorf("%s %q: %w", h.Kind, h.Name, err)
		}
		b = append(b, code)
		b = binary.AppendUvarint(b, uint64(len(h.Name)))
		b = append(b, h.Name...)
		b = binary.AppendUvarint(b, uint64(len(snap)))
		b = append(b, snap...)
	}

	return binary.BigEndian.AppendUint32(b, crc32.Checksum(b, castagnoli)), nil
}

// UnmarshalHistograms reads either supported version of a histograms file.
// An unsupported version, a damaged, cut or overlong file, an unknown kind or
// a repeated name are errors.
func UnmarshalHistograms(data []byte) ([]Histogram, error) {
	if len(data) < len(histogramsMagic)+1 || string(data[:len(histogramsMagic)]) != histogramsMagic {
		return nil, fmt.Errorf("%w: no histograms header", errHistogramsData)
	}
	version := data[len(histogramsMagic)]
	if version != histogramsVersion && version != histogramsStreamVersion {
		return nil, fmt.Errorf("%w: format version %d, this build reads versions %d and %d", errHistogramsData, version, histogramsVersion, histogramsStreamVersion)
	}
	body := data[:max(len(data)-checksumLen, 0)]
	if len(body) <= len(histogramsMagic) || crc32.Checksum(body, castagnoli) != binary.BigEndian.Uint32(data[len(body):]) {
		return nil, fmt.Errorf("%w: checksum mismatch: the file is cut or damaged", errHistogramsData)
	}

	r := reader{data: body[len(histogramsMagic)+1:], base: errHistogramsData}
	n := r.uint()
	var hs []Histogram
	seen := map[Histogram]bool{}
	hasStream := false
	for range n {
		if r.err != nil || len(r.data) == 0 {
			r.fail("cut short")
			break
		}
		code := r.data[0]
		r.data = r.data[1:]
		kind := KindMethod
		switch code {
		case kindCodes[KindMethod]:
		case kindCodes[KindScenario]:
			kind = KindScenario
		case kindCodes[KindStreamFirstMessage]:
			kind = KindStreamFirstMessage
		case kindCodes[KindStreamDuration]:
			kind = KindStreamDuration
		case kindCodes[KindStreamGap]:
			kind = KindStreamGap
		default:
			r.fail(fmt.Sprintf("unknown kind %d", code))
		}
		if streamKind(code) {
			if version != histogramsStreamVersion {
				r.fail("a stream kind needs format version 2")
				break
			}
			hasStream = true
		}
		name := string(r.bytes())
		snap := r.bytes()
		if r.err != nil {
			break
		}
		if name == "" || !utf8.ValidString(name) {
			r.fail("an empty or non-UTF-8 name")
			break
		}
		key := Histogram{Kind: kind, Name: name}
		if seen[key] {
			r.fail(fmt.Sprintf("%s %q appears twice", kind, name))
			break
		}
		seen[key] = true

		var s Snapshot
		if err := s.UnmarshalBinary(snap); err != nil {
			return nil, fmt.Errorf("%w: %s %q: %w", errHistogramsData, kind, name, err)
		}
		hs = append(hs, Histogram{Kind: kind, Name: name, Snapshot: &s})
	}
	if r.err == nil && len(r.data) > 0 {
		r.fail("bytes after the end")
	}
	if r.err == nil && version == histogramsStreamVersion && !hasStream {
		r.fail("version 2 without a stream kind")
	}
	if r.err != nil {
		return nil, r.err
	}

	return hs, nil
}

// bytes reads a length-prefixed byte string.
func (r *reader) bytes() []byte {
	n := r.uint()
	if r.err != nil {
		return nil
	}
	if n > uint64(len(r.data)) {
		r.fail("cut short")
		return nil
	}
	b := r.data[:n]
	r.data = r.data[n:]

	return b
}
