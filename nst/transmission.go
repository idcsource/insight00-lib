// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package nst

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"time"

	"github.com/idcsource/insight00-lib/iendecode"
)

// 默认单条数据上限：64MB。
// 旧实现完全没有上限，对端只要发一个 0xFFFFFFFFFFFFFFFF 的长度就能把内存吃光。
const DefaultMaxDataLen uint64 = 64 << 20

// 发送接收数据结构。发送数据的方法必须使用对应类型的接收方法进行接收
type Transmission struct {
	tls          bool
	conn         net.Conn
	buf          int
	max_data_len uint64
	closed       atomic.Bool
}

// 新建发送接收
func NewTransmission(conn net.Conn) *Transmission {
	return &Transmission{tls: false, conn: conn, buf: 1024, max_data_len: DefaultMaxDataLen}
}

func NewTransmissionTLS(conn *tls.Conn) *Transmission {
	return &Transmission{tls: true, conn: conn, buf: 1024, max_data_len: DefaultMaxDataLen}
}

func (t *Transmission) RemoteAddr() (addr net.Addr) {
	if t.conn == nil {
		return nil
	}
	return t.conn.RemoteAddr()
}

// 设置缓冲大小（每次从连接里读取的块大小）
func (t *Transmission) SetBuf(buf int) {
	if buf <= 0 {
		buf = 1024
	}
	t.buf = buf
}

// 查看缓冲大小
func (t *Transmission) GetBuf() int {
	return t.buf
}

// SetMaxDataLen 设置单条数据的最大长度，防止对端用超大长度把内存打满
func (t *Transmission) SetMaxDataLen(n uint64) {
	if n == 0 {
		n = DefaultMaxDataLen
	}
	t.max_data_len = n
}

// GetMaxDataLen 查看单条数据的最大长度
func (t *Transmission) GetMaxDataLen() uint64 {
	return t.max_data_len
}

// SetDeadline 设置读写超时，传零值表示不限时
func (t *Transmission) SetDeadline(deadline time.Time) error {
	if t.conn == nil {
		return errors.New("nst[Transmission]SetDeadline: 连接为空")
	}
	return t.conn.SetDeadline(deadline)
}

// SetTimeOut 设置从现在开始多久之后超时，d<=0 表示取消超时
func (t *Transmission) SetTimeOut(d time.Duration) error {
	if d <= 0 {
		return t.SetDeadline(time.Time{})
	}
	return t.SetDeadline(time.Now().Add(d))
}

func (t *Transmission) connOrErr() error {
	if t.conn == nil {
		return errors.New("nst[Transmission]: 连接未初始化")
	}
	if t.closed.Load() {
		return errors.New("nst[Transmission]: 连接已关闭")
	}
	return nil
}

// 发送一个结构体（会在方法内部转换成gob），只能用GetStruct()方法接受
func (t *Transmission) SendStruct(stru interface{}) (errs error) {
	bytes, errs := iendecode.StructGobBytes(stru)
	if errs != nil {
		return fmt.Errorf("nst[Transmission]SendStruct: %v", errs)
	}
	if errs = t.SendData(bytes); errs != nil {
		return
	}
	return
}

// 接收一个结构体（会在方法内部从gob转出），只能接受SendStruct()方法发送的信息
func (t *Transmission) GetStruct(stru interface{}) (errs error) {
	bytes, errs := t.GetData()
	if errs != nil {
		return
	}
	if errs = iendecode.BytesGobStruct(bytes, stru); errs != nil {
		return fmt.Errorf("nst[Transmission]GetStruct: %v", errs)
	}
	return
}

// 发送一串数据流（包括字节流的长度），必须用GetData()方法接收
func (t *Transmission) SendData(bytes []byte) (errs error) {
	if errs = t.SendLen(uint64(len(bytes))); errs != nil {
		return
	}
	return t.SendBytes(bytes)
}

// 接收一串数据流（包括字节流的长度），特定接收SendData()方法发送的数据
func (t *Transmission) GetData() (bytes []byte, errs error) {
	lens, errs := t.GetLen()
	if errs != nil {
		return nil, errs
	}
	return t.GetBytes(lens)
}

// 发送一个长度属性，也就是发送uint64
func (t *Transmission) SendLen(length uint64) (errs error) {
	return t.SendBytes(Uint64ToBytes(length))
}

// 接收一个长度属性，也就是接收uint64
func (t *Transmission) GetLen() (length uint64, errs error) {
	bytes, errs := t.GetBytes(8)
	if errs != nil {
		return 0, errs
	}
	length = BytesToUint64(bytes)
	if length > t.max_data_len {
		return 0, fmt.Errorf("nst[Transmission]GetLen: 数据长度 %d 超过上限 %d", length, t.max_data_len)
	}
	return length, nil
}

// 发送一个流程版本号，也可以发送流程编号，就是发送一个uint32
func (t *Transmission) SendVer(version uint32) (errs error) {
	return t.SendBytes(Uint32ToBytes(version))
}

// 接收一个流程版本号，也就是接收一个uint32
func (t *Transmission) GetVer() (version uint32, errs error) {
	bytes, errs := t.GetBytes(4)
	if errs != nil {
		// 旧实现不判错，直接拿可能为 nil 的切片去解码，会 panic
		return 0, errs
	}
	return BytesToUint32(bytes), nil
}

// 发送状态，也就是发送uint8
func (t *Transmission) SendStat(status uint8) (errs error) {
	return t.SendBytes(Uint8ToBytes(status))
}

// 接收状态，也就是接收uint8
func (t *Transmission) GetStat() (status uint8, errs error) {
	bytes, errs := t.GetBytes(1)
	if errs != nil {
		return 0, errs
	}
	return BytesToUint8(bytes), nil
}

// 发送字节切片（没有字节长度信息）
func (t *Transmission) SendBytes(bytes []byte) (err error) {
	if err = t.connOrErr(); err != nil {
		return
	}
	if len(bytes) == 0 {
		return nil
	}
	// 旧实现只调用一次 Write，没有处理短写，网络分片时数据会被悄悄截断
	for len(bytes) > 0 {
		var n int
		n, err = t.conn.Write(bytes)
		if err != nil {
			return fmt.Errorf("nst[Transmission]SendBytes: %v", err)
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		bytes = bytes[n:]
	}
	return nil
}

// 接收字节切片（没有字节长度信息）
func (t *Transmission) GetBytes(length uint64) (returnByte []byte, err error) {
	if err = t.connOrErr(); err != nil {
		return nil, err
	}
	if length == 0 {
		return []byte{}, nil
	}
	if length > t.max_data_len {
		return nil, fmt.Errorf("nst[Transmission]GetBytes: 数据长度 %d 超过上限 %d", length, t.max_data_len)
	}
	// 一次分配到底，用 io.ReadFull 保证读满；
	// 旧实现每次循环重新 make 一个临时切片，且 Read 返回 (0, nil) 时会死循环
	returnByte = make([]byte, length)
	if _, err = io.ReadFull(t.conn, returnByte); err != nil {
		return returnByte, err
	}
	return returnByte, nil
}

// 关闭连接
func (t *Transmission) Close() (err error) {
	if t.conn == nil {
		return nil
	}
	if t.closed.Swap(true) {
		// 重复关闭直接返回，避免二次 Close 报错
		return nil
	}
	return t.conn.Close()
}

// IsClosed 查看连接是否已关闭
func (t *Transmission) IsClosed() bool {
	return t.closed.Load()
}
