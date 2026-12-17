// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ]
// Stephen Fire Meditation Qin [ 火志溟 ] -> stephenfmqin@gmail.com
// This source code is governed by GNU LGPL v3 license

// The configure use YAML

package yconf

import (
	"fmt"
	"os"
	"reflect"

	"github.com/goccy/go-yaml"

	"github.com/idcsource/insight00-lib/base"
	"github.com/idcsource/insight00-lib/jconf"
)

// NewYamlConf 创建配置文件对象
func NewYamlConf() (yamlconf *YamlConf) {
	return &YamlConf{core: jconf.NewJsonConf()}
}

// conf 返回内部的JSON配置对象，零值实例也能安全使用
func (j *YamlConf) conf() *jconf.JsonConf {
	if j.core == nil {
		j.core = jconf.NewJsonConf()
	}
	return j.core
}

// Map 返回配置内部的map。注意：这是内部结构，直接修改会影响配置内容
func (j *YamlConf) Map() map[string]interface{} {
	return j.conf().Map()
}

// ReadFile 从YAML文件中读取配置（会替换当前全部内容）
func (j *YamlConf) ReadFile(fname string) (err error) {
	fname = base.LocalFile(fname)
	data, err := os.ReadFile(fname)
	if err != nil {
		return fmt.Errorf("yconf: %v", err)
	}
	if err = j.ReadString(string(data)); err != nil {
		return fmt.Errorf("yconf: %s: %v", fname, err)
	}
	return nil
}

// ReadString 从YAML字符串中读取配置（会替换当前全部内容）
func (j *YamlConf) ReadString(yamlstream string) (err error) {
	jsonstream, err := yaml.YAMLToJSON([]byte(yamlstream))
	if err != nil {
		return fmt.Errorf("yconf: YAML格式错误: %v", err)
	}
	if err = j.conf().ReadString(string(jsonstream)); err != nil {
		return fmt.Errorf("yconf: %v", err)
	}
	return nil
}

// WriteFile 把配置写回文件（YAML格式，权限0644）
func (j *YamlConf) WriteFile(fname string) (err error) {
	fname = base.LocalFile(fname)
	out, err := j.OutputYaml()
	if err != nil {
		return err
	}
	if err = os.WriteFile(fname, []byte(out), 0644); err != nil {
		return fmt.Errorf("yconf: %v", err)
	}
	return nil
}

// GetValue 从某个节点捡出配置，并返回interface{}
func (j *YamlConf) GetValue(node string) (oneNodeVal interface{}, err error) {
	return j.conf().GetValue(node)
}

// Has 判断某个节点是否存在
func (j *YamlConf) Has(node string) bool {
	return j.conf().Has(node)
}

// GetString 从某个节点捡出配置，并返回string
func (j *YamlConf) GetString(node string) (str string, err error) {
	return j.conf().GetString(node)
}

// GetInt64 从某个节点捡出配置，并返回int64
func (j *YamlConf) GetInt64(node string) (i64 int64, err error) {
	return j.conf().GetInt64(node)
}

// GetFloat64 从某个节点捡出配置，并返回float64
func (j *YamlConf) GetFloat64(node string) (f64 float64, err error) {
	return j.conf().GetFloat64(node)
}

// GetBool 从某个节点捡出配置，并返回bool
func (j *YamlConf) GetBool(node string) (b bool, err error) {
	return j.conf().GetBool(node)
}

// GetEnum 从某个节点捡出配置，并返回枚举，枚举的样式为“a,b,c,d,e”的用逗号分割的字符串，返回为[]string
func (j *YamlConf) GetEnum(node string) (em []string, err error) {
	return j.conf().GetEnum(node)
}

// GetArray 从某个节点捡出配置，并返回数组，返回为[]interface{}
func (j *YamlConf) GetArray(node string) (ar []interface{}, err error) {
	return j.conf().GetArray(node)
}

// GetStruct 从某个节点捡出配置并按 yaml tag 装入结构体，使用方法如下：
//
//	type Blocks struct {
//		Name  string `yaml:"name"`
//		Path  string `yaml:"path"`
//		Token string `yaml:"token"`
//	}
//
//	var blocc []Blocks
//	err = conf.GetStruct("blocks", &blocc)
func (j *YamlConf) GetStruct(node string, v interface{}) (err error) {
	val, err := j.conf().GetValue(node)
	if err != nil {
		return err
	}
	if v == nil {
		return fmt.Errorf("yconf: 目标不能为nil")
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Ptr || rv.IsNil() {
		return fmt.Errorf("yconf: 目标必须是可写的指针，实际是 %T", v)
	}
	data, err := yaml.Marshal(val)
	if err != nil {
		return fmt.Errorf("yconf: %v", err)
	}
	if err = yaml.Unmarshal(data, v); err != nil {
		return fmt.Errorf("yconf: %v", err)
	}
	return nil
}

// GetNode 从某个节点下捡出节点，成为新的YamlConf。
// 注意：新实例与父实例共享同一份数据，对新实例的修改会反映到父配置中。
func (j *YamlConf) GetNode(node string) (newyconf *YamlConf, err error) {
	sub, err := j.conf().GetNode(node)
	if err != nil {
		return nil, err
	}
	return &YamlConf{core: sub}, nil
}

// SetValue 修改某个节点的值，可接受单一的值，也可以接受结构体、map、数组
func (j *YamlConf) SetValue(node string, value interface{}) (err error) {
	return j.conf().SetValue(node, value)
}

// SetValueForce 修改某个节点的值，节点路径不存在时自动创建
func (j *YamlConf) SetValueForce(node string, value interface{}) (err error) {
	return j.conf().SetValueForce(node, value)
}

// AddValue 添加一个节点，node 为父节点路径，name 为新节点名
func (j *YamlConf) AddValue(node string, name string, value interface{}) (err error) {
	return j.conf().AddValue(node, name, value)
}

// AddValueInRoot 在根节点下添加一个节点
func (j *YamlConf) AddValueInRoot(name string, value interface{}) (err error) {
	return j.conf().AddValueInRoot(name, value)
}

// DelValue 从某个节点里删除某个名字的值
func (j *YamlConf) DelValue(node string, name string) (err error) {
	return j.conf().DelValue(node, name)
}

// DelValueInRoot 在根节点下删除一个节点
func (j *YamlConf) DelValueInRoot(name string) (err error) {
	return j.conf().DelValueInRoot(name)
}

// OutputYaml 输入成为YAML
func (j *YamlConf) OutputYaml() (str string, err error) {
	data, err := yaml.Marshal(j.conf().Map())
	if err != nil {
		return "", fmt.Errorf("yconf: %v", err)
	}
	return string(data), nil
}

// OutputJson 以JSON形式输出（便于与jconf对照）
func (j *YamlConf) OutputJson() (str string, err error) {
	return j.conf().OutputJson()
}

// Println 打印当前配置内容
func (j *YamlConf) Println() {
	j.conf().Println()
}

// MarshalBinary 实现 encoding.BinaryMarshaler，输出YAML
func (j *YamlConf) MarshalBinary() (data []byte, err error) {
	str, err := j.OutputYaml()
	if err != nil {
		return nil, err
	}
	return []byte(str), nil
}

// UnmarshalBinary 实现 encoding.BinaryUnmarshaler，输入为YAML（与MarshalBinary对称）
func (j *YamlConf) UnmarshalBinary(data []byte) (err error) {
	return j.ReadString(string(data))
}
