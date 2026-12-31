package dedup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCatalogRules(t *testing.T) {
	k := map[string]bool{"C": true, "UC": true}
	cases := map[string]string{
		"prefix123.com@IPX-123UC 中文": "IPX-123",
		"[SITE999.NET] ABP123C":      "ABP-123",
		"site999@IPX123":             "IPX-123",
		"JAV123@ABP123":              "ABP-123",
		"【ｉｐｘ－１２３ＵＣ】 中文":             "IPX-123",
		"FC2-PPV-1234567":            "FC2-PPV-1234567",
		"fc2ppv1234567UC":            "FC2-PPV-1234567",
		"site333.net@FC2_1234567C":   "FC2-PPV-1234567",
		"300MIUM123":                 "300MIUM-123",
		"259LUXU-123":                "259LUXU-123",
		"T28-123":                    "T28-123",
		"1pondo-010126_123":          "1PONDO-010126-123",
		"caribbeancom 010126-123":    "CARIBBEAN-010126-123",
		"Tokyo-Hot n1234":            "TOKYOHOT-N1234",
		"XXX123":                     "XXX-123",
	}
	for name, want := range cases {
		cs := codes(name, k)
		c, m := distinct(cs)
		if m || c.ID != want || c.Bad || len(cs) != 1 {
			t.Fatalf("%s -> %+v multi=%v want %s", name, cs, m, want)
		}
	}
	if c, _ := distinct(codes("010126-123", k)); !c.Bad || c.ID != "DATE-010126-123" {
		t.Fatalf("unqualified date: %+v", c)
	}
	c, m := distinct(codes("XXX123 IPX123", k))
	if m || c.ID != "IPX-123" || !lowerConflict(codes("XXX123 IPX123", k), c) {
		t.Fatal(c, m)
	}
	if _, m := distinct(codes("ABP123 IPX123", k)); !m {
		t.Fatal("two known candidates must be held")
	}
}
func TestUserCatalogAndFolder(t *testing.T) {
	k := map[string]bool{"C": true, "UC": true}
	root := t.TempDir()
	// local rule files, only in temporary synthetic test directory.
	os.WriteFile(filepath.Join(root, "prefixes.txt"), []byte("ZZTEST\n"), 0600)
	os.WriteFile(filepath.Join(root, "catalog.txt"), []byte("ZZTEST-00123=ZZTEST-123\nX-999\n"), 0600)
	if e := loadLocalCatalog(root, os.Stdout); e != nil {
		t.Fatal(e)
	}
	c, m := distinct(codes("site777@ZZTEST00123", k))
	if m || c.ID != "ZZTEST-123" || c.Rank != 4 {
		t.Fatal(c)
	}
	c, m = distinct(codes("X-999", k))
	if m || c.ID != "X-999" || c.Rank != 4 {
		t.Fatal(c)
	}
	a := &Entry{Site: "A", Path: filepath.Join(root, "1pondo", "010126_123", "乱码.mp4"), Size: 12, M: time.Now()}
	identify(a, root, k)
	if a.ID != "1PONDO-010126-123" || !a.FolderFallback || a.Reason != "" {
		t.Fatalf("date folder fallback %+v", a)
	}
	p := &Entry{Site: "A", Path: filepath.Join(root, "FC2-PPV-1234567-1.mp4"), Size: 12, M: time.Now()}
	identify(p, root, k)
	if !strings.Contains(p.Reason, "分段") {
		t.Fatalf("special part not held %+v", p)
	}
	a1 := &Entry{Site: "A", Path: filepath.Join(root, "folder", "x.mp4"), Root: root, Rel: filepath.Join("folder", "x.mp4"), ID: "XXX-123", CandidateIDs: []string{"XXX-123", "YYY-123"}}
	vals := row(a1, "修改时间")
	if vals[0] != a1.ID || vals[1] != filepath.Join(filepath.Base(root), "folder") || vals[2] != "" || vals[3] != "x.mp4" || vals[4] != a1.Path || vals[5] != "XXX-123 / YYY-123" {
		t.Fatal("path/candidate columns incorrect")
	}
}
