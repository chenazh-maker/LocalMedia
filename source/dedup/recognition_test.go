package dedup

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedRecognition(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{
		"【ABC-456】【Jasna0.12.1-LTX】【8.18G】【有水印】",
		"ABC-456-jasna", "ABC-456JASNA", "[JaSnA]abc456",
		"Jasna_v1.20.3-LTX_ABC-456", "ABC-456-jasna0.12.1",
		"【Ｊａｓｎａ０．１２．１－ＬＴＸ】ＡＢＣ－４５６", "ABC-456【0.12.1-LTX】",
		"ABC-456【Jasna-LTX】", "abc456【JASNA 1.2.3】",
		"1www.98t.la@ABC-456_Jasna0.12.1-LTX_1080p",
	} {
		if v := InputID(name + ".mp4"); v != "ABC-456" {
			t.Errorf("typed %q -> %q", name, v)
		}
		for _, media := range []bool{true, false} {
			for _, path := range []string{filepath.Join(root, name+".mp4"), filepath.Join(root, name, "movie.mp4")} {
				e := &Entry{Path: path, Size: 2}
				identify(e, root, knownSuffixes(media))
				if e.ID != "ABC-456" || len(e.CandidateIDs) != 1 || e.Reason != "" || e.Path != path {
					t.Errorf("%s media=%v: %+v", name, media, e)
				}
			}
		}
	}
}
func TestAnnotationBoundaries(t *testing.T) {
	for _, s := range []string{"jasna", "Jasna0.12.1-LTX", "【Jasna v2.10.8】", "ABC-456【Jasna0.12.1-LTX】DEF-789", "ABC-456_Jasna_DEF789", "ABC-456 JASNA-123"} {
		if id := InputID(s); id != "" {
			t.Errorf("unsafe match for %s: %s", s, id)
		}
	}
	for _, s := range []string{"JASNA-123", "LTX-123", "XJASNA-123", "JASNAZ-123", "ABC-456", "T28-123", "FC2-PPV-123456", "JUL-001", "SDMF-055", "TOKYOHOT-N1234", "1PONDO-010126-123"} {
		if id := InputID(s); id != s {
			t.Errorf("changed %s to %s", s, id)
		}
	}
	parts := []string{"ABC-456.part1【Jasna0.12.1-LTX】.mp4", "ABC-456.part2【Jasna0.12.1-LTX】.mp4"}
	order, stem, ok := PartSet(parts)
	if !ok || order[0] != parts[0] || order[1] != parts[1] || strings.TrimSpace(stem) != "ABC-456" {
		t.Fatal(order, stem)
	}
}
