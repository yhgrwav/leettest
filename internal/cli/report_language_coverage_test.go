package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// reportSources are the files that write the text report of a run and of a
// search. A phrase in them reaches the reader; errors go to stderr in English.
var reportSources = []string{
	"breakpoint.go", "closes.go", "connections.go", "dataset.go", "errorspike.go",
	"generator_cpu.go", "generator_late.go", "metadata_refresh.go", "notes.go",
	"passport.go", "ramp_block.go", "report.go", "scenario_block.go", "schedule.go",
	"source.go", "streams.go", "templates.go", "thresholds.go", "windows.go",
}

// A phrase is two words: a lone word ("sent", "p99") is a column name or a
// value and is checked where it is printed.
var englishPhrase = regexp.MustCompile(`[A-Za-z]{2,}[ ,:;()-]+[a-z]{2,}`)

// Ground: contract — -lang promises the whole text report in the chosen
// language; one phrase left out is an English sentence in a Russian report.
// Every phrase literal of the report files is a key of reportTranslations with
// all three translations, unless it is an error's text (stderr) or its line
// says `lang:en` (a value the reader types or greps, such as a flag or a field).
func TestReportLanguage_EveryReportPhraseIsTranslated(t *testing.T) {
	for _, phrase := range reportPhrases(t) {
		tr, ok := reportTranslations[phrase.text]
		switch {
		case !ok:
			t.Errorf("%s: no translation for %q", phrase.at, phrase.text)
		case tr.ru == "" || tr.de == "" || tr.zh == "":
			t.Errorf("%s: %q lacks a language: ru %q, de %q, zh %q", phrase.at, phrase.text, tr.ru, tr.de, tr.zh)
		}
	}
}

// Ground: contract — a translation that drops or reorders a verb prints a
// value in the wrong place or %!d(MISSING): the number lies.
func TestReportLanguage_TranslationsKeepTheVerbs(t *testing.T) {
	verbs := regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z%]`)
	for english, tr := range reportTranslations {
		want := verbs.FindAllString(english, -1)
		for lang, text := range map[string]string{"ru": tr.ru, "de": tr.de, "zh": tr.zh} {
			if text == "" {
				continue
			}
			got := verbs.FindAllString(text, -1)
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
	at   string
	text string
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
		keep := map[int]bool{}
		for _, group := range file.Comments {
			for _, c := range group.List {
				if strings.Contains(c.Text, "lang:en") {
					keep[fs.Position(c.Pos()).Line] = true
				}
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.ImportSpec, *ast.Field:
				return false
			case *ast.CallExpr:
				if isErrorCall(n) {
					return false
				}
			case *ast.BinaryExpr:
				if s, ok := constString(n); ok {
					out = appendPhrase(out, fs, keep, n, s)
					return false
				}
			case *ast.BasicLit:
				if s, ok := constString(n); ok {
					out = appendPhrase(out, fs, keep, n, s)
				}
			}
			return true
		})
	}
	return out
}

func appendPhrase(out []phrase, fs *token.FileSet, keep map[int]bool, n ast.Node, s string) []phrase {
	pos := fs.Position(n.Pos())
	if !englishPhrase.MatchString(s) || keep[pos.Line] || keep[fs.Position(n.End()).Line] {
		return out
	}
	return append(out, phrase{at: pos.String(), text: s})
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
	}
	return "", false
}
