package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGUI014SkinSelection(t *testing.T) {
	f := newWorkbenchFixture(t)
	if f.s.look() != "mint" {
		t.Fatal("not mint by default")
	}
	for _, name := range []string{"mint", "aurora", "pop", "cute", "film"} {
		for _, style := range []string{name, name + "-compact"} {
			f.run(t, guiRequest{Op: "look", Value: style})
			session := &guiSession{bin: f.s.bin, base: f.s.base}
			if session.look() != style {
				t.Fatal(style)
			}
		}
	}
	for _, name := range []string{"jade", "blue", "amber", "night"} {
		if validLook(name) || validLook(name+"-compact") {
			t.Fatal("retired style accepted")
		}
		for _, suffix := range []string{"", "-compact"} {
			if e := os.WriteFile(filepath.Join(f.s.base, "外观.txt"), []byte(name+suffix), 0600); e != nil {
				t.Fatal(e)
			}
			if f.s.look() != "mint"+suffix {
				t.Fatal("bad fallback")
			}
		}
	}
}
