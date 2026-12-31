package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"image/color"
	"image/jpeg"
	"io"
	"localmedia/dedup"
	"math"

	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Metadata struct {
	Directors, Genres, Tags                                            []string   `json:",omitempty"`
	Names                                                              []namePair `json:",omitempty"`
	EnglishStudio                                                      string     `json:",omitempty"`
	EnglishTitle, ChineseTitle, JapanesePlot, EnglishPlot, ChinesePlot string
	Plot                                                               string `json:"-"`
	ID, Original, Studio, Date, Page, ExtraPage                        string
	Actors                                                             []string
}
type Maker struct{ host, studio string }

var makers = map[string]Maker{
	"ACHJ": {"madonna-av.com", "Madonna"}, "JUR": {"madonna-av.com", "Madonna"}, "JUQ": {"madonna-av.com", "Madonna"}, "JUL": {"madonna-av.com", "Madonna"},
	"ATID": {"attackers.net", "Attackers"}, "ADN": {"attackers.net", "Attackers"},
	"DSOD": {"dasdas.jp", "DAS!"}, "DASS": {"dasdas.jp", "DAS!"},
	"SNOS": {"s1s1s1.com", "S1 NO.1 STYLE"}, "SONE": {"s1s1s1.com", "S1 NO.1 STYLE"}, "SSIS": {"s1s1s1.com", "S1 NO.1 STYLE"},
	"OKSN": {"www.mousouzoku-av.com", "ABC/妄想族"}, "DLDSS": {"dahlia-av.jp", "DAHLIA"},
	"MIDV": {"moodyz.com", "MOODYZ"}, "MIDE": {"moodyz.com", "MOODYZ"}, "MIAA": {"moodyz.com", "MOODYZ"},
	"IPX": {"ideapocket.com", "IdeaPocket"}, "IPZZ": {"ideapocket.com", "IdeaPocket"},
	"PRED": {"premium-beauty.com", "PREMIUM"}, "CJOD": {"chijo-heaven.com", "痴女ヘブン"},
}
var standardCode = regexp.MustCompile(`^[A-Z0-9]{1,15}-[0-9]{2,9}$`)
var supported = dedup.SupportedID

func channels(id string) (string, string) {
	p, n, _ := strings.Cut(strings.ToLower(id), "-")
	a, b := p, p
	switch p {
	case "dldss", "fsdss":
		a = "1" + p
		b = a
	case "hodv":
		a = "41hodv"
		b = "5642hodv"
	}
	return a + n, b + strings.Repeat("0", max(0, 5-len(n))) + n
}
func makerURL(id string) string {
	p, _, _ := strings.Cut(id, "-")
	mk, ok := makers[p]
	if !ok {
		return ""
	}
	code := strings.ReplaceAll(id, "-", "")
	if p == "DLDSS" {
		return "https://" + mk.host + "/works/" + strings.ToLower(code) + "/"
	}
	return "https://" + mk.host + "/works/detail/" + code
}

var tags = regexp.MustCompile(`(?s)<[^>]*>`)

func cleanText(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(s, " "))), " ")
}
func part(s, pattern string) string {
	m := regexp.MustCompile("(?is)" + pattern).FindStringSubmatch(s)
	if len(m) < 2 {
		return ""
	}
	return cleanText(m[1])
}
func parseMaker(id, s string) (Metadata, error) {
	p, _, _ := strings.Cut(id, "-")
	m := Metadata{ID: id, Studio: makers[p].studio, Page: makerURL(id)}
	code := strings.ReplaceAll(id, "-", "")
	a, b := channels(id)
	if m.Page == "" || !regexp.MustCompile(`(?i)cid=`+regexp.QuoteMeta(a)+`(?:[^a-z0-9_]|$)`).MatchString(s) {
		return Metadata{}, fmt.Errorf("商品编号不匹配")
	}
	switch p {
	case "DLDSS":
		if !strings.Contains(s, id+"_1200.jpg") {
			return Metadata{}, fmt.Errorf("未找到对应发行编号")
		}
		m.Original = part(s, `<h1>(.*?)</h1>`)
		m.Actors = strings.FieldsFunc(part(s, `出演女優</span>\s*<p>(.+?)</p>`), func(r rune) bool { return strings.ContainsRune("、,，/", r) })
		m.Date = part(s, `発売日</span>\s*<p>(.+?)</p>`)
	case "OKSN":
		if !strings.EqualFold(part(s, `>品番</dt>(.*?)</dd>`), code) {
			return Metadata{}, fmt.Errorf("原站品番不符")
		}
		m.Original = part(s, `<h1 class="ttl-works">(.*?)</h1>`)
		m.Studio = part(s, `>メーカー</dt>(.*?)</dd>`)
		m.Actors = strings.Fields(part(s, `>出演者</dt>(.*?)</dd>`))
		m.Date = part(s, `>発売日</dt>(.*?)</dd>`)
	default:
		v := part(s, `>品番</div>(.*?)>収録時間<`)
		if !regexp.MustCompile(`(?i)\b`+code+`\b`).MatchString(v) || !strings.Contains(strings.ToLower(s), "cid="+b) {
			return Metadata{}, fmt.Errorf("双编号未通过核对")
		}
		m.Original = part(s, `<h2 class="p-workPage__title">(.*?)</h2>`)
		_, act, ok := strings.Cut(s, `>女優</div>`)
		group, _, stop := strings.Cut(act, `<div class="th">`)
		if ok && stop {
			for _, v := range regexp.MustCompile(`(?is)/actress/detail/[^"]+">(.*?)</a>`).FindAllStringSubmatch(group, -1) {
				if name := cleanText(v[1]); name != "" {
					m.Actors = append(m.Actors, name)
				}
			}
		}
		m.Date = part(s, `/works/list/date/([0-9-]+)`)
	}
	date := regexp.MustCompile(`^([0-9]{4})[年/-]([0-9]{1,2})[月/-]([0-9]{1,2})日?$`).FindStringSubmatch(m.Date)
	if len(date) != 4 || m.Original == "" || m.Studio == "" || len(m.Actors) == 0 || len(m.Actors) > 100 || len(m.Original) > 3000 {
		return Metadata{}, fmt.Errorf("缺原名、演员或发行资料")
	}
	t, e := time.Parse("2006-1-2", strings.Join(date[1:], "-"))
	if e != nil {
		return Metadata{}, e
	}
	m.Date = t.Format("2006-01-02")
	// Only use an explicitly identified synopsis on the verified product page.
	if plot := safePlot(part(s, `<(?:p|div|section)\b[^>]*\bitemprop=["']description["'][^>]*>(.*?)</(?:p|div|section)>`)); hasKana(plot) && plot != m.Original {
		m.JapanesePlot = plot
	}
	return m, nil
}
func digest(d []byte) string { h := sha256.Sum256(d); return hex.EncodeToString(h[:]) }

type Library struct {
	siblingText    map[string]Metadata
	siblingArt     map[string][]Cover
	nextNotice     time.Time
	live           liveProgress
	googlePause    string
	google         *localViewer
	engine         string
	sessionDB      bool
	cooling        map[string]time.Time
	deferred       map[string]map[string]bool
	inMetadata     bool
	retryOnly      map[string]bool
	fresh          bool
	landed         map[string]string
	reasons        map[string]string
	visited        map[string]time.Time
	trace          []string
	workingID      string
	pageID         string
	pages          map[string]pageResult
	mode           string
	translate      bool
	dir            string
	offline        bool
	requests, hits int
	blocked        map[string]bool
}

func library(dir string, offline bool) *Library {
	return &Library{dir: dir, offline: offline, blocked: map[string]bool{}}
}
func readSmall(path string, limit int64) ([]byte, error) {
	st, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !dedup.NormalFile(st) || st.Size() > limit {
		return nil, fmt.Errorf("文件类型或大小异常")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	d, e := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(d)) > limit {
		return nil, fmt.Errorf("文件超限")
	}
	return d, e
}

// Use fixed HTTPS catalogue and explicitly enabled translation endpoints. Never send source paths or cookies.
func (l *Library) fetch(u string, limit int64) ([]byte, error) {
	if l.offline {
		return nil, fmt.Errorf("离线，未命中缓存")
	}
	return l.follow(u, limit)
}
func saveCache(path string, d []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), "part-*")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	_, e = f.Write(d)
	cl := f.Close()
	if e != nil {
		return e
	}
	if cl != nil {
		return cl
	}
	return os.Rename(name, path)
}
func (l *Library) makerMetadata(id string) (Metadata, error) {
	u := makerURL(id)
	if u == "" {
		return Metadata{}, fmt.Errorf("暂无该厂牌规则，请手动核对")
	}
	p := filepath.Join(l.dir, id+".json")
	var m Metadata
	if d, e := readSmall(p, 131072); !l.fresh && e == nil && json.Unmarshal(d, &m) == nil && m.ID == id && m.Page == u && m.Original != "" && len(m.Actors) > 0 && len(m.Date) == 10 && m.Studio != "" {
		l.hits++
		return m, nil
	}
	d, e := l.fetch(u, 3<<20)
	if e != nil {
		return Metadata{}, e
	}
	m, e = parseMaker(id, string(d))
	if e != nil {
		return Metadata{}, e
	}
	data, _ := json.MarshalIndent(m, "", "  ")
	_ = saveCache(p, data)
	return m, nil
}

type Cover struct {
	ParentW               int
	ParentSHA, Method     string
	CID, URL, SHA, Source string
	W, H                  int
	path                  string
}

func decode(pic *Cover, d []byte) error {
	cfg, e := jpeg.DecodeConfig(bytes.NewReader(d))
	if e != nil || cfg.Width > 4800 || cfg.Height > 6000 || min(cfg.Width, cfg.Height) < 64 || max(cfg.Width, cfg.Height) < 90 || cfg.Width*5 < cfg.Height*2 || cfg.Height*5 < cfg.Width*2 || cfg.Width == cfg.Height {
		return fmt.Errorf("图片尺寸不适用或不是 JPEG")
	}
	im, e := jpeg.Decode(bytes.NewReader(d))
	if e != nil {
		return e
	}
	var sum, sq, n float64
	for y := 0; y < cfg.Height; y += 9 {
		for x := 0; x < cfg.Width; x += 9 {
			v := float64(color.GrayModel.Convert(im.At(x, y)).(color.Gray).Y)
			sum += v
			sq += v * v
			n++
		}
	}
	if math.Sqrt(sq/n-sum*sum/(n*n)) < 15 {
		return fmt.Errorf("疑似占位图")
	}
	pic.W = cfg.Width
	pic.H = cfg.Height
	pic.SHA = digest(d)
	return nil
}
func (c Cover) File() string { return filepath.Base(c.path) }
func (l *Library) cover(channel, cid string, small, wide bool) (Cover, error) {
	u := "https://awsimgsrc.dmm.co.jp/pics_dig/" + channel + "/" + cid + "/" + cid + "ps.jpg"
	p := filepath.Join(l.dir, strings.Split(channel, "/")[0]+"-"+cid+".jpg")
	if small {
		u = "https://pics.dmm.co.jp/" + channel + "/" + cid + "/" + cid + "ps.jpg"
		p = filepath.Join(l.dir, "small-"+filepath.Base(p))
	}
	source := "DMM"
	if small {
		source = "DMM 小图"
	}
	if wide {
		source = "DMM 横图"
		u = strings.TrimSuffix(u, "ps.jpg") + "pl.jpg"
		p = filepath.Join(l.dir, "wide-"+filepath.Base(p))
	}
	return l.downloadCover(p, cid, u, source)
}
func (l *Library) downloadCover(p, cid, u, source string) (Cover, error) {
	var c Cover
	if md, e := readSmall(p+".json", 4096); !l.fresh && e == nil && json.Unmarshal(md, &c) == nil && c.CID == cid && c.URL == u {
		if d, e := readSmall(p, 10<<20); e == nil && digest(d) == c.SHA && decode(&c, d) == nil {
			l.hits++
			c.path = p
			c.Source = source
			return c, nil
		}
	}
	c = Cover{CID: cid, URL: u, Source: source}
	d, e := l.fetch(u, 10<<20)
	if e != nil {
		return Cover{}, e
	}
	d, e = coverJPEG(d)
	if e != nil {
		return Cover{}, e
	}
	if e = decode(&c, d); e != nil {
		return Cover{}, e
	}
	if e = saveCache(p, d); e != nil {
		return Cover{}, e
	}
	md, _ := json.Marshal(c)
	if e = saveCache(p+".json", md); e != nil {
		return Cover{}, e
	}
	c.path = p
	return c, nil
}
func (c Cover) wide() bool { return c.W > c.H }
func (c Cover) hd() bool   { return min(c.W, c.H) >= 700 && max(c.W, c.H) >= 1000 }
