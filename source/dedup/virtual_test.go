package dedup

import (
	"path/filepath"
	"strings"
	"testing"
)

func Test318Recognition(t *testing.T) {
	root := t.TempDir()
	for _, media := range []bool{true, false} {
		known := map[string]bool{"C": true, "UC": true, "#media": media}
		for name, want := range map[string]string{"www.xxx.com@CJOD-369": "CJOD-369", "abc@xxx.com@CJOD-402": "CJOD-402", "【www.xxx.com】WAAA-615-C": "WAAA-615", "[www.123site.vip]ABP-123": "ABP-123", "ABC-123.www.foo.com": "ABC-123", "ａｂｃ＠ｗｗｗ．ｘｘｘ．ｃｏｍ＠ＩＰＸ－１２３": "IPX-123", "site999.xyz@FC2-PPV-123456": "FC2-PPV-123456", "【www.site99.tv】ABC-123-中文字幕": "ABC-123"} {
			path := filepath.Join(root, name+".mp4")
			e := &Entry{Size: 500, Path: path}
			identify(e, root, known)
			if e.ID != want || len(e.CandidateIDs) != 1 || e.Path != path || e.Reason != "" {
				t.Fatalf("%q %+v", name, e)
			}
		}
		for _, name := range []string{"ABC-123@www.xxx.com@CJOD-402", "ABC123@IPX-123", "www.xxx.com@CJOD-402-CD1", "IPX-123@abc.tv@ABP-999", "www.xxx.com@CJOD-402-2"} {
			e := &Entry{Size: 1, Path: filepath.Join(root, name+".mkv")}
			identify(e, root, known)
			if e.Reason == "" {
				t.Fatal(name, "not held")
			}
		}
		dir := filepath.Join(root, "tag77@xxx.com@CJOD-402")
		e := &Entry{Size: 1, Path: filepath.Join(dir, "movie.mp4")}
		identify(e, dir, known)
		if e.ID != "CJOD-402" || !e.FolderFallback || e.Reason != "" || !strings.Contains(e.Path, "tag77@") {
			t.Fatal(e)
		}
	}
}
