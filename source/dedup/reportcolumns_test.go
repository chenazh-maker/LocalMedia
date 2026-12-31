package dedup

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestReportColumns(t *testing.T) {
	root := filepath.Join("nas", "oldvideo")
	backup := filepath.Join("nas", "usbshare1", "oldvideo")
	nestedRoot := filepath.Join(root, "分类A")
	for _, tc := range []struct{ root, rel, category, subfolder, name string }{
		{root, filepath.Join("LTX", "ABC123.mp4"), filepath.Join("oldvideo", "LTX"), "", "ABC123.mp4"},
		{root, filepath.Join("Julia", "中文片名", "ABC123C.mp4"), filepath.Join("oldvideo", "Julia"), "中文片名", "ABC123C.mp4"},
		{root, filepath.Join("一级", "二级", "三级", "ABC123.mp4"), filepath.Join("oldvideo", "一级"), filepath.Join("二级", "三级"), "ABC123.mp4"},
		{backup, "ABC123.mp4", "oldvideo", "", "ABC123.mp4"},
		{nestedRoot, filepath.Join("ABC123", "乱码.mp4"), filepath.Join("分类A", "ABC123"), "", "乱码.mp4"},
	} {
		path := filepath.Join(tc.root, tc.rel)
		e := &Entry{ID: "ABC-123", Root: tc.root, Path: path, Rel: tc.rel, CandidateIDs: []string{"ABC-123", "XXX-999"}, Decision: "风险", Status: "判断", Site: "位置", Source: "来源"}
		r := row(e, "修改时间")
		if len(r) != len(header) || !reflect.DeepEqual(header[:6], []string{"番号", "所属文件夹", "下级文件夹", "文件名", "完整路径", "全部候选编号"}) || !reflect.DeepEqual(r[:10], []string{"ABC-123", tc.category, tc.subfolder, tc.name, path, "ABC-123 / XXX-999", "风险", "判断", "位置", "来源"}) {
			t.Fatalf("unexpected columns: %v, %v", header, r)
		}
	}
}
