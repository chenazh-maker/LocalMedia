package main

import (
	"bytes"
	"fmt"
	"image/color"
	"image/jpeg"
	"math"
)

type quality struct {
	KB, Edge float64
	grid     [32 * 32]float64
}

func measure(c Cover) (quality, error) {
	var q quality
	d, e := readSmall(c.path, 10<<20)
	if e != nil || digest(d) != c.SHA {
		return q, fmt.Errorf("缓存已改变")
	}
	im, e := jpeg.Decode(bytes.NewReader(d))
	if e != nil {
		return q, e
	}
	w, h := im.Bounds().Dx(), im.Bounds().Dy()
	if w != c.W || h != c.H {
		return q, fmt.Errorf("尺寸变化")
	}
	q.KB = float64(len(d)) / 1024
	var counts [1024]int
	var hist [1500]int
	lines := make([]int, w*3)
	for y := 0; y < h; y++ {
		cur := lines[(y%3)*w:][:w]
		for x := 0; x < w; x++ {
			v := int(color.GrayModel.Convert(im.At(x, y)).(color.Gray).Y)
			cur[x] = v
			i := (y*32/h)*32 + x*32/w
			q.grid[i] += float64(v)
			counts[i]++
		}
		if y < 2 {
			continue
		}
		a, b := lines[((y+1)%3)*w:][:w], lines[((y+2)%3)*w:][:w]
		for x := 1; x < w-1; x++ {
			dx := a[x+1] - a[x-1] + 2*(b[x+1]-b[x-1]) + cur[x+1] - cur[x-1]
			dy := cur[x-1] + 2*cur[x] + cur[x+1] - a[x-1] - 2*a[x] - a[x+1]
			hist[int(math.Sqrt(float64(dx*dx+dy*dy)))]++
		}
	}
	for i, n := range counts {
		q.grid[i] /= float64(max(1, n))
	}
	total := 0
	for i, n := range hist {
		total += n
		if total*100 >= (w-2)*(h-2)*95 {
			q.Edge = float64(i)
			break
		}
	}
	return q, nil
}

// A full-size DVD jacket (e.g. 800x537) is useful even when below
// our separate 700x1000 target for ending the search for a large portrait.
func (c Cover) clearSize() bool {
	w := max(c.W, c.ParentW)
	return min(w, c.H) >= 480 && max(w, c.H) >= 640
}
func (c Cover) rank() int {
	if c.wide() && c.Method != "" {
		if c.clearSize() {
			return -1
		}
		return -2
	}
	n := 0
	if c.clearSize() {
		n += 2
	}
	if !c.wide() && !c.cropped() {
		n++
	}
	return n
}
func (c Cover) tier() string {
	if c.wide() {
		if c.clearSize() {
			return "清晰横图"
		}
		return "低清横图"
	}
	return []string{"低清横图裁剪（封套右侧）", "低清原生竖图", "高清横图裁剪（封套右侧）", "高清原生竖图"}[c.rank()]
}
func recommend(a, b Cover, qa, qb quality) (string, string, bool) {
	var diff float64
	for i, v := range qa.grid {
		delta := v - qb.grid[i]
		diff += delta * delta
	}
	near := math.Sqrt(diff/1024) < 6 && math.Abs(float64(a.W)/float64(a.H)-float64(b.W)/float64(b.H)) < 0.012
	label := "A"
	reason := "像素更多"
	switch {
	case a.rank() != b.rank():
		reason = a.tier() + "优先于" + b.tier()
		if b.rank() > a.rank() {
			label = "B"
			reason = b.tier() + "优先于" + a.tier()
		}
	case a.W*a.H != b.W*b.H:
		if b.W*b.H > a.W*a.H {
			label = "B"
		}
	case qa.Edge != qb.Edge:
		reason = "同分辨率，边缘更清晰"
		if qb.Edge > qa.Edge {
			label = "B"
		}
	case qa.KB != qb.KB:
		reason = "细节指标相同，文件更大"
		if qb.KB > qa.KB {
			label = "B"
		}
	default:
		reason = "指标相同，优先 A"
	}
	return label, reason, near
}
func chooseCover(x *Item) {
	x.Selected = ""
	if x.choices() {
		qa, ea := measure(x.A)
		qb, eb := measure(x.B)
		if ea != nil {
			x.A = Cover{}
			x.note("A 缓存核验失败")
		}
		if eb != nil {
			x.B = Cover{}
			x.note("B 缓存核验失败")
		}
		if ea == nil && eb == nil {
			x.Recommend, x.Why, x.Near = recommend(x.A, x.B, qa, qb)
			x.Selected = x.Recommend
			x.DetailA = x.A.tier() + " · " + fmt.Sprintf("%d × %d · %.1f KB · 边缘 %.0f", x.A.W, x.A.H, qa.KB, qa.Edge)
			x.DetailB = x.B.tier() + " · " + fmt.Sprintf("%d × %d · %.1f KB · 边缘 %.0f", x.B.W, x.B.H, qb.KB, qb.Edge)
			x.note("双图有差异，自动选择 " + x.Selected + " · " + x.Why)
		}
	}
	if x.Selected == "" {
		switch {
		case x.A.SHA != "" && x.B.SHA != "":
			x.Selected = "A"
			x.note("双图一致")
		case x.A.SHA != "":
			x.Single = true
			x.Selected = "A"
		case x.B.SHA != "":
			x.Single = true
			x.Selected = "B"
		default:
			x.note("无可用封面")
			return
		}
		if x.Single {
			x.note("仅一张可用，自动采用 " + x.Selected)
		}
	}
	if x.cover().wide() || x.cover().cropped() {
		x.note(x.cover().cropInfo())
	}
	if !x.cover().clearSize() {
		x.note("低分辨率，按原尺寸采用")
	}
}
