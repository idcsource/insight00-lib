package webs

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func newForm(t *testing.T, conf map[string]interface{}, sfc StaticFields, form url.Values) *FormData {
	t.Helper()
	r := httptest.NewRequest("POST", "/", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	fd, err := NewFormData(newMapConfig(conf), sfc, r, 0)
	if err != nil {
		t.Fatalf("NewFormData 失败: %v", err)
	}
	return fd
}

func TestFormGetBasic(t *testing.T) {
	sfc := StaticFields{
		"title": {Name: "title"},
		"num":   {Name: "num"},
		"off":   {Name: "off"},
	}
	conf := map[string]interface{}{
		"title": "true,text,标题,说明,1,100",
		"num":   "true,int,数量,,0,0",
		// off 没有配置，应当按不使用处理
	}
	form := url.Values{"title": {"<b>你好</b>"}, "num": {"42"}, "off": {"ignored"}}
	fd := newForm(t, conf, sfc, form)

	v, st := fd.Get("title", false)
	if st != CHECK_STATUS_OK {
		t.Fatalf("title 状态 %v", st)
	}
	if strings.Contains(v.String, "<b>") {
		t.Fatalf("文本没有被转义: %q", v.String)
	}
	n, st := fd.Get("num", false)
	if st != CHECK_STATUS_OK || n.Int != 42 {
		t.Fatalf("num=%d 状态=%v", n.Int, st)
	}
	// 配置里没有的字段按不使用处理
	if _, st := fd.Get("off", false); st != CHECK_STATUS_OK {
		t.Fatalf("未配置字段应为OK，实际 %v", st)
	}
	// 不存在的字段
	if _, st := fd.Get("nope", false); st != CHECK_STATUS_ERROR {
		t.Fatalf("未知字段应ERROR，实际 %v", st)
	}
}

func TestFormNullAndRequired(t *testing.T) {
	sfc := StaticFields{"a": {Name: "a"}}
	conf := map[string]interface{}{"a": "true,text,字段A,,0,10"}
	fd := newForm(t, conf, sfc, url.Values{"a": {"  "}})
	if _, st := fd.Get("a", true); st != CHECK_STATUS_NULL {
		t.Fatalf("允许为空时应返回NULL，实际 %v", st)
	}
	if _, st := fd.Get("a", false); st != CHECK_STATUS_NO {
		t.Fatalf("不允许为空时应返回NO，实际 %v", st)
	}
}

// 旧实现在这里会 s[i+1] 越界panic
func TestFormPasswordTwoShort(t *testing.T) {
	sfc := StaticFields{"pw": {Name: "pw"}}
	conf := map[string]interface{}{"pw": "true,password_2,密码,,0,0"}
	fd := newForm(t, conf, sfc, url.Values{"pw": {"onlyone"}})
	if _, st := fd.Get("pw", false); st != CHECK_STATUS_ERROR {
		t.Fatalf("缺少第二遍密码应返回ERROR，实际 %v", st)
	}
}

func TestFormGetAll(t *testing.T) {
	sfc := StaticFields{"tag": {Name: "tag"}}
	conf := map[string]interface{}{"tag": "true,text,标签,,0,20"}
	fd := newForm(t, conf, sfc, url.Values{"tag": {"a", "b", "c"}})
	all, st := fd.GetAll("tag", false)
	if st != CHECK_STATUS_OK || len(all) != 3 {
		t.Fatalf("GetAll=%v 状态=%v", all, st)
	}
	if all[2].String != "c" {
		t.Fatalf("第三个值=%q", all[2].String)
	}
}

func TestFormEnumAndMark(t *testing.T) {
	sfc := StaticFields{
		"level": {Name: "level", EnumString: []string{"debug", "info", "warn"}},
		"mark":  {Name: "mark"},
		"code":  {Name: "code", EnumInt: []int64{1, 3, 5}},
	}
	conf := map[string]interface{}{
		"level": "true,enum,级别,,0,10",
		"mark":  "true,mark,标记,,0,20",
		"code":  "true,enumi,编码,,0,0",
	}
	fd := newForm(t, conf, sfc, url.Values{
		"level": {"info"}, "mark": {"abc-1"}, "code": {"3"},
	})
	if _, st := fd.Get("level", false); st != CHECK_STATUS_OK {
		t.Fatalf("枚举值应通过，实际 %v", st)
	}
	if _, st := fd.Get("mark", false); st != CHECK_STATUS_OK {
		t.Fatalf("mark 应通过，实际 %v", st)
	}
	if v, st := fd.Get("code", false); st != CHECK_STATUS_OK || v.Int != 3 {
		t.Fatalf("整数枚举 %v %d", st, v.Int)
	}

	fd2 := newForm(t, conf, sfc, url.Values{
		"level": {"nope"}, "mark": {"a b"}, "code": {"4"},
	})
	if _, st := fd2.Get("level", false); st != CHECK_STATUS_ERROR {
		t.Fatalf("非枚举值应ERROR，实际 %v", st)
	}
	if _, st := fd2.Get("mark", false); st != CHECK_STATUS_ERROR {
		t.Fatalf("mark 含空格应ERROR，实际 %v", st)
	}
	if _, st := fd2.Get("code", false); st != CHECK_STATUS_ERROR {
		t.Fatalf("整数枚举外的值应ERROR，实际 %v", st)
	}
}

func TestFormFields(t *testing.T) {
	sfc := StaticFields{"a": {Name: "a"}, "b": {Name: "b"}}
	conf := map[string]interface{}{
		"a": "true,text,A,,0,10",
		"b": "true,int,B,,0,0",
	}
	fd := newForm(t, conf, sfc, url.Values{"a": {"x"}, "b": {"2"}})
	data, st := fd.Fields(map[string]bool{"a": false, "b": false})
	if st != CHECK_STATUS_OK {
		t.Fatalf("Fields 状态 %v", st)
	}
	if data["a"].String != "x" || data["b"].Int != 2 {
		t.Fatalf("Fields=%v", data)
	}
	// 有一个不合法就整体失败
	fd2 := newForm(t, conf, sfc, url.Values{"a": {"x"}, "b": {"abc"}})
	if _, st := fd2.Fields(map[string]bool{"a": false, "b": false}); st == CHECK_STATUS_OK {
		t.Fatal("应整体失败")
	}
}

func TestFormConfigErrors(t *testing.T) {
	sfc := StaticFields{"a": {Name: "a"}}
	// 类型写错
	if _, err := NewFormData(newMapConfig(map[string]interface{}{"a": "true,unknown,A,,0,10"}), sfc, httptest.NewRequest("POST", "/", nil), 0); err == nil {
		t.Fatal("未知类型应在构造时返回错误")
	}
	// 最小值不是数字
	if _, err := NewFormData(newMapConfig(map[string]interface{}{"a": "true,text,A,,x,10"}), sfc, httptest.NewRequest("POST", "/", nil), 0); err == nil {
		t.Fatal("非法最小值应返回错误")
	}
	// 启用但没写类型
	if _, err := NewFormData(newMapConfig(map[string]interface{}{"a": "true"}), sfc, httptest.NewRequest("POST", "/", nil), 0); err == nil {
		t.Fatal("启用字段没有类型应返回错误")
	}
	// nil request
	if _, err := NewFormData(newMapConfig(nil), sfc, nil, 0); err == nil {
		t.Fatal("nil request 应返回错误")
	}
	// nil config
	if _, err := NewFormData(nil, sfc, httptest.NewRequest("POST", "/", nil), 0); err == nil {
		t.Fatal("nil config 应返回错误")
	}
}

func TestNewWebNilConfig(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("nil config 应给出明确的panic提示")
		}
	}()
	NewWeb(nil, nil)
}
