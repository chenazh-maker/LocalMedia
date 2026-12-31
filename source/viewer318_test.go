package main

import (
	"os"
	"path/filepath"
	"testing"
)

func Test318Viewer(t *testing.T) {
	for _, s := range []string{"https://javdb.com/v/AB234", productURL("ABC-123", "JavDB")} {
		if !viewerURL(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"https://javdb.com/login", "https://example.org/v/AB234", "https://javdb.com/v/ABC?a=b", "https://javdb.com/search?q=ABC-123&f=all&x=1", "http://javdb.com/v/AB234", "https://javdb.com@evil.com/v/AB234"} {
		if viewerURL(s) {
			t.Fatal(s)
		}
	}
	d := t.TempDir()
	if sessionEnabled(d) {
		t.Fatal("default on")
	}
	os.WriteFile(filepath.Join(d, loginFlag), []byte("enabled"), 0600)
	if !sessionEnabled(d) {
		t.Fatal("not enabled")
	}
	l := library(d, true)
	l.sessionDB = true
	if _, e := l.fetch(productURL("ABC-123", "JavDB"), 1024); e == nil || viewer != nil || l.requests > 0 {
		t.Fatal("offline leak")
	}
}
