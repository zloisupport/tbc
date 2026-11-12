package commands

import (
	"reflect"
	"testing"
)

func TestSplitArgs(t *testing.T) {
	cases := []struct {
		name string
		line string
		want []string
	}{
		{"plain", "ls /", []string{"ls", "/"}},
		{"extra spaces", "  ls   /тесты  ", []string{"ls", "/тесты"}},
		{"double quoted spaces", `get "Я сервер.docx"`, []string{"get", "Я сервер.docx"}},
		{"single quoted spaces", `get 'Я сервер.docx'`, []string{"get", "Я сервер.docx"}},
		{"unquoted spaces", "get Я сервер.docx", []string{"get", "Я", "сервер.docx"}},
		{"windows path", `put "C:\Users\Me\my file.txt" /dest`, []string{"put", `C:\Users\Me\my file.txt`, "/dest"}},
		{"quote inside word", `get "a"b`, []string{"get", "ab"}},
		{"empty quoted arg", `get ""`, []string{"get", ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := splitArgs(tc.line)
			if err != nil {
				t.Fatalf("splitArgs(%q) error: %v", tc.line, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("splitArgs(%q) = %#v, want %#v", tc.line, got, tc.want)
			}
		})
	}
}

func TestSplitArgsUnclosedQuote(t *testing.T) {
	for _, line := range []string{`get "Я сервер.docx`, `get 'oops`} {
		if _, err := splitArgs(line); err == nil {
			t.Errorf("splitArgs(%q) expected an error for an unclosed quote", line)
		}
	}
}
