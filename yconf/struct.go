// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> stephenfmqin@gmail.com
// This source code is governed by GNU LGPL v3 license

// The configure use YAML

package yconf

import "github.com/idcsource/insight00-lib/jconf"

// YamlConf YAML风格的配置对象。
// 内部把YAML转成JSON后用jconf做统一的节点处理，避免同一套逻辑维护两份。
type YamlConf struct {
	core *jconf.JsonConf
}
