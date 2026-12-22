package fileuri

import "testing"

func TestFrom(t *testing.T) {
	for in, want := range map[string]string{
		"/home/a b/x#1.db": "file:///home/a%20b/x%231.db",
		`C:\Users\me\x.db`: "file:///C:/Users/me/x.db",
	} {
		if got := From(in); got != want {
			t.Errorf("From(%q) = %q, want %q", in, got, want)
		}
	}
}
