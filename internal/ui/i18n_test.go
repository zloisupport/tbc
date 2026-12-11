package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func builtinCatalog(t *testing.T, code string) map[string]string {
	t.Helper()
	data, err := builtinLocales.ReadFile("locales/" + code + ".json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := parseCatalog(data)
	if err != nil {
		t.Fatalf("%s.json: %v", code, err)
	}
	return m
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestCatalogsHaveSameKeys(t *testing.T) {
	ru := builtinCatalog(t, "ru")
	for _, l := range languages {
		m := builtinCatalog(t, l.Code)
		for k, v := range m {
			if _, ok := ru[k]; !ok {
				t.Errorf("%s: extra key %s", l.Code, k)
			}
			if strings.TrimSpace(v) == "" {
				t.Errorf("%s: empty text for %s", l.Code, k)
			}
		}
		for k := range ru {
			if _, ok := m[k]; !ok {
				t.Errorf("%s: missing key %s", l.Code, k)
			}
		}
	}
}

var verbRe = regexp.MustCompile(`%[-+# 0]*[0-9]*(?:\.[0-9]+)?[a-zA-Z%]`)

func TestCatalogsKeepFormatVerbs(t *testing.T) {
	ru := builtinCatalog(t, "ru")
	for _, l := range languages {
		m := builtinCatalog(t, l.Code)
		for k, want := range ru {
			if got := strings.Join(verbRe.FindAllString(m[k], -1), " "); got != strings.Join(verbRe.FindAllString(want, -1), " ") {
				t.Errorf("%s %s: verbs %q, ru has %q", l.Code, k, got, verbRe.FindAllString(want, -1))
			}
		}
	}
}

var keyUseRe = regexp.MustCompile(`\bT\("([a-z_.]+)"\)`)

func TestCatalogKeysMatchCode(t *testing.T) {
	ru := builtinCatalog(t, "ru")
	used := map[string]bool{}
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range keyUseRe.FindAllStringSubmatch(string(data), -1) {
			used[m[1]] = true
			if _, ok := ru[m[1]]; !ok {
				t.Errorf("%s: unknown key %s", f, m[1])
			}
		}
	}
	for _, k := range sortedKeys(ru) {
		if !used[k] && !strings.HasPrefix(k, fyneKeyPrefix) {
			t.Errorf("unused key %s", k)
		}
	}
}

func TestNoRussianLeftInCode(t *testing.T) {
	cyr := regexp.MustCompile(`"[^"\n]*[А-Яа-яЁё][^"\n]*"`)
	allowed := map[string]bool{`"сюда"`: true, `"; Настройки tbc-gui\n\n[paths]\n"`: true}
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, _ := os.ReadFile(f)
		for i, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, s := range cyr.FindAllString(line, -1) {
				if !allowed[s] && f != "i18n.go" { // i18n.go: native language names
					t.Errorf("%s:%d: untranslated %s", f, i+1, s)
				}
			}
		}
	}
}

func TestLanguageSwitchAndFallback(t *testing.T) {
	defer setLanguage("ru")
	setLanguage("en")
	if got := T("action.upload"); got != "Upload" {
		t.Fatalf("en: %q", got)
	}
	setLanguage("ky")
	if got := T("action.upload"); got != "Жүктөө" {
		t.Fatalf("ky: %q", got)
	}
	setLanguage("xx") // ignored
	if currentLanguage() != "ky" {
		t.Fatal("unknown language accepted")
	}
	if got := T("no.such.key"); got != "no.such.key" {
		t.Fatalf("missing key: %q", got)
	}
}

func TestParseCatalogSkipsComments(t *testing.T) {
	m, err := parseCatalog([]byte(`{"_comment":"x","a.b":"c"}`))
	if err != nil || len(m) != 1 || m["a.b"] != "c" {
		t.Fatalf("%v %v", m, err)
	}
}
