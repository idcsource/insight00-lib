// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package nst

import (
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/idcsource/insight00-lib/iendecode"
)

type ConnExec struct {
	Transmission *Transmission
	long_shot    bool // if is long connection, the bool is true

	// source 非 nil 时，收发走的是内存里的这一段请求，而不是 Transmission。
	// 只有把老的 ConnExecer 适配到 mux 时才会出现（每个 mux 请求造一个假连接）。
	source byteSource
}

// byteSource 是 ConnExec 的数据来源。
// 普通连接的实现挂在 Transmission 上；mux 适配器则是一个只装着一包请求的内存槽。
type byteSource interface {
	getData() ([]byte, error)
	sendData([]byte) error
	remoteAddr() net.Addr
	setTimeOut(time.Duration) error
}

func NewConnExec(trans *Transmission) (connExec *ConnExec) {
	return &ConnExec{Transmission: trans}
}

func (c *ConnExec) SetLong() {
	c.long_shot = true
}

func (c *ConnExec) SetShort() {
	c.long_shot = false
}

// Long 查看当前是不是长连接
func (c *ConnExec) Long() bool {
	return c.long_shot
}

// RemoteAddr 对端地址
func (c *ConnExec) RemoteAddr() net.Addr {
	if c.source != nil {
		return c.source.remoteAddr()
	}
	if c.Transmission == nil {
		return nil
	}
	return c.Transmission.RemoteAddr()
}

// SetTimeOut 设置读写超时
func (c *ConnExec) SetTimeOut(d time.Duration) error {
	if c.source != nil {
		return c.source.setTimeOut(d)
	}
	if c.Transmission == nil {
		return nil
	}
	return c.Transmission.SetTimeOut(d)
}

func (c *ConnExec) SendData(data []byte) (err error) {
	if c.source != nil {
		return c.source.sendData(data)
	}
	if c.Transmission == nil {
		return errors.New("nst[ConnExec]SendData: 连接为空")
	}
	return c.Transmission.SendData(data)
}

func (c *ConnExec) GetData() (data []byte, err error) {
	if c.source != nil {
		return c.source.getData()
	}
	if c.Transmission == nil {
		return nil, errors.New("nst[ConnExec]GetData: 连接为空")
	}
	return c.Transmission.GetData()
}

// SendStruct 发送一个结构体，内部转成 gob，对端必须用 GetStruct 接收
func (c *ConnExec) SendStruct(stru interface{}) (err error) {
	if c.source != nil {
		data, e := iendecode.StructGobBytes(stru)
		if e != nil {
			return fmt.Errorf("nst[ConnExec]SendStruct: %v", e)
		}
		return c.source.sendData(data)
	}
	if c.Transmission == nil {
		return errors.New("nst[ConnExec]SendStruct: 连接为空")
	}
	return c.Transmission.SendStruct(stru)
}

// GetStruct 接收一个结构体，必须传指针，且类型与对端发送时一致
func (c *ConnExec) GetStruct(stru interface{}) (err error) {
	if c.source != nil {
		data, e := c.source.getData()
		if e != nil {
			return e
		}
		if e = iendecode.BytesGobStruct(data, stru); e != nil {
			return fmt.Errorf("nst[ConnExec]GetStruct: %v", e)
		}
		return nil
	}
	if c.Transmission == nil {
		return errors.New("nst[ConnExec]GetStruct: 连接为空")
	}
	return c.Transmission.GetStruct(stru)
}

func (c *ConnExec) SendClose() (err error) {
	if c.source != nil {
		// 假连接没有"关闭"这个动作：处理器返回就等于这一轮结束
		return nil
	}
	if c.Transmission == nil {
		return errors.New("nst[ConnExec]SendClose: 连接为空")
	}
	return c.Transmission.Close()
}
