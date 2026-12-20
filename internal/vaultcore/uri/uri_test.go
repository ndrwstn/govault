package uri

import "testing"

func TestDomainUsesHostnameNormalization(t *testing.T) {
	for input, want := range map[string]string{
		"  https://LOGIN.Example.co.uk./path  ": "example.co.uk",
		"  data://login.example.com  ":          "",
		"  about://login.example.com  ":         "",
		"  file://login.example.com  ":          "",
		"  http://localhost:8080  ":             "localhost",
		"  192.0.2.1  ":                         "192.0.2.1",
	} {
		if got := Domain(input); got != want {
			t.Errorf("Domain(%q) = %q, want %q", input, got, want)
		}
	}
}
