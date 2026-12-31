package folder

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"localmedia/dedup"
	"localmedia/internal/session"
	"os"
	"path/filepath"
	"strings"
)

var videoExt = map[string]bool{".mp4": true, ".mkv": true, ".avi": true, ".mov": true, ".wmv": true, ".m4v": true, ".ts": true, ".m2ts": true, ".webm": true, ".rmvb": true, ".mpg": true, ".mpeg": true, ".flv": true, ".vob": true, ".mts": true, ".asf": true}

type item struct {
	Source, Folder, Destination, Reason string
	Info                                os.FileInfo
}

func samePath(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }
func under(a, b string) bool {
	r, e := filepath.Rel(b, a)
	return e == nil && (r == "." || r != ".." && !strings.HasPrefix(r, ".."+string(os.PathSeparator)) && !filepath.IsAbs(r))
}
func normalDir(path string) (os.FileInfo, error) {
	st, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || isReparseInfo(st) {
		return nil, fmt.Errorf("不是普通文件夹，拒绝处理：%s", path)
	}
	actual, e := filepath.EvalSymlinks(path)
	if e != nil {
		return nil, e
	}
	if !samePath(actual, path) {
		return nil, fmt.Errorf("路径被重定向，拒绝处理：%s", path)
	}
	return st, nil
}
func regular(path string) (os.FileInfo, error) {
	st, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 || isReparseInfo(st) {
		return nil, fmt.Errorf("不是普通文件或为链接")
	}
	return st, nil
}
func unchanged(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && a.Mode() == b.Mode()
}
func validStem(s string) bool {
	if s == "" || s == "." || s == ".." || strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") || strings.ContainsAny(s, `<>:"/\|?*`) {
		return false
	}
	for _, r := range s {
		if r < 32 {
			return false
		}
	}
	b := strings.ToUpper(strings.SplitN(s, ".", 2)[0])
	switch b {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return false
	}
	for _, p := range []string{"COM", "LPT"} {
		if strings.HasPrefix(b, p) && strings.Contains("123456789¹²³", strings.TrimPrefix(b, p)) && len([]rune(strings.TrimPrefix(b, p))) == 1 {
			return false
		}
	}
	return true
}

// One directory listing only: never descend into existing folders.
func plan(root string) ([]item, os.FileInfo, error) {
	ri, e := normalDir(root)
	if e != nil {
		return nil, nil, e
	}
	// On Windows an os.Lstat snapshot can lazily fetch its volume/file ID
	// on first comparison. Cache it now so a later replacement of equal
	// size and timestamp cannot be mistaken for the previewed file.
	if !os.SameFile(ri, ri) {
		return nil, nil, fmt.Errorf("无法核实根目录身份")
	}
	es, e := os.ReadDir(root)
	if e != nil {
		return nil, nil, e
	}
	names := map[string]bool{}
	counts := map[string]int{}
	sharedSidecar := false
	for _, d := range es {
		n := strings.ToLower(d.Name())
		names[n] = true
		if !d.IsDir() && videoExt[strings.ToLower(filepath.Ext(n))] {
			counts[strings.TrimSuffix(n, filepath.Ext(n))]++
		}
		if !d.IsDir() && (n == "movie.nfo" || n == "poster.jpg" || n == "poster.png" || n == "fanart.jpg" || n == "fanart.png" || n == "folder.jpg" || n == "folder.png" || n == "folder.nfo") {
			sharedSidecar = true
		}
	}
	var out []item
	for _, d := range es {
		name := d.Name()
		ext := filepath.Ext(name)
		if d.IsDir() || !videoExt[strings.ToLower(ext)] {
			continue
		}
		stem := strings.TrimSuffix(name, ext)
		low := strings.ToLower(stem)
		x := item{Source: filepath.Join(root, name), Folder: filepath.Join(root, stem)}
		x.Destination = filepath.Join(x.Folder, name)
		if !validStem(stem) {
			x.Reason = "文件夹名称不安全或无效"
		} else if counts[low] > 1 {
			x.Reason = "多个视频同名（扩展名不同）"
		} else if names[low] {
			x.Reason = "同名文件夹或文件已存在"
		} else if sharedSidecar {
			x.Reason = "目录存在公共元数据或封面，归属需人工核对"
		} else {
			// A matching stem followed by a separator may denote NFO, subtitle,
			// poster, or an alternate paired artifact; do not orphan it.
			for _, other := range es {
				n := strings.ToLower(other.Name())
				if strings.EqualFold(other.Name(), name) {
					continue
				}
				if strings.HasPrefix(n, low+".") || strings.HasPrefix(n, low+"-") || strings.HasPrefix(n, low+"_") || strings.HasPrefix(n, low+" ") {
					x.Reason = "存在同名或相关附件/文件，需人工核对"
					break
				}
			}
			if x.Reason == "" {
				x.Info, e = regular(x.Source)
				if e != nil || isReparse(d) || !os.SameFile(x.Info, x.Info) {
					x.Reason = "源文件属性无法确认或为链接"
				} else if x.Info.Size() == 0 {
					x.Reason = "零字节文件"
				}
			}
		}
		out = append(out, x)
	}
	return out, ri, nil
}
func ready(p []item) []item {
	var a []item
	for _, x := range p {
		if x.Reason == "" {
			a = append(a, x)
		}
	}
	return a
}
func equalReady(a, b []item) bool {
	if len(a) != len(b) {
		return false
	}
	for i, x := range a {
		y := b[i]
		if x.Source != y.Source || x.Destination != y.Destination || !unchanged(x.Info, y.Info) {
			return false
		}
	}
	return true
}
func protect(s string) string {
	q := strings.TrimLeft(s, " \t\r\n")
	if len(q) > 0 && strings.ContainsRune("=+-@", rune(q[0])) {
		return "'" + s
	}
	return s
}

type journal struct {
	file *os.File
	w    *csv.Writer
}

func newJournal(path string, h []string) (*journal, error) {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return nil, e
	}
	if _, e = f.Write([]byte{0xef, 0xbb, 0xbf}); e != nil {
		f.Close()
		return nil, e
	}
	j := &journal{f, csv.NewWriter(f)}
	if e = j.record(h...); e != nil {
		f.Close()
		return nil, e
	}
	return j, nil
}
func (j *journal) record(row ...string) error {
	a := make([]string, len(row))
	for i, v := range row {
		a[i] = protect(v)
	}
	if e := j.w.Write(a); e != nil {
		return e
	}
	j.w.Flush()
	if e := j.w.Error(); e != nil {
		return e
	}
	return j.file.Sync()
}
func (j *journal) close() error { return j.file.Close() }
func preview(dir string, p []item) error {
	return previewTo(dir, p, os.Stdout)
}
func previewTo(dir string, p []item, w io.Writer) error {
	j, e := newJournal(filepath.Join(dir, "整理预览.csv"), []string{"状态", "源文件", "拟新建文件夹", "拟目标文件", "说明", "识别番号（仅供参考）"})
	if e != nil {
		return e
	}
	defer j.close()
	for i, x := range p {
		s := "拟移动"
		if x.Reason != "" {
			s = "跳过"
		}
		id := dedup.InputID(filepath.Base(x.Source))
		if id == "" {
			id = "未唯一识别"
		}
		fmt.Fprintf(w, "[%d/%d] %s  预览  |  %s  %s  %s\n", i+1, len(p), id, filepath.Base(x.Source), s, x.Reason)
		if e = j.record(s, x.Source, x.Folder, x.Destination, x.Reason, id); e != nil {
			return e
		}
	}
	return nil
}

type moveFunc func(string, string) error

func executeOne(root string, rootInfo os.FileInfo, x item, mover moveFunc) (string, error) {
	// Paths must still be one folder below the approved root.
	if !samePath(filepath.Dir(x.Source), root) || !samePath(filepath.Dir(x.Folder), root) || !samePath(filepath.Dir(x.Destination), x.Folder) || filepath.Base(x.Destination) != filepath.Base(x.Source) || filepath.Base(x.Folder) != strings.TrimSuffix(filepath.Base(x.Source), filepath.Ext(x.Source)) {
		return "跳过", fmt.Errorf("目标不在授权目录层级")
	}
	nowRoot, e := normalDir(root)
	if e != nil || !os.SameFile(rootInfo, nowRoot) {
		return "跳过", fmt.Errorf("根目录身份改变或无法核实")
	}
	now, e := regular(x.Source)
	if e != nil || !unchanged(x.Info, now) {
		return "跳过", fmt.Errorf("源文件变化或不可核实")
	}
	// Mkdir is exclusive; never use an existing folder. No deletion/cleanup.
	if e = os.Mkdir(x.Folder, 0700); e != nil {
		return "跳过", fmt.Errorf("不能独占新建文件夹：%w", e)
	}
	if _, e = normalDir(x.Folder); e != nil {
		return "停止（已新建文件夹，未移动）", e
	}
	now, e = regular(x.Source)
	if e != nil || !unchanged(x.Info, now) {
		return "停止（已新建文件夹，未移动）", fmt.Errorf("源文件变化或不可核实")
	}
	if _, e = os.Lstat(x.Destination); !os.IsNotExist(e) {
		return "停止（已新建文件夹，未移动）", fmt.Errorf("目标已存在或不可核实")
	}
	// On Windows the mover is MoveFileExW, which never replaces or copies
	// an existing destination and does not do cross-volume copy/delete.
	if e = mover(x.Source, x.Destination); e != nil {
		return "停止（已新建文件夹，移动失败）", e
	}
	moved, e := regular(x.Destination)
	if e != nil || moved.Size() != x.Info.Size() || !moved.ModTime().Equal(x.Info.ModTime()) || !os.SameFile(x.Info, moved) {
		return "停止（移动后需人工核对）", fmt.Errorf("目标属性或文件身份未能验证；不要再次移动")
	}
	if _, e = os.Lstat(x.Source); !os.IsNotExist(e) {
		return "停止（移动后需人工核对）", fmt.Errorf("原路径仍存在或状态不确定")
	}
	return "成功", nil
}
func execute(root string, ri os.FileInfo, p []item, dir string, mover moveFunc, w io.Writer) error {
	return executeSelection(root, ri, p, dir, mover, w, nil)
}
func executeSelection(root string, ri os.FileInfo, p []item, dir string, mover moveFunc, w io.Writer, selection *moveSelection) error {
	// Rebuild plan after confirmation; new/changed items are never implicitly included.
	fresh, rootNow, e := plan(root)
	if e != nil || !os.SameFile(ri, rootNow) || !equalReady(ready(p), ready(fresh)) {
		return fmt.Errorf("预览后目录或候选发生变化，已拒绝执行；请重新扫描")
	}
	batch := ready(p)
	if selection != nil {
		// Always compare the complete snapshot before narrowing to the explicit selection.
		if e = selection.validate(); e != nil {
			return e
		}
		batch = selection.filter(batch)
		if len(batch) == 0 || len(batch) != len(selection.keys) {
			return fmt.Errorf("请重新核对勾选的目标")
		}
	}
	j, e := newJournal(filepath.Join(dir, "执行记录.csv"), []string{"状态", "源文件", "目标文件", "说明"})
	if e != nil {
		return e
	}
	defer j.close()
	good := 0
	for i, x := range batch {
		if selection != nil && selection.before != nil {
			if e = selection.before(i+1, len(batch)); e != nil {
				return e
			}
		}
		// Record intended change durably before doing it.
		if e = j.record("即将处理", x.Source, x.Destination, ""); e != nil {
			return e
		}
		s, err := executeOne(root, ri, x, mover)
		detail := ""
		if err != nil {
			detail = err.Error()
		}
		if selection != nil && selection.after != nil {
			selection.after(selection.keys[x.Source], s, detail)
		}
		if e = j.record(s, x.Source, x.Destination, detail); e != nil {
			return fmt.Errorf("执行记录写入失败，停止后续操作：%w", e)
		}
		fmt.Fprintf(w, "[%d/%d] %s  移动  |  %s  %s\n", i+1, len(batch), filepath.Base(x.Source), s, detail)
		if s == "成功" {
			good++
		}
		if err != nil {
			return fmt.Errorf("已成功 %d 个；遇到异常停止，请检查执行记录：%w", good, err)
		}
	}
	fmt.Fprintf(w, "完成：%d 个视频已进入各自同名文件夹。\n", good)
	return nil
}

// Blank or invalid input leaves the preview active. A complete line with
// 1 confirms the move, 2 confirms cancellation; input interruption fails safe.
func confirmMove(r *bufio.Reader, w io.Writer) (bool, error) {
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return false, err
		}
		switch strings.TrimSpace(line) {
		case "1":
			return true, nil
		case "2":
			return false, nil
		default:
			fmt.Fprint(w, "请输入 1 回车确认移动，或 2 回车确认取消（空回车无操作）。\n> ")
		}
	}
}

func Run(r *bufio.Reader, state *session.State) error {
	setupConsole()
	fmt.Println("本地影音 LocalMedia · 分文件夹 | Windows 离线版\n仅处理所选目录直属视频，不递归、不删除、不覆盖、不改视频文件名。\n先预览，明确输入 1 并回车才移动。")
	raw, err := state.Directory(r, "选择分文件夹目录（只处理直属视频）")
	if err != nil {
		return err
	}
	root, e := filepath.Abs(raw)
	if e != nil {
		fmt.Println(e)
		return nil
	}
	p, ri, e := plan(root)
	if e != nil {
		fmt.Println("扫描失败：", e)
		return nil
	}
	state.Last = root
	dir, e := localOutput([]string{root})
	if e != nil {
		fmt.Println("无法创建安全的本机报告目录，未执行：", e)
		return nil
	}
	if exe, err := os.Executable(); err == nil {
		if err = dedup.LoadRules(filepath.Dir(exe)); err != nil {
			fmt.Println("预览番号规则读取异常", err)
		}
	}
	if e = preview(dir, p); e != nil {
		fmt.Println("预览写入失败，未执行：", e)
		return nil
	}
	fmt.Printf("\n目录：%s\n发现 %d 个直属视频，拟移动 %d 个，跳过 %d 个。\n报告：%s\n", root, len(p), len(ready(p)), len(p)-len(ready(p)), dir)
	openReport(dir)
	if len(ready(p)) == 0 {
		fmt.Println("没有符合条件的文件。")
		return nil
	}
	fmt.Printf("请先检查「整理预览.csv」。将 %d 个视频移动到各自同名文件夹。\n1 = 确认移动（输入1回车）\n2 = 确认取消（输入2回车）\n> ", len(ready(p)))
	confirmed, inputErr := confirmMove(r, os.Stdout)
	if inputErr != nil {
		fmt.Println("输入中断，未移动任何文件。")
		return nil
	}
	if !confirmed {
		fmt.Println("已取消，未创建源目录下的文件夹、未移动文件。")
		return nil
	}
	if e = execute(root, ri, p, dir, moveNoReplace, os.Stdout); e != nil {
		fmt.Println(e)
	}
	fmt.Println("查看执行记录所在目录：", dir)
	return nil
}
