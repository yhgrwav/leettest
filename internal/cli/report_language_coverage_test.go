package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// reportSources are the files that write the text report of a run and of a
// search. A phrase in them reaches the reader; errors go to stderr in English.
var reportSources = []string{
	"breakpoint.go", "breakpoint_onset.go", "closes.go", "connections.go", "dataset.go", "dns_refresh.go", "errorspike.go",
	"flows_block.go", "generator_cpu.go", "generator_late.go", "metadata_refresh.go", "notes.go",
	"passport.go", "profile.go", "ramp_block.go", "report.go", "scenario_block.go", "schedule.go",
	"source.go", "streams.go", "templates.go", "thresholds.go", "windows.go",
}

// A phrase is two words: a lone word ("sent", "p99") is a column name or a
// value and is checked where it is printed.
var englishPhrase = regexp.MustCompile(`[A-Za-z]{2,}[ ,:;()-]+[a-z]{2,}`)

// formatVerb is a fmt verb; a literal with no word left once they are gone
// ("  %s\n", "%d-%d") reads the same in every language.
var (
	formatVerb = regexp.MustCompile(`%[-+# 0-9.*]*[a-zA-Z%]`)
	word       = regexp.MustCompile(`[A-Za-z]{2,}`)
)

func hasWords(s string) bool { return word.MatchString(formatVerb.ReplaceAllString(s, " ")) }

// Ground: contract — -lang promises the whole text report in the chosen
// language; one phrase left out is an English sentence in a Russian report.
// Every phrase literal of the report files is a key of reportTranslations with
// all three translations, unless it is an error's text (stderr) or its line
// says `lang:en` (a value the reader types or greps, such as a flag or a field)
// or it goes to stderr.
func TestReportLanguage_EveryReportPhraseIsTranslated(t *testing.T) {
	for _, phrase := range reportPhrases(t) {
		tr, ok := reportTranslations[phrase.text]
		switch {
		case !phrase.routed:
			t.Errorf("%s: %q reaches the report without the language (wrap it in l.text or l.format)", phrase.at, phrase.text)
		case !ok:
			t.Errorf("%s: no translation for %q", phrase.at, phrase.text)
		case tr.ru == "" || tr.de == "" || tr.zh == "":
			t.Errorf("%s: %q lacks a language: ru %q, de %q, zh %q", phrase.at, phrase.text, tr.ru, tr.de, tr.zh)
		}
	}
}

// Ground: contract — the search's reasons and notes reach the text report as
// breakpoint.Phrase values: every format of the package has its translations.
func TestReportLanguage_EverySearchPhraseIsTranslated(t *testing.T) {
	fs := token.NewFileSet()
	found := 0
	for _, name := range []string{"breakpoint.go", "scenario.go"} {
		file, err := parser.ParseFile(fs, filepath.Join("..", "..", "pkg", "breakpoint", name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			if ident, named := call.Fun.(*ast.Ident); named && ident.Name == "phrase" {
				text, ok := constString(call.Args[0])
				if !ok {
					t.Errorf("%s: a phrase whose format is not a constant", fs.Position(call.Pos()))
					return true
				}
				found++
				if !hasWords(text) {
					return true
				}
				tr, ok := reportTranslations[text]
				switch {
				case !ok:
					t.Errorf("%s: no translation for %q", fs.Position(call.Pos()), text)
				case tr.ru == "" || tr.de == "" || tr.zh == "":
					t.Errorf("%s: %q lacks a language", fs.Position(call.Pos()), text)
				}
			}
			return true
		})
	}
	if found == 0 {
		t.Fatal("no phrase( call found in pkg/breakpoint: the test reads nothing")
	}
}

// Ground: contract — a translation that drops or reorders a verb prints a
// value in the wrong place or %!d(MISSING): the number lies.
func TestReportLanguage_TranslationsKeepTheVerbs(t *testing.T) {
	for english, tr := range reportTranslations {
		want := formatVerb.FindAllString(english, -1)
		for lang, text := range map[string]string{"ru": tr.ru, "de": tr.de, "zh": tr.zh} {
			if text == "" {
				continue
			}
			got := formatVerb.FindAllString(text, -1)
			if strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("%s of %q: verbs %v, want %v in the same order", lang, english, got, want)
			}
			if strings.HasSuffix(english, "\n") != strings.HasSuffix(text, "\n") {
				t.Errorf("%s of %q: the trailing newline differs", lang, english)
			}
		}
	}
}

type phrase struct {
	at     string
	text   string
	routed bool
}

// translatedArg is the literal a call hands to the language, or nil: the
// first argument of l.text, l.format, l.noteLine, the second of reportf and
// l.fprintf.
func translatedArg(call *ast.CallExpr) ast.Expr {
	at := -1
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		switch fn.Sel.Name {
		case "text", "format", "noteLine":
			at = 0
		case "fprintf":
			at = 1
		}
	case *ast.Ident:
		if fn.Name == "reportf" {
			at = 1
		}
	}
	if at < 0 || len(call.Args) <= at {
		return nil
	}
	return call.Args[at]
}

func reportPhrases(t *testing.T) []phrase {
	t.Helper()
	fs := token.NewFileSet()
	var out []phrase
	for _, name := range reportSources {
		file, err := parser.ParseFile(fs, name, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		keep, keys := map[int]bool{}, map[int]bool{}
		for _, group := range file.Comments {
			for _, c := range group.List {
				line := fs.Position(c.Pos()).Line
				switch {
				case strings.Contains(c.Text, "lang:en"):
					keep[line] = true
				case strings.Contains(c.Text, "lang:key"):
					keys[line] = true
				}
			}
		}
		routed := map[ast.Expr]bool{}
		ast.Inspect(file, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.ImportSpec, *ast.Field:
				return false
			case *ast.CallExpr:
				if isErrorCall(n) {
					return false
				}
				if arg := translatedArg(n); arg != nil {
					if s, ok := constString(arg); ok && hasWords(s) {
						// Any literal handed to the language needs its
						// translations, a lone word included.
						out = append(out, phrase{at: fs.Position(arg.Pos()).String(), text: s, routed: true})
						routed[arg] = true
					}
				}
			case *ast.BinaryExpr:
				if routed[n] {
					return false
				}
				if s, ok := constString(n); ok {
					out = appendPhrase(out, fs, keep, keys, n, s)
					return false
				}
			case *ast.BasicLit:
				if routed[n] {
					return false
				}
				if s, ok := constString(n); ok {
					out = appendPhrase(out, fs, keep, keys, n, s)
				}
			}
			return true
		})
	}
	return out
}

// appendPhrase adds a phrase literal that is not an argument of the language.
// A line marked `lang:key` holds a key the code translates where it prints it
// (a constant compared before it is shown): it needs translations, not a call.
func appendPhrase(out []phrase, fs *token.FileSet, keep, keys map[int]bool, n ast.Node, s string) []phrase {
	pos := fs.Position(n.Pos())
	if !englishPhrase.MatchString(s) || keep[pos.Line] || keep[fs.Position(n.End()).Line] {
		return out
	}
	return append(out, phrase{at: pos.String(), text: s, routed: keys[pos.Line]})
}

func isErrorCall(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && (pkg.Name == "errors" && sel.Sel.Name == "New" || pkg.Name == "fmt" && sel.Sel.Name == "Errorf")
}

// constString folds a string literal or a sum of them.
func constString(e ast.Expr) (string, bool) {
	switch n := e.(type) {
	case *ast.BasicLit:
		if n.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(n.Value)
		return s, err == nil
	case *ast.BinaryExpr:
		if n.Op != token.ADD {
			return "", false
		}
		x, ok := constString(n.X)
		if !ok {
			return "", false
		}
		y, ok := constString(n.Y)
		return x + y, ok
	case *ast.ParenExpr:
		return constString(n.X)
	case *ast.Ident:
		// A constant of the file: its value.
		if n.Obj == nil || n.Obj.Kind != ast.Con {
			return "", false
		}
		spec, ok := n.Obj.Decl.(*ast.ValueSpec)
		if !ok || len(spec.Values) != 1 {
			return "", false
		}
		return constString(spec.Values[0])
	}
	return "", false
}
