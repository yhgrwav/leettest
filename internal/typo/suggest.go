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

// Package typo offers bounded, unique suggestions from known names only.
package typo

import "fmt"

// Hint renders an optional suffix suitable for an existing refusal.
func Hint(input string, names []string) string {
	if name := Suggest(input, names); name != "" {
		return fmt.Sprintf("; did you mean %q?", name)
	}
	return ""
}

// MaxCandidates and MaxNameBytes bound optional suggestion work. Callers
// should check them before enumerating or constructing candidate strings.
const MaxCandidates = 4096
const MaxNameBytes = 128

// Suggest returns a unique near-match from a trusted list, or nothing. It
// never echoes a supplied name as a suggestion, changes a request, or guesses
// from uncertain/unbounded inputs. Adjacent transpositions count as one edit.
func Suggest(input string, names []string) string {
	if !SafeName(input) || len(names) > MaxCandidates {
		return ""
	}
	bound := 1
	if len(input) >= 6 {
		bound = 2
	}
	best, bestDistance := "", bound+1
	ambiguous := false
	for _, name := range names {
		if input == name {
			return ""
		}
		if !SafeName(name) || len(name) > len(input)+bound || len(input) > len(name)+bound {
			continue
		}
		d := distance(input, name)
		switch {
		case d < bestDistance:
			best, bestDistance, ambiguous = name, d, false
		case d == bestDistance && name != best:
			ambiguous = true
		}
	}
	if ambiguous || bestDistance > bound {
		return ""
	}
	return best
}

// SafeName reports whether a name is safe and small enough for a suggestion.
func SafeName(s string) bool {
	if s == "" || len(s) > MaxNameBytes {
		return false
	}
	for i := range len(s) {
		b := s[i]
		switch {
		case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9', b == '_', b == '.', b == '/', b == '-':
		default:
			return false
		}
	}
	return true
}

// distance is restricted Damerau-Levenshtein on bounded ASCII names.
func distance(a, b string) int {
	var older, previous, current [MaxNameBytes + 1]int
	for j := 0; j <= len(b); j++ {
		previous[j] = j
	}
	for i := 1; i <= len(a); i++ {
		current[0] = i
		// Carry the preceding older-row cell: at column j >= 2 this is older[j-2].
		preceding := 0
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			current[j] = min(previous[j]+1, current[j-1]+1, previous[j-1]+cost)
			if i >= 2 && j >= 2 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				current[j] = min(current[j], preceding+1)
			}
			preceding = older[j-1]
		}
		older, previous, current = previous, current, older
	}
	return previous[len(b)]
}
