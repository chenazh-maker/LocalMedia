package folder

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFixedDesktopReportFolder(t *testing.T) {
	parent := t.TempDir()
	d := filepath.Join(parent, "Desktop")
	src := filepath.Join(parent, "NAS模拟")
	os.MkdirAll(d, 0700)
	os.MkdirAll(src, 0700)
	os.WriteFile(filepath.Join(src, "dummy.mp4"), []byte("fixture"), 0600)
	check := func(p string) error {
		if !under(p, d) {
			return fmt.Errorf("not local desktop")
		}
		return nil
	}
	when := time.Date(2025, 12, 26, 23, 30, 0, 0, time.Local)
	a, e := reportDirectory(d, []string{src}, when, check)
	if e != nil {
		t.Fatal(e)
	}
	b, e := reportDirectory(d, []string{src}, when, check)
	if e != nil {
		t.Fatal(e)
	}
	if a == b || filepath.Dir(a) != filepath.Join(d, reportFolderName) || filepath.Dir(b) != filepath.Dir(a) || !strings.HasSuffix(b, "_02") {
		t.Fatal(a, b)
	}
	if _, e = reportDirectory(d, []string{d}, when, check); e == nil {
		t.Fatal("output overlaps source")
	}
	if _, e = os.Stat(filepath.Join(src, reportFolderName)); !os.IsNotExist(e) {
		t.Fatal("source written")
	}
}
func TestRejectRedirectedReportAndSync(t *testing.T) {
	parent := t.TempDir()
	d := filepath.Join(parent, "Desktop")
	src := filepath.Join(parent, "NAS")
	os.Mkdir(d, 0700)
	os.Mkdir(src, 0700)
	if e := os.Symlink(src, filepath.Join(d, reportFolderName)); e != nil {
		t.Skip(e)
	}
	if _, e := reportDirectory(d, []string{src}, time.Now(), func(string) error { return nil }); e == nil {
		t.Fatal("redirect followed")
	}
	entries, e := os.ReadDir(src)
	if e != nil || len(entries) != 0 {
		t.Fatal("source changed", e, entries)
	}
	if !syncedDesktop(filepath.Join(parent, "OneDrive - Personal", "Desktop"), nil) || syncedDesktop(d, nil) {
		t.Fatal("sync check")
	}
	d2 := filepath.Join(parent, "Desktop2")
	os.Mkdir(d2, 0700)
	if _, e := reportDirectory(d2, []string{src}, time.Now(), func(string) error { return fmt.Errorf("blocked") }); e == nil {
		t.Fatal("local gate failed")
	}
	if _, e = os.Stat(filepath.Join(d2, reportFolderName)); !os.IsNotExist(e) {
		t.Fatal("created output before safety check")
	}
}
