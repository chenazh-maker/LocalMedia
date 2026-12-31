package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Header-only reader. Skip payloads by declared sizes, never scan for frames
// or estimate duration from bitrate. Unknown or damaged files yield zero.
type headerReader struct {
	r      io.ReaderAt
	size   int64
	budget int
}

func (h *headerReader) get(at int64, n int) []byte {
	if at < 0 || n < 1 || n > 64 || at > h.size-int64(n) || n > h.budget {
		return nil
	}
	h.budget -= n
	b := make([]byte, n)
	if _, e := h.r.ReadAt(b, at); e != nil {
		return nil
	}
	return b
}
func videoDuration(p, stamp string) int64 {
	ext := strings.ToLower(filepath.Ext(p))
	switch ext {
	case ".mp4", ".mov", ".m4v", ".mkv", ".webm", ".avi":
	default:
		return 0
	}
	if stamp == "" || !subPlain(filepath.Dir(p)) || subVideoStamp(p) != stamp {
		return 0
	}
	orig, e := os.Lstat(p)
	if e != nil || !dedup.NormalFile(orig) {
		return 0
	}
	f, e := os.Open(p)
	if e != nil {
		return 0
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !os.SameFile(st, orig) || !dedup.NormalFile(st) {
		return 0
	}
	h := &headerReader{f, st.Size(), 16384}
	var ms float64
	switch ext {
	case ".mkv", ".webm":
		ms = h.matroska()
	case ".avi":
		ms = h.avi()
	default:
		ms = h.mp4()
	}
	if !(ms >= 1 && ms <= 7*24*3600000) {
		return 0
	}
	return int64(math.Round(ms))
}
func (h *headerReader) mp4() float64 {
	be := binary.BigEndian
	end := h.size
	movie := false
	for p := int64(0); p+8 <= end; {
		b := h.get(p, 8)
		if b == nil {
			return 0
		}
		n := int64(be.Uint32(b))
		body := p + 8
		if n == 0 {
			n = end - p
		} else if n == 1 {
			l := h.get(body, 8)
			if l == nil {
				return 0
			}
			n = int64(be.Uint64(l))
			body += 8
		}
		if n < body-p || n > end-p {
			return 0
		}
		typ := string(b[4:])
		if !movie && typ == "moov" {
			movie = true
			end = p + n
			p = body
			continue
		}
		if movie && typ == "mvhd" {
			if p+n-body < 20 {
				return 0
			}
			x := h.get(body, 20)
			if x == nil {
				return 0
			}
			switch x[0] {
			case 0:
				dur := be.Uint32(x[16:])
				if dur == math.MaxUint32 {
					return 0
				}
				return float64(dur) * 1000 / float64(be.Uint32(x[12:]))
			case 1:
				if p+n-body < 32 {
					return 0
				}
				z := h.get(body+20, 12)
				if z == nil {
					return 0
				}
				return float64(be.Uint64(z[4:])) * 1000 / float64(be.Uint32(z))
			}
			return 0
		}
		p += n
	}
	return 0
}
func (h *headerReader) avi() float64 {
	b := h.get(0, 24)
	if b == nil || string(b[:4]) != "RIFF" || string(b[8:16]) != "AVI LIST" || string(b[20:]) != "hdrl" {
		return 0
	}
	x := h.get(24, 28)
	if x == nil || string(x[:4]) != "avih" || binary.LittleEndian.Uint32(x[4:]) < 20 {
		return 0
	}
	return float64(binary.LittleEndian.Uint32(x[8:])) * float64(binary.LittleEndian.Uint32(x[24:])) / 1000
}
func (h *headerReader) vint(p *int64, id bool) (int64, bool) {
	x := h.get(*p, 1)
	if x == nil || x[0] == 0 {
		return 0, false
	}
	n := 1
	mask := byte(128)
	for x[0]&mask == 0 {
		mask >>= 1
		n++
	}
	if id && n > 4 {
		return 0, false
	}
	b := h.get(*p, n)
	if b == nil {
		return 0, false
	}
	*p += int64(n)
	if !id {
		b[0] &= mask - 1
	}
	var a int64
	for _, v := range b {
		a = a<<8 | int64(v)
	}
	if !id && a == (1<<(7*n))-1 {
		return -1, true
	}
	return a, true
}
func (h *headerReader) matroska() float64 {
	var p int64
	end := h.size
	stage := 0
	scale := float64(1000000)
	var duration float64
	for p < end {
		id, ok := h.vint(&p, true)
		if !ok {
			return 0
		}
		n, ok := h.vint(&p, false)
		if !ok || n > end-p {
			return 0
		}
		if stage == 0 && id == 0x18538067 {
			if n >= 0 {
				end = p + n
			}
			stage = 1
			continue
		}
		if n < 0 {
			return 0
		}
		if stage == 1 && id == 0x1549a966 {
			end = p + n
			stage = 2
			continue
		}
		if id == 0x1f43b675 {
			return 0
		}
		if stage == 2 && (id == 0x2ad7b1 || id == 0x4489) {
			if n < 1 || n > 8 {
				return 0
			}
			b := h.get(p, int(n))
			if b == nil {
				return 0
			}
			if id == 0x2ad7b1 {
				scale = 0
				for _, v := range b {
					scale = scale*256 + float64(v)
				}
			} else if n == 4 {
				duration = float64(math.Float32frombits(binary.BigEndian.Uint32(b)))
			} else if n == 8 {
				duration = math.Float64frombits(binary.BigEndian.Uint64(b))
			}
		}
		p += n
	}
	return duration * scale / 1000000
}
func durationHint(ms, end int64) string {
	if ms <= 0 {
		return "容器时长未知"
	}
	s := "视频时长 " + subClock(ms)
	if end > 0 {
		delta := float64(end-ms) / 1000
		s += fmt.Sprintf(" · 字幕末尾差 %+.1f 秒", delta)
	}
	return s
}

type captionLine struct {
	At, End int64
	Text    string
}

func (t *guiSubTask) samples(q guiRequest) (guiResult, error) {
	i, e := strconv.Atoi(q.Key)
	j := q.Picks[q.Key]
	if e != nil || i < 1 || i > len(t.rows) || j < 1 || j > len(t.rows[i-1].Options) {
		return guiResult{}, fmt.Errorf("无效的候选字幕")
	}
	o := t.rows[i-1].Options[j-1]
	cues, _ := subParse(subDecode(o.data, 0))
	if len(cues) == 0 {
		return guiResult{}, fmt.Errorf("无可显示的字幕内容")
	}
	out := make([]captionLine, 0, len(cues))
	for _, x := range cues {
		out = append(out, captionLine{x.start, x.end, x.line})
	}
	return guiResult{Kind: "captions", Data: out}, nil
}
