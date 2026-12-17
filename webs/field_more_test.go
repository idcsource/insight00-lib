package webs

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFormBool(t *testing.T) {
	sfc := StaticFields{"b": {Name: "b"}}
	conf := map[string]interface{}{"b": "true,bool,开关,,0,0"}
	cases := map[string]bool{"on": true, "1": true, "true": true, "yes": true, "off": false, "0": false, "false": false}
	for in, want := range cases {
		fd := newForm(t, conf, sfc, url.Values{"b": {in}})
		v, st := fd.Get("b", false)
		if st != CHECK_STATUS_OK || v.Bool != want {
			t.Fatalf("%q => %v %v", in, v.Bool, st)
		}
	}
	fd := newForm(t, conf, sfc, url.Values{"b": {"maybe"}})
	if _, st := fd.Get("b", false); st != CHECK_STATUS_ERROR {
		t.Fatalf("非法布尔值应ERROR，实际 %v", st)
	}
}

func TestFormRegular(t *testing.T) {
	sfc := StaticFields{"code": {Name: "code", Regular: `^[A-Z]{2}\d{4}$`}}
	conf := map[string]interface{}{"code": "true,regular,编号,,0,0"}
	fd := newForm(t, conf, sfc, url.Values{"code": {"AB1234"}})
	if v, st := fd.Get("code", false); st != CHECK_STATUS_OK || v.String != "AB1234" {
		t.Fatalf("正则通过 %v %v", v, st)
	}
	fd2 := newForm(t, conf, sfc, url.Values{"code": {"ab1234"}})
	if _, st := fd2.Get("code", false); st != CHECK_STATUS_ERROR {
		t.Fatalf("正则不通过应ERROR，实际 %v", st)
	}
	// 没配正则应在构造时报错
	if _, err := NewFormData(newMapConfig(map[string]interface{}{"code": "true,regular,编号,,0,0"}),
		StaticFields{"code": {Name: "code"}}, httptest.NewRequest("POST", "/", nil), 0); err == nil {
		t.Fatal("regular 类型缺少正则应报错")
	}
}

func TestFormJSON(t *testing.T) {
	sfc := StaticFields{"j": {Name: "j"}}
	conf := map[string]interface{}{"j": "true,json,数据,,0,0"}
	fd := newForm(t, conf, sfc, url.Values{"j": {`{"a":1}`}})
	v, st := fd.Get("j", false)
	if st != CHECK_STATUS_OK || v.String != `{"a":1}` {
		t.Fatalf("JSON 应原样保留 %q %v", v.String, st)
	}
	fd2 := newForm(t, conf, sfc, url.Values{"j": {`{a:1}`}})
	if _, st := fd2.Get("j", false); st != CHECK_STATUS_ERROR {
		t.Fatalf("非法 JSON 应ERROR，实际 %v", st)
	}
}

func TestFormMoney(t *testing.T) {
	sfc := StaticFields{"m": {Name: "m"}}
	conf := map[string]interface{}{"m": "true,money,金额,,0,1000"}
	fd := newForm(t, conf, sfc, url.Values{"m": {"12.345"}})
	v, st := fd.Get("m", false)
	if st != CHECK_STATUS_OK {
		t.Fatalf("金额状态 %v", st)
	}
	if v.Int != 1235 || v.String != "12.35" || v.Float != 12.35 {
		t.Fatalf("金额换算错误: cent=%d yuan=%v str=%q", v.Int, v.Float, v.String)
	}
	fd2 := newForm(t, conf, sfc, url.Values{"m": {"-1"}})
	if _, st := fd2.Get("m", false); st != CHECK_STATUS_ERROR {
		t.Fatalf("负数金额应ERROR，实际 %v", st)
	}
	fd3 := newForm(t, conf, sfc, url.Values{"m": {"2000"}})
	if _, st := fd3.Get("m", false); st != CHECK_STATUS_ERROR {
		t.Fatalf("超过上限应ERROR，实际 %v", st)
	}
}

func TestFormTimeDate(t *testing.T) {
	sfc := StaticFields{"t": {Name: "t"}, "d": {Name: "d"}}
	conf := map[string]interface{}{
		"t": "true,time,时间,,0,0",
		"d": "true,date,日期,,0,0",
	}
	fd := newForm(t, conf, sfc, url.Values{"t": {"09:30"}, "d": {"2026-12-17"}})
	v, st := fd.Get("t", false)
	if st != CHECK_STATUS_OK || v.Int != 9*3600+30*60 || v.String != "09:30:00" {
		t.Fatalf("时间解析 %v %v", v.Int, st)
	}
	d, st := fd.Get("d", false)
	if st != CHECK_STATUS_OK || d.String != "2026-12-17" {
		t.Fatalf("日期解析 %v %v", d, st)
	}
	want, _ := time.ParseInLocation("2006-01-02", "2026-12-17", time.Local)
	if d.Int != want.Unix() {
		t.Fatalf("日期 unix 不对: %d != %d", d.Int, want.Unix())
	}
	// 纯数字也认
	fd2 := newForm(t, conf, sfc, url.Values{"t": {"3723"}, "d": {"1765987200"}})
	if v, st := fd2.Get("t", false); st != CHECK_STATUS_OK || v.String != "01:02:03" {
		t.Fatalf("秒数时间解析 %v %v", v, st)
	}
	fd3 := newForm(t, conf, sfc, url.Values{"t": {"25:00"}, "d": {"2026-13-40"}})
	if _, st := fd3.Get("t", false); st != CHECK_STATUS_ERROR {
		t.Fatalf("非法时间应ERROR，实际 %v", st)
	}
	if _, st := fd3.Get("d", false); st != CHECK_STATUS_ERROR {
		t.Fatalf("非法日期应ERROR，实际 %v", st)
	}
}

func newMultipartForm(t *testing.T, conf map[string]interface{}, sfc StaticFields, files map[string][]struct{ Name, Body string }) *FormData {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for field, list := range files {
		for _, f := range list {
			fw, err := w.CreateFormFile(field, f.Name)
			if err != nil {
				t.Fatal(err)
			}
			fw.Write([]byte(f.Body))
		}
	}
	w.Close()
	r := httptest.NewRequest("POST", "/", &buf)
	r.Header.Set("Content-Type", w.FormDataContentType())
	fd, err := NewFormData(newMapConfig(conf), sfc, r, 0)
	if err != nil {
		t.Fatalf("NewFormData: %v", err)
	}
	return fd
}

func TestFormFileUpload(t *testing.T) {
	sfc := StaticFields{"avatar": {Name: "avatar", Accept: []string{".png", "jpg"}, MaxSize: 1024}}
	conf := map[string]interface{}{"avatar": "true,file,头像,,0,0"}

	fd := newMultipartForm(t, conf, sfc, map[string][]struct{ Name, Body string }{
		"avatar": {{Name: "a.png", Body: "PNGDATA"}},
	})
	fh, st := fd.GetFile("avatar")
	if st != CHECK_STATUS_OK || fh == nil || fh.Size != 7 {
		t.Fatalf("上传文件读取失败: %v %v", fh, st)
	}

	// 扩展名不在白名单
	fd2 := newMultipartForm(t, conf, sfc, map[string][]struct{ Name, Body string }{
		"avatar": {{Name: "a.exe", Body: "MZ"}},
	})
	if _, st := fd2.GetFile("avatar"); st != CHECK_STATUS_ERROR {
		t.Fatalf("非法扩展名应ERROR，实际 %v", st)
	}

	// 超过大小限制
	big := strings.Repeat("x", 2048)
	fd3 := newMultipartForm(t, conf, sfc, map[string][]struct{ Name, Body string }{
		"avatar": {{Name: "b.png", Body: big}},
	})
	if _, st := fd3.GetFile("avatar"); st != CHECK_STATUS_ERROR {
		t.Fatalf("超大文件应ERROR，实际 %v", st)
	}

	// 没有文件
	fd4 := newMultipartForm(t, conf, sfc, nil)
	if _, st := fd4.GetFile("avatar"); st != CHECK_STATUS_NO {
		t.Fatalf("没有文件应NO，实际 %v", st)
	}
}

func TestFormSaveFile(t *testing.T) {
	dir := t.TempDir()
	sfc := StaticFields{"f": {Name: "f"}}
	conf := map[string]interface{}{"f": "true,file,文件,,0,0"}
	fd := newMultipartForm(t, conf, sfc, map[string][]struct{ Name, Body string }{
		"f": {{Name: "../../evil.txt", Body: "hello"}},
	})
	path, err := fd.SaveFile("f", dir, "", false)
	if err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	if filepath.Dir(path) != dir {
		t.Fatalf("文件被写到目录外: %s", path)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "hello" {
		t.Fatalf("内容不对: %q", data)
	}
	// 不覆盖时同名再存要报错
	fd2 := newMultipartForm(t, conf, sfc, map[string][]struct{ Name, Body string }{
		"f": {{Name: "evil.txt", Body: "hello2"}},
	})
	if _, err := fd2.SaveFile("f", dir, "", false); err == nil {
		t.Fatal("同名文件不覆盖时应报错")
	}
	if _, err := fd2.SaveFile("f", dir, "", true); err != nil {
		t.Fatalf("允许覆盖时应成功: %v", err)
	}
}

func TestFormMultipleFiles(t *testing.T) {
	sfc := StaticFields{"fs": {Name: "fs"}}
	conf := map[string]interface{}{"fs": "true,file,文件,,0,0"}
	fd := newMultipartForm(t, conf, sfc, map[string][]struct{ Name, Body string }{
		"fs": {{Name: "1.txt", Body: "a"}, {Name: "2.txt", Body: "b"}},
	})
	all, st := fd.GetAll("fs", false)
	if st != CHECK_STATUS_OK || len(all) != 2 {
		t.Fatalf("多文件读取失败: %v %v", all, st)
	}
	if all[1].FileName() != "2.txt" {
		t.Fatalf("文件名 %q", all[1].FileName())
	}
}

func TestFormCheckAll(t *testing.T) {
	sfc := StaticFields{
		"title": {Name: "title", DisName: "标题"},
		"num":   {Name: "num", DisName: "数量"},
	}
	conf := map[string]interface{}{
		"title": "true,text,标题,,1,5",
		"num":   "true,int,数量,,0,10",
	}
	fd := newForm(t, conf, sfc, url.Values{"title": {""}, "num": {"abc"}})
	errs := fd.CheckAll(map[string]bool{"title": false, "num": false})
	if len(errs) != 2 {
		t.Fatalf("应有两条错误，实际 %v", errs)
	}
	if errs["数量"] == "" || errs["标题"] == "" {
		t.Fatalf("错误信息缺字段名: %v", errs)
	}
	ok := newForm(t, conf, sfc, url.Values{"title": {"abc"}, "num": {"1"}})
	if e := ok.CheckAll(map[string]bool{"title": false, "num": false}); len(e) != 0 {
		t.Fatalf("合法输入不应有错误: %v", e)
	}
}

func TestFormOutputHelpers(t *testing.T) {
	o := OneFormData{String: "a<b>&c"}
	if got := o.HTML(); !strings.Contains(got, "&lt;b&gt;") {
		t.Fatalf("HTML 输出未转义: %q", got)
	}
	o2 := OneFormData{String: "第一行\n第二行"}
	if got := o2.Multiline(false); got != "第一行<br>第二行" {
		t.Fatalf("换行转换错误: %q", got)
	}
	if got := o2.Multiline(true); got != "<p>第一行</p><p>第二行</p>" {
		t.Fatalf("段落转换错误: %q", got)
	}
}

func TestFormEscapeSwitch(t *testing.T) {
	sfc := StaticFields{"t": {Name: "t"}}
	conf := map[string]interface{}{"t": "true,text,文本,,0,0"}
	fd := newForm(t, conf, sfc, url.Values{"t": {"<b>x</b>"}})
	fd.SetEscape(false)
	if v, _ := fd.Get("t", false); v.String != "<b>x</b>" {
		t.Fatalf("关闭转义后应原样返回: %q", v.String)
	}
}
