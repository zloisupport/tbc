package ui

import "testing"

func TestNormalizeCookie(t *testing.T) {
	for in, want := range map[string]string{
		"abc123":                 "ndus=abc123",
		"  ndus=abc; lang=ru \n": "ndus=abc; lang=ru",
		"Cookie: ndus=abc":       "ndus=abc",
	} {
		got, err := normalizeCookie(in)
		if err != nil || got != want {
			t.Errorf("normalizeCookie(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "lang=ru", "ndus=СЮДА_ВСТАВЬТЕ_TOKEN"} {
		if _, err := normalizeCookie(bad); err == nil {
			t.Errorf("normalizeCookie(%q) accepted", bad)
		}
	}
}

func TestCandidateBaseURLs(t *testing.T) {
	t.Setenv("TERABOX_BASE_URL", "")
	got := candidateBaseURLs("dm.terabox.com/")
	if got[0] != "https://dm.terabox.com" {
		t.Fatalf("preferred first: %v", got)
	}
	seen := map[string]bool{}
	for _, u := range got {
		if seen[u] {
			t.Fatalf("duplicate %s in %v", u, got)
		}
		seen[u] = true
	}
	if len(got) != len(knownBaseURLs) {
		t.Fatalf("want %d addresses, got %v", len(knownBaseURLs), got)
	}
}
