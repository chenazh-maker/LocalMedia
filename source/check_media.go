package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"path/filepath"
	"regexp"
	"strings"

	_ "golang.org/x/image/webp"
	"localmedia/dedup"
)

// An uncertain match is not a missing file. Keep its reasons for the
// report, but never pass it to the subsequent add-only operation.
type mediaCheck struct {
	needNFO, needOriginal, needPoster bool
	issues                            []string
}

func (c mediaCheck) canFill() bool {
	return len(c.issues) == 0 && (c.needNFO || c.needPoster)
}

func (c mediaCheck) message() string {
	var parts []string
	if len(c.issues) > 0 {
		parts = append(parts, "待核对，本轮跳过", strings.Join(c.issues, " · "))
	}
	if c.needNFO {
		parts = append(parts, "缺 NFO")
	}
	if c.needPoster {
		parts = append(parts, "缺主图")
	}
	if c.needOriginal {
		parts = append(parts, "缺原名（已有 NFO，保留）")
	}
	if len(parts) == 0 {
		return "已有文字与主图"
	}
	return strings.Join(parts, " · ")
}

func checkMedia(v *dedup.Entry) mediaCheck {
	var c mediaCheck
	switch {
	case v.Reason != "":
		c.issues = []string{v.Reason}
		return c
	case !supported.MatchString(v.ID):
		c.issues = []string{"编号无法核实"}
		return c
	case v.FolderFallback && !strings.EqualFold(v.FolderAnchor, filepath.Dir(v.Path)):
		c.issues = []string{"仅从非直属上级目录取得番号"}
		return c
	}
	ex, err := inspectFor(v)
	if err != nil {
		c.issues = append(c.issues, err.Error())
		return c
	}
	c.needNFO, c.needPoster = ex.NFO == "", ex.Poster == ""
	if !c.needNFO {
		c.needOriginal, err = checkMediaNFO(v, ex.NFO)
		if err != nil {
			c.issues = append(c.issues, err.Error())
		}
	}
	if ex.Posters > 1 {
		c.issues = append(c.issues, "存在多份候选主图，无法确认归属")
	} else if !c.needPoster {
		if err = checkMediaPoster(ex.Poster); err != nil {
			c.issues = append(c.issues, err.Error())
		}
	}
	return c
}

func checkMediaNFO(v *dedup.Entry, path string) (bool, error) {
	target := strings.TrimSuffix(v.Path, filepath.Ext(v.Path)) + ".nfo"
	if !strings.EqualFold(path, target) && !strings.EqualFold(filepath.Base(path), "movie.nfo") {
		return false, fmt.Errorf("NFO 文件名与视频不符")
	}
	b, err := readSmall(path, nfoLimit)
	if err != nil {
		return false, fmt.Errorf("NFO 无法读取 · %w", err)
	}
	return checkMediaNFOData(v, b)
}

var guiTitleNumber = regexp.MustCompile(`(?i)^(?:FC2-PPV-[0-9]{4,10}|(?:1PONDO|CARIBBEAN|10MUSUME|PACOPACOMAMA)-[0-9]{6}-[0-9]{3}|TOKYOHOT-[NK][0-9]{4,6}|[a-z0-9]{2,16}-[0-9]{2,10})(?:$|[\s　:：·\]】])`)

func titleConflict(id, text string) bool {
	s := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(text), "[【"))
	return guiTitleNumber.MatchString(s) && !idPattern(id).MatchString(s)
}
func checkMediaNFOData(v *dedup.Entry, b []byte) (bool, error) {
	var err error
	// The same catalog/DVD ID and XML checks used by menu 6.
	t := titleEdit{Item: Item{ID: v.ID}, raw: b}
	if err = t.locate(); err != nil {
		return false, err
	}
	// locate may infer the original from a Japanese title. The missing-file
	// report specifically checks the originaltitle field itself.
	var m Movie
	if err = xml.Unmarshal(b, &m); err != nil {
		return false, fmt.Errorf("NFO 内容异常")
	}
	for _, name := range []string{m.Title, m.Original} {
		name = strings.TrimSpace(name)
		if titleConflict(v.ID, name) {
			return false, fmt.Errorf("NFO 片名开头的番号与视频不符")
		}
	}
	return !usableOriginal(v.ID, m.Original), nil
}

func checkMediaPoster(path string) error {
	b, err := readSmall(path, 10<<20)
	if err != nil {
		return fmt.Errorf("主图无法读取或超过 10 MB · %w", err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("主图损坏或格式不支持（可核验 JPEG、PNG、GIF、WebP）")
	}
	// Bound allocation before decoding pixel data. Header checks alone
	// don't detect truncated image files. Accept low-resolution covers.
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 6000 || cfg.Height > 6000 {
		return fmt.Errorf("主图尺寸超出核验范围")
	}
	if _, _, err = image.Decode(bytes.NewReader(b)); err != nil {
		return fmt.Errorf("主图无法完整解码")
	}
	return nil
}
