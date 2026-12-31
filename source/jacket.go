package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"path/filepath"
)

const coverOrder = "高清原生竖图 → 高清横图裁右侧 → 低清原生竖图 → 低清横图裁右侧"

func (c Cover) cropped() bool { return c.ParentW > 0 }
func (c Cover) cropInfo() string {
	if c.cropped() {
		return fmt.Sprintf("右侧裁剪 · %s · %d × %d → %d × %d", c.Method, c.ParentW, c.H, c.W, c.H)
	}
	if c.wide() {
		return "保留整图 · " + c.Method
	}
	return "原生竖图"
}
func (x *Item) processing() string {
	if c := x.cover(); c != nil {
		return c.cropInfo()
	}
	return ""
}
func (x *Item) CropFile() string {
	if c := x.cover(); c != nil && c.cropped() {
		return c.File()
	}
	return ""
}

func readJacket(c Cover) image.Image {
	raw, e := readSmall(c.path, 10<<20)
	if e != nil || digest(raw) != c.SHA {
		return nil
	}
	im, e := jpeg.Decode(bytes.NewReader(raw))
	if e != nil || im.Bounds().Dx() != c.W || im.Bounds().Dy() != c.H {
		return nil
	}
	return im
}
func grayAt(im image.Image, x, y int) float64 {
	if ycc, ok := im.(*image.YCbCr); ok {
		return float64(ycc.Y[ycc.YOffset(x, y)])
	}
	if g, ok := im.(*image.Gray); ok {
		return float64(g.GrayAt(x, y).Y)
	}
	return float64(color.GrayModel.Convert(im.At(x, y)).(color.Gray).Y)
}

// Seek two persistent edges around the center, one on each side of the spine.
// A single vertical seam, letterbox bars or cinematic aspect ratios do not suffice.
func spineEnd(im image.Image) int {
	w, h := im.Bounds().Dx(), im.Bounds().Dy()
	a, b := w*44/100, w*56/100
	strength := make([]float64, b+1)
	r := max(1, w/1100)
	for x := a; x <= b; x++ {
		hits := 0
		for y := 0; y < 96; y++ {
			j := (y + 2) * h / 100
			d := math.Abs(grayAt(im, x-r, j) - grayAt(im, x+r-1, j))
			if d >= 19 {
				hits++
				strength[x] += min(d, 80)
			}
		}
		if hits < 58 {
			strength[x] = 0
		}
	}
	best, cut := 0.0, 0
	for x := a; x < w/2; x++ {
		if strength[x] == 0 {
			continue
		}
		for y := w/2 + 1; y <= b; y++ {
			if strength[y] == 0 || y-x < w/55 || y-x > w/11 || absInt(x+y-w) > w/40 {
				continue
			}
			score := math.Sqrt(strength[x] * strength[y])
			if score > best {
				best = score
				cut = y
			}
		}
	}
	return cut
}
func absInt(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// Compare coarse luminance samples against same-ID portrait thumbnails.
// This also recognizes jackets with a borderless spine.
type frontGrid [16 * 22]float64

func sampleFront(im image.Image, left, right int) frontGrid {
	var g frontGrid
	h := im.Bounds().Dy()
	avg, norm := 0.0, 0.0
	for i := range g {
		for _, dy := range []int{1, 2, 3} {
			for _, dx := range []int{1, 2, 3} {
				x := left + (4*(i%16)+dx)*(right-left)/64
				y := (4*(i/16) + dy) * h / 88
				g[i] += grayAt(im, x, y) / 9
			}
		}
		avg += g[i]
	}
	avg /= float64(len(g))
	for i := range g {
		g[i] -= avg
		norm += g[i] * g[i]
	}
	if norm < 100*float64(len(g)) {
		return frontGrid{}
	}
	norm = math.Sqrt(norm)
	for i := range g {
		g[i] /= norm
	}
	return g
}
func similarity(g frontGrid, refs []frontGrid) float64 {
	best := 0.0
	for _, ref := range refs {
		dot := 0.0
		for i, v := range ref {
			dot += v * g[i]
		}
		best = max(best, dot)
	}
	return best
}
func panelStart(c Cover, im image.Image, refs []frontGrid) (int, string) {
	w := c.W
	cut := spineEnd(im)
	if len(refs) > 0 {
		left := similarity(sampleFront(im, 0, w/2), refs)
		match, best := 0.0, w/2
		for i := 100; i <= 112; i++ {
			x := w * i / 200
			v := similarity(sampleFront(im, x, w), refs)
			if v > match {
				match = v
				best = x
			}
		}
		if match >= .68 && match > left+.12 {
			if cut > 0 && absInt(cut-best) <= w/50 {
				return cut, "竖图核对及书脊定位"
			}
			if best-w/2 <= w/100 {
				best = w / 2
			}
			return best, "同番号竖图核对"
		}
	}
	if cut > 0 {
		return cut, "书脊定位"
	}
	// All candidates reaching this point already passed frontCover's
	// aspect-ratio gate. A missing spine or a new provider is not a reason
	// to discard a full-size jacket in favour of a small thumbnail.
	return w / 2, "标准封套右半幅"

}

func (l *Library) frontCover(c Cover, refs []frontGrid) Cover {
	if c.W*100 < 135*c.H || c.W*100 > 164*c.H || c.W < 152 || c.W > 4800 {
		c.Method = "非典型封套比例或尺寸"
		return c
	}
	im := readJacket(c)
	if im == nil {
		c.Method = "读取横图失败"
		return c
	}
	cut, how := panelStart(c, im, refs)
	if cut == 0 {
		c.Method = how
		return c
	}
	panel := image.NewRGBA(image.Rect(0, 0, c.W-cut, c.H))
	draw.Draw(panel, panel.Bounds(), im, image.Pt(cut, 0), draw.Src)
	var buf bytes.Buffer
	out := c
	if jpeg.Encode(&buf, panel, &jpeg.Options{Quality: 96}) != nil || buf.Len() > 10<<20 || decode(&out, buf.Bytes()) != nil {
		c.Method = "裁后图片未通过校验"
		return c
	}
	out.ParentW = c.W
	out.ParentSHA = c.SHA
	out.Method = how
	out.path = filepath.Join(l.dir, "front-"+out.SHA+".jpg")
	if b, e := readSmall(out.path, 10<<20); e != nil || digest(b) != out.SHA {
		if saveCache(out.path, buf.Bytes()) != nil {
			c.Method = "裁图缓存失败"
			return c
		}
	}
	return out
}

func (l *Library) panels(x *Item, pics []Cover) []Cover {
	wide := x.oldJacket != nil
	for _, c := range pics {
		wide = wide || c.wide()
	}
	if !wide {
		return pics
	}
	var refs []frontGrid
	seen := map[string]bool{}
	for _, c := range pics {
		if c.wide() || seen[c.SHA] || len(refs) >= 4 {
			continue
		}
		if im := readJacket(c); im != nil {
			refs = append(refs, sampleFront(im, 0, c.W))
			seen[c.SHA] = true
		}
	}
	// A previous NAS jacket can participate without a network request. Never
	// add the unchanged NAS file as a downloadable cache candidate.
	var out []Cover
	for _, c := range pics {
		if c.wide() {
			c = l.frontCover(c, refs)
		}
		out = append(out, c)
	}
	if old := x.oldJacket; old != nil {
		matched := false
		for _, c := range out {
			if c.ParentSHA == old.SHA {
				matched = true
				break
			}
		}
		if !matched {
			c := l.frontCover(*old, refs)
			if c.cropped() {
				out = append(out, c)
			} else {
				x.note("现有横图保留 · " + c.Method)
			}
		}
	}
	return out
}
