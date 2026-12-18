// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package nst

import (
	"errors"
	"net"
	"time"
)

type ConnExec struct {
	Transmission *Transmission
	long_shot    bool // if is long connection, the bool is true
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
	if c.Transmission == nil {
		return nil
	}
	return c.Transmission.RemoteAddr()
}

// SetTimeOut 设置读写超时
func (c *ConnExec) SetTimeOut(d time.Duration) error {
	if c.Transmission == nil {
		return nil
	}
	return c.Transmission.SetTimeOut(d)
}

func (c *ConnExec) SendData(data []byte) (err error) {
	return c.Transmission.SendData(data)
}

func (c *ConnExec) GetData() (data []byte, err error) {
	return c.Transmission.GetData()
}

// SendStruct 发送一个结构体，内部转成 gob，对端必须用 GetStruct 接收
func (c *ConnExec) SendStruct(stru interface{}) (err error) {
	if c.Transmission == nil {
		return errors.New("nst[ConnExec]SendStruct: 连接为空")
	}
	return c.Transmission.SendStruct(stru)
}

// GetStruct 接收一个结构体，必须传指针，且类型与对端发送时一致
func (c *ConnExec) GetStruct(stru interface{}) (err error) {
	if c.Transmission == nil {
		return errors.New("nst[ConnExec]GetStruct: 连接为空")
	}
	return c.Transmission.GetStruct(stru)
}

func (c *ConnExec) SendClose() (err error) {
	return c.Transmission.Close()
}
