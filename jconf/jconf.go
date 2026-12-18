// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ]
// Stephen Fire Meditation Qin [ 火志溟 ] -> stephenfmqin@gmail.com
// This source code is governed by GNU LGPL v3 license

package jconf

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"

	"github.com/idcsource/insight00-lib/base"
)

// 节点分隔符，形如“abcd>dbce>dddd>dee”
const nodeSeparator = ">"

// NewJsonConf 创建配置文件对象
func NewJsonConf() (jsonconf *JsonConf) {
	return &JsonConf{json: make(map[string]interface{})}
}

// NewJsonConfFromMap 用一个已有的map创建配置对象（直接使用该map，不做深拷贝）
func NewJsonConfFromMap(m map[string]interface{}) (jsonconf *JsonConf) {
	if m == nil {
		m = make(map[string]interface{})
	}
	return &JsonConf{json: m}
}

// Map 返回配置内部的map。注意：这是内部结构，直接修改会影响配置内容
func (j *JsonConf) Map() map[string]interface{} {
	return j.json
}

// ReadFile 从JSON文件中读取配置（会替换当前全部内容）
func (j *JsonConf) ReadFile(fname string) (err error) {
	fname = base.LocalFile(fname)
	data, err := os.ReadFile(fname)
	if err != nil {
		return fmt.Errorf("jconf: %v", err)
	}
	if err = j.ReadString(string(data)); err != nil {
		return fmt.Errorf("jconf: %s: %v", fname, err)
	}
	return nil
}

// ReadString 从JSON字符串中读取配置（会替换当前全部内容）
func (j *JsonConf) ReadString(jsonstream string) (err error) {
	m := make(map[string]interface{})
	if err = json.Unmarshal([]byte(jsonstream), &m); err != nil {
		return fmt.Errorf("jconf: JSON格式错误: %v", err)
	}
	if m == nil { // 输入是 null 的情况
		m = make(map[string]interface{})
	}
	j.json = m
	return nil
}

// WriteFile 把配置写回文件（缩进格式的JSON，权限0644）
func (j *JsonConf) WriteFile(fname string) (err error) {
	fname = base.LocalFile(fname)
	out, err := j.OutputJson()
	if err != nil {
		return err
	}
	if err = os.WriteFile(fname, []byte(out+"\n"), 0644); err != nil {
		return fmt.Errorf("jconf: %v", err)
	}
	return nil
}

// GetValue 从某个节点捡出配置，并返回interface{}
func (j *JsonConf) GetValue(node string) (oneNodeVal interface{}, err error) {
	// 空节点表示整个根，方便 GetStruct("") 一次装进配置结构体
	if strings.TrimSpace(node) == "" {
		return j.json, nil
	}
	nodes, err := splitNode(node)
	if err != nil {
		return nil, err
	}
	parent, err := j.parentMap(nodes)
	if err != nil {
		return nil, err
	}
	last := nodes[len(nodes)-1]
	val, ok := parent[last]
	if ok == false {
		return nil, fmt.Errorf("jconf: 没有键 %q（节点 %q）", last, node)
	}
	return val, nil
}

// Has 判断某个节点是否存在
func (j *JsonConf) Has(node string) bool {
	_, err := j.GetValue(node)
	return err == nil
}

// GetString 从某个节点捡出配置，并返回string
func (j *JsonConf) GetString(node string) (str string, err error) {
	val, err := j.GetValue(node)
	if err != nil {
		return "", err
	}
	ok := false
	if str, ok = val.(string); ok == false {
		return "", typeErr(node, "字符串", val)
	}
	return str, nil
}

// GetInt64 从某个节点捡出配置，并返回int64。
// JSON数字解析出来是float64，这里同时容忍int、int64、json.Number和纯数字字符串。
func (j *JsonConf) GetInt64(node string) (i64 int64, err error) {
	val, err := j.GetValue(node)
	if err != nil {
		return 0, err
	}
	if i64, err = toInt64(val); err != nil {
		return 0, typeErr(node, "整数", val)
	}
	return i64, nil
}

// GetFloat64 从某个节点捡出配置，并返回float64
func (j *JsonConf) GetFloat64(node string) (f64 float64, err error) {
	val, err := j.GetValue(node)
	if err != nil {
		return 0, err
	}
	if f64, err = toFloat64(val); err != nil {
		return 0, typeErr(node, "浮点数", val)
	}
	return f64, nil
}

// GetBool 从某个节点捡出配置，并返回bool
func (j *JsonConf) GetBool(node string) (b bool, err error) {
	val, err := j.GetValue(node)
	if err != nil {
		return false, err
	}
	if b, err = toBool(val); err != nil {
		return false, typeErr(node, "布尔值", val)
	}
	return b, nil
}

// GetEnum 从某个节点捡出配置，并返回枚举，枚举的样式为“a,b,c,d,e”的用逗号分割的字符串，返回为[]string
func (j *JsonConf) GetEnum(node string) (em []string, err error) {
	val, err := j.GetValue(node)
	if err != nil {
		return nil, err
	}
	switch v := val.(type) {
	case string:
		em = strings.Split(v, ",")
		for i, one := range em {
			em[i] = strings.TrimSpace(one)
		}
		return em, nil
	case []interface{}:
		em = make([]string, 0, len(v))
		for _, one := range v {
			em = append(em, fmt.Sprint(one))
		}
		return em, nil
	}
	return nil, typeErr(node, "枚举", val)
}

// GetArray 从某个节点捡出配置，并返回数组，返回为[]interface{}
func (j *JsonConf) GetArray(node string) (ar []interface{}, err error) {
	val, err := j.GetValue(node)
	if err != nil {
		return nil, err
	}
	var ok bool
	if ar, ok = val.([]interface{}); ok == false {
		return nil, typeErr(node, "数组", val)
	}
	return ar, nil
}

// GetStruct 从某个节点捡出配置，并返回你想要的数据结构，使用方法如下：
//
//	type Blocks struct {
//		Name  string `json:"name"`
//		Path  string `json:"path"`
//		Token string `json:"token"`
//	}
//
//	var blocc []Blocks
//	err = conf.GetStruct("blocks", &blocc)
func (j *JsonConf) GetStruct(node string, v interface{}) (err error) {
	val, err := j.GetValue(node)
	if err != nil {
		return err
	}
	data, err := json.Marshal(val)
	if err != nil {
		return fmt.Errorf("jconf: %v", err)
	}
	if err = checkPointer(v); err != nil {
		return err
	}
	if err = json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("jconf: %v", err)
	}
	return nil
}

// GetNode 从某个节点下捡出节点，成为新的JsonConf。
// 注意：新实例与父实例共享同一份map，对新实例的修改会反映到父配置中。
func (j *JsonConf) GetNode(node string) (newjconf *JsonConf, err error) {
	val, err := j.GetValue(node)
	if err != nil {
		return nil, err
	}
	b, ok := val.(map[string]interface{})
	if ok == false {
		return nil, typeErr(node, "节点", val)
	}
	return &JsonConf{json: b}, nil
}

// SetValue 修改某个节点的值，可接受单一的值，也可以接受结构体、map、数组
func (j *JsonConf) SetValue(node string, value interface{}) (err error) {
	nodes, err := splitNode(node)
	if err != nil {
		return err
	}
	parent, err := j.parentMap(nodes)
	if err != nil {
		return err
	}
	parent[nodes[len(nodes)-1]] = normalizeValue(value)
	return nil
}

// SetValueForce 修改某个节点的值，节点路径不存在时自动创建
func (j *JsonConf) SetValueForce(node string, value interface{}) (err error) {
	nodes, err := splitNode(node)
	if err != nil {
		return err
	}
	parent, err := j.parentMapCreate(nodes)
	if err != nil {
		return err
	}
	parent[nodes[len(nodes)-1]] = normalizeValue(value)
	return nil
}

// AddValueInRoot 在根节点下添加一个节点，可接受单一的值，也可以接受结构体、map、数组
func (j *JsonConf) AddValueInRoot(name string, value interface{}) (err error) {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("jconf: 节点名不能为空")
	}
	if _, ok := j.json[name]; ok == true {
		return fmt.Errorf("jconf: 节点 %q 已经存在", name)
	}
	j.json[name] = normalizeValue(value)
	return nil
}

// AddValue 添加一个节点，node 为父节点路径，name 为新节点名
func (j *JsonConf) AddValue(node string, name string, value interface{}) (err error) {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("jconf: 节点名不能为空")
	}
	nodes, err := splitNode(node)
	if err != nil {
		return err
	}
	parent, err := j.parentMap(nodes)
	if err != nil {
		return err
	}
	// node 指向的必须是节点而不是值
	if _, ok := parent[nodes[len(nodes)-1]].(map[string]interface{}); ok == false {
		return fmt.Errorf("jconf: %q 是值节点而不是节点", nodes[len(nodes)-1])
	}
	target := parent[nodes[len(nodes)-1]].(map[string]interface{})
	if _, ok := target[name]; ok == true {
		return fmt.Errorf("jconf: 节点 %q 已经存在", name)
	}
	target[name] = normalizeValue(value)
	return nil
}

// DelValue 从某个节点里删除某个名字的值。名字不存在时视为成功（幂等删除）。
func (j *JsonConf) DelValue(node string, name string) (err error) {
	nodes, err := splitNode(node)
	if err != nil {
		return err
	}
	parent, err := j.parentMap(nodes)
	if err != nil {
		return err
	}
	target, ok := parent[nodes[len(nodes)-1]].(map[string]interface{})
	if ok == false {
		return fmt.Errorf("jconf: %q 是值节点而不是节点", nodes[len(nodes)-1])
	}
	delete(target, name)
	return nil
}

// DelValueInRoot 在根节点下删除一个节点
func (j *JsonConf) DelValueInRoot(name string) (err error) {
	delete(j.json, name)
	return nil
}

// OutputJson 输入成为JSON（缩进格式）
func (j *JsonConf) OutputJson() (str string, err error) {
	strb, err := json.MarshalIndent(j.json, "", "\t")
	if err != nil {
		return "", fmt.Errorf("jconf: %v", err)
	}
	return string(strb), nil
}

// Println 打印当前配置内容
func (j *JsonConf) Println() {
	fmt.Println(j.json)
}

// MarshalBinary 实现 encoding.BinaryMarshaler
func (j *JsonConf) MarshalBinary() (data []byte, err error) {
	data, err = json.Marshal(j.json)
	if err != nil {
		return nil, fmt.Errorf("jconf: %v", err)
	}
	return data, nil
}

// UnmarshalBinary 实现 encoding.BinaryUnmarshaler
func (j *JsonConf) UnmarshalBinary(data []byte) (err error) {
	return j.ReadString(string(data))
}

// splitNode 处理节点的标记，形如“abcd>dbce>dddd>dee”
func splitNode(node string) (nodes []string, err error) {
	if strings.TrimSpace(node) == "" {
		return nil, fmt.Errorf("jconf: 节点不能为空")
	}
	parts := strings.Split(node, nodeSeparator)
	nodes = make([]string, 0, len(parts))
	for _, one := range parts {
		one = strings.TrimSpace(one)
		if len(one) == 0 {
			return nil, fmt.Errorf("jconf: 节点格式错误 %q", node)
		}
		nodes = append(nodes, one)
	}
	return nodes, nil
}

// parentMap 找到最后一级节点所在的map，路径不存在或中间是值节点时返回错误
func (j *JsonConf) parentMap(nodes []string) (map[string]interface{}, error) {
	m := j.json
	for i := 0; i < len(nodes)-1; i++ {
		val, ok := m[nodes[i]]
		if ok == false {
			return nil, fmt.Errorf("jconf: 没有键 %q（节点 %q）", nodes[i], strings.Join(nodes[:i+1], nodeSeparator))
		}
		nm, ok := val.(map[string]interface{})
		if ok == false {
			return nil, fmt.Errorf("jconf: %q 是值节点而不是节点", nodes[i])
		}
		m = nm
	}
	return m, nil
}

// parentMapCreate 与 parentMap 相同，但路径不存在时自动创建
func (j *JsonConf) parentMapCreate(nodes []string) (map[string]interface{}, error) {
	m := j.json
	for i := 0; i < len(nodes)-1; i++ {
		val, ok := m[nodes[i]]
		if ok == false {
			nm := make(map[string]interface{})
			m[nodes[i]] = nm
			m = nm
			continue
		}
		nm, ok := val.(map[string]interface{})
		if ok == false {
			return nil, fmt.Errorf("jconf: %q 是值节点而不是节点", nodes[i])
		}
		m = nm
	}
	return m, nil
}

// normalizeValue 把结构体、map、数组等转换成JSON可表达的通用结构；
// 标量保持原样，避免整数被悄悄变成float64。
func normalizeValue(value interface{}) interface{} {
	switch value.(type) {
	case nil, bool, string, float64, float32, int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64, json.Number:
		return value
	}
	data, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var out interface{}
	if err = json.Unmarshal(data, &out); err != nil {
		return value
	}
	return out
}

func typeErr(node, want string, val interface{}) error {
	return fmt.Errorf("jconf: 节点 %q 的值不是%s（实际类型 %T）", node, want, val)
}

func checkPointer(v interface{}) error {
	if v == nil {
		return fmt.Errorf("jconf: 目标不能为nil")
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Ptr || rv.IsNil() {
		return fmt.Errorf("jconf: 目标必须是可写的指针，实际是 %T", v)
	}
	return nil
}

// toInt64 尽可能把各种数字表示转成int64
func toInt64(val interface{}) (int64, error) {
	switch v := val.(type) {
	case int:
		return int64(v), nil
	case int8:
		return int64(v), nil
	case int16:
		return int64(v), nil
	case int32:
		return int64(v), nil
	case int64:
		return v, nil
	case uint:
		return int64(v), nil
	case uint8:
		return int64(v), nil
	case uint16:
		return int64(v), nil
	case uint32:
		return int64(v), nil
	case uint64:
		return int64(v), nil
	case float64:
		return int64(v), nil
	case float32:
		return int64(v), nil
	case json.Number:
		return v.Int64()
	case string:
		return strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	case bool:
		if v {
			return 1, nil
		}
		return 0, nil
	}
	return 0, fmt.Errorf("无法转成整数: %T", val)
}

// toFloat64 尽可能把各种数字表示转成float64
func toFloat64(val interface{}) (float64, error) {
	switch v := val.(type) {
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int:
		return float64(v), nil
	case int8:
		return float64(v), nil
	case int16:
		return float64(v), nil
	case int32:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case uint:
		return float64(v), nil
	case uint8:
		return float64(v), nil
	case uint16:
		return float64(v), nil
	case uint32:
		return float64(v), nil
	case uint64:
		return float64(v), nil
	case json.Number:
		return v.Float64()
	case string:
		return strconv.ParseFloat(strings.TrimSpace(v), 64)
	}
	return 0, fmt.Errorf("无法转成浮点数: %T", val)
}

// toBool 尽可能把各种布尔表示转成bool
func toBool(val interface{}) (bool, error) {
	switch v := val.(type) {
	case bool:
		return v, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "yes", "on", "1":
			return true, nil
		case "false", "no", "off", "0":
			return false, nil
		}
		return false, fmt.Errorf("无法转成布尔值: %q", v)
	case int:
		return v != 0, nil
	case int64:
		return v != 0, nil
	case float64:
		return v != 0, nil
	}
	return false, fmt.Errorf("无法转成布尔值: %T", val)
}
