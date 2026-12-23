package config

import "testing"

// Ground: contract — a second document that would be ignored is refused.
func TestASecondDocumentIsRefused(t *testing.T) {
	one := "app: {target: {ip: 127.0.0.1, port: 1}, tls: false}\nload: {calls: [{method: a.B/C, rps: 50, duration: 1s}]}\n"
	if _, err := Parse([]byte(one)); err != nil {
		t.Fatal(err)
	}
	if _, err := Parse([]byte(one + "---\n" + one)); err == nil {
		t.Error("the second document was ignored without a word")
	}
}
