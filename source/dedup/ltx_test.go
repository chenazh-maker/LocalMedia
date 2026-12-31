package dedup

import (
	"path/filepath"
	"testing"
)

func Test319LTX(t *testing.T) {
	root := t.TempDir()
	for _, media := range []bool{true, false} {
		for _, s := range []string{"[LTX]CJOD-379", "LTX-CJOD-379", "CJOD-379-ltx", "CJOD-379LTX", "CJOD-379-C-LTX", "CJOD-379LTX-C", "【ＬＴＸ】CJOD-379", "www.abc.com@CJOD-379_LTX"} {
			p := filepath.Join(root, s+".mp4")
			e := &Entry{Path: p, Size: 2}
			identify(e, root, map[string]bool{"#media": media, "C": true})
			if e.ID != "CJOD-379" || e.Reason != "" || e.MediaNotice != "" || e.Path != p {
				t.Fatalf("%s %+v", s, e)
			}
		}
	}
	for _, s := range []string{"LTX-123", "LTX123", "ALTX-234", "LTXA-123"} {
		if maskPersonal(s) != s {
			t.Fatal(s)
		}
	}
}
