package webs

import (
	"encoding/json"
	"fmt"
	"strings"
)

// mapConfig 测试用的内存配置，实现 Configer 接口
type mapConfig struct {
	m map[string]interface{}
}

func newMapConfig(kv map[string]interface{}) *mapConfig {
	if kv == nil {
		kv = make(map[string]interface{})
	}
	return &mapConfig{m: kv}
}

func (c *mapConfig) walk(node string) (map[string]interface{}, string, error) {
	parts := strings.Split(node, ">")
	m := c.m
	for i := 0; i < len(parts)-1; i++ {
		v, ok := m[parts[i]].(map[string]interface{})
		if !ok {
			return nil, "", fmt.Errorf("no key %s", parts[i])
		}
		m = v
	}
	return m, parts[len(parts)-1], nil
}

func (c *mapConfig) GetValue(node string) (interface{}, error) {
	m, last, err := c.walk(node)
	if err != nil {
		return nil, err
	}
	v, ok := m[last]
	if !ok {
		return nil, fmt.Errorf("no key %s", last)
	}
	return v, nil
}

func (c *mapConfig) GetString(node string) (string, error) {
	v, err := c.GetValue(node)
	if err != nil {
		return "", err
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%s not string", node)
	}
	return s, nil
}

func (c *mapConfig) GetInt64(node string) (int64, error) {
	v, err := c.GetValue(node)
	if err != nil {
		return 0, err
	}
	switch n := v.(type) {
	case int:
		return int64(n), nil
	case int64:
		return n, nil
	case float64:
		return int64(n), nil
	}
	return 0, fmt.Errorf("%s not int", node)
}

func (c *mapConfig) GetFloat64(node string) (float64, error) {
	v, err := c.GetValue(node)
	if err != nil {
		return 0, err
	}
	if f, ok := v.(float64); ok {
		return f, nil
	}
	return 0, fmt.Errorf("%s not float", node)
}

func (c *mapConfig) GetBool(node string) (bool, error) {
	v, err := c.GetValue(node)
	if err != nil {
		return false, err
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("%s not bool", node)
	}
	return b, nil
}

func (c *mapConfig) GetEnum(node string) ([]string, error) {
	s, err := c.GetString(node)
	if err != nil {
		return nil, err
	}
	out := strings.Split(s, ",")
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out, nil
}

func (c *mapConfig) GetArray(node string) ([]interface{}, error) {
	v, err := c.GetValue(node)
	if err != nil {
		return nil, err
	}
	if a, ok := v.([]interface{}); ok {
		return a, nil
	}
	return nil, fmt.Errorf("%s not array", node)
}

func (c *mapConfig) GetStruct(node string, v interface{}) error {
	val, err := c.GetValue(node)
	if err != nil {
		return err
	}
	data, _ := json.Marshal(val)
	return json.Unmarshal(data, v)
}

func (c *mapConfig) SetValue(node string, value interface{}) error {
	m, last, err := c.walk(node)
	if err != nil {
		return err
	}
	m[last] = value
	return nil
}

func (c *mapConfig) AddValue(node string, name string, value interface{}) error {
	m, last, err := c.walk(node)
	if err != nil {
		return err
	}
	target, ok := m[last].(map[string]interface{})
	if !ok {
		return fmt.Errorf("%s not node", last)
	}
	target[name] = value
	return nil
}

func (c *mapConfig) AddValueInRoot(name string, value interface{}) error {
	c.m[name] = value
	return nil
}

func (c *mapConfig) DelValue(node string, name string) error {
	m, last, err := c.walk(node)
	if err != nil {
		return err
	}
	target, ok := m[last].(map[string]interface{})
	if !ok {
		return fmt.Errorf("%s not node", last)
	}
	delete(target, name)
	return nil
}

func (c *mapConfig) DelValueInRoot(name string) error {
	delete(c.m, name)
	return nil
}

func (c *mapConfig) Println() {}

func (c *mapConfig) ReadFile(fname string) error { return fmt.Errorf("not supported") }

func (c *mapConfig) ReadString(s string) error {
	m := make(map[string]interface{})
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return err
	}
	c.m = m
	return nil
}
