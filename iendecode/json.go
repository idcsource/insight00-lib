// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package iendecode

import (
	"bytes"
	"encoding/json"
)

// StructToJson 将结构体转成Json的字符串（不再在结尾附带换行符）
func StructToJson(e interface{}) (str string, err error) {
	j_b, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	return string(j_b), nil
}

// 将json的字符串转成结构体
func JsonToStruct(f_b string, stur interface{}) (err error) {
	j_buf := bytes.NewBuffer([]byte(f_b)) //将[]byte放入bytes的buffer中
	j_go := json.NewDecoder(j_buf)        //将buffer放入json的decoder中
	err = j_go.Decode(stur)               //将json解码放入stur
	return
}
