package dedup

import (
	"path/filepath"
	"testing"
)

func TestWindowsCategoryFolders(t *testing.T) {
	for _, x := range []struct{ root, path, category, subfolder string }{
		{`\\NAS-SAMPLE\Movies`, `\\NAS-SAMPLE\Movies\a.mp4`, "Movies", ""},
		{`\\NAS-SAMPLE\Movies`, `\\NAS-SAMPLE\Movies\Sample\a.mp4`, `Movies\Sample`, ""},
		{`\\NAS-SAMPLE\Movies`, `\\NAS-SAMPLE\Movies\Category\中文片名\子目录\a.mp4`, `Movies\Category`, `中文片名\子目录`},
		{`\\NAS-SAMPLE\usbshare1\Movies`, `\\NAS-SAMPLE\usbshare1\Movies\分类\a.mp4`, `Movies\分类`, ""},
		{`Z:\`, `Z:\a.mp4`, `Z:\`, ""},
		{`Z:\`, `Z:\视频\a.mp4`, `Z:\视频`, ""},
	} {
		rel, err := filepath.Rel(x.root, x.path)
		if err != nil {
			t.Fatal(err)
		}
		c, s := categoryFolders(&Entry{Root: x.root, Path: x.path, Rel: rel})
		if c != x.category || s != x.subfolder {
			t.Errorf("%q: %q %q want %q %q", x.path, c, s, x.category, x.subfolder)
		}
	}
}
