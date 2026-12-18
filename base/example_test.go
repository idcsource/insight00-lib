// 本文件是 base 包的可运行示例，用 `go test -run Example -v ./base` 就能看到输出。
// 示例写成 base_test 包（外部视角），跟真实调用方看到的 API 一模一样。
package base_test

import (
	"fmt"

	"github.com/idcsource/insight00-lib/base"
)

// 最常见的表单校验：文本、整数、链接，以及错误码怎么变成中文。
func ExampleNewInputProcessor() {
	ip := base.NewInputProcessor()

	name, err := ip.Text("  Stephen  ", false, 1, 32)
	fmt.Println(name, err)

	age, err := ip.Int("42", false, 0, 150)
	fmt.Println(age, err)

	// 非数字 -> err=2
	_, err = ip.Int("abc", false, 0, 150)
	fmt.Println(err, ip.ErrText(err))

	// 没写协议会自动补 http://
	link, err := ip.Url("example.com/page", false, 1, 200)
	fmt.Println(link, err)

	// 白名单之外的协议（javascript:、data: 之类）-> err=4。
	// 注意 "javascript:alert(1)" 没有 //，会被当成"没写协议的域名"，补成 http://；
	// 带 // 的才进入协议判断。
	_, err = ip.Url("javascript://alert(1)", false, 1, 200)
	fmt.Println(err, ip.ErrText(err))

	// Output:
	// Stephen 0
	// 42 0
	// 2 长度不足或格式不正确
	// http://example.com/page 0
	// 4 格式不合法
}

// 中文按字符算长度：SetRuneCount(true) 之后 "中文" 是 2 个字符，不是 6 个字节。
func ExampleInputProcessor_SetRuneCount() {
	ip := base.NewInputProcessor()
	ip.SetRuneCount(true)

	v, err := ip.Text("中文", false, 1, 2)
	fmt.Println(v, err)

	// 不按字符算时，6 个字节就超过 max=2 了
	ip.SetRuneCount(false)
	_, err = ip.Text("中文", false, 1, 2)
	fmt.Println(err)

	// Output:
	// 中文 0
	// 3
}

// 关掉转义、把转义交给输出环节：接口（JSON）返回和直接入库时都该这么做。
func ExampleInputProcessor_SetEscape() {
	ip := base.NewInputProcessor()

	on, _ := ip.Text("a&b", false, 1, 10)
	fmt.Println(on)

	ip.SetEscape(false)
	off, _ := ip.Text("a&b", false, 1, 10)
	fmt.Println(off)

	// 需要单独转义时用 EscapeHTML
	fmt.Println(base.EscapeHTML("<b>a&b</b>"))

	// Output:
	// a&amp;b
	// a&b
	// &lt;b&gt;a&amp;b&lt;/b&gt;
}

// 密码约定：40 位十六进制（sha1 散列值），两遍密码必须一致。
func ExampleInputProcessor_PasswordTwo() {
	ip := base.NewInputProcessor()
	sum := base.GetSha1Sum("123456")
	fmt.Println(len(sum))

	_, err := ip.PasswordTwo(sum, sum, false)
	fmt.Println(err)

	_, err = ip.PasswordTwo(sum, base.GetSha1Sum("654321"), false)
	fmt.Println(err, ip.ErrText(err)) // 3：两遍不一致

	// Output:
	// 40
	// 0
	// 3 超过最大长度或超出范围
}

// 切命令行：引号内的空格不切，转义的双引号和反斜杠会还原。
func ExampleCommandSplit() {
	split, err := base.CommandSplit(`cp -r "/data/a b" /backup`, true)
	fmt.Println(split)
	fmt.Println(err)

	// 引号没闭合会报错，返回的切片是 nil
	split, err = base.CommandSplit(`cp "unclosed`, true)
	fmt.Println(split, err)

	// Output:
	// [cp -r /data/a b /backup]
	// <nil>
	// [] CommandSplit: 引号没有闭合
}

// 拆 URL：路径段和 :key=value 形式的参数分开拿。
func ExampleSplitUrl() {
	urla, para := base.SplitUrl("/node1/node2/:id=9/:type=edit")
	fmt.Println(urla)
	fmt.Println(para["id"], para["type"])

	// 普通查询串不会被当成路径参数，这里用 SplitUrl 之后自行处理
	urla, _ = base.SplitUrl("/list?page=2")
	fmt.Println(urla)

	// Output:
	// [node1 node2]
	// 9 edit
	// [list?page=2]
}

// Unid 生成唯一 ID：length=1 是 40 个字符，length=n 就是 n 个 sha1 串起来。
func ExampleUnid() {
	fmt.Println(len(base.Unid(1)))
	fmt.Println(len(base.Unid(2)))
	// 传 text 会掺进随机源，同一个 text 每次结果也不同
	fmt.Println(base.Unid(1, "user") == base.Unid(1, "user"))

	// Output:
	// 40
	// 80
	// false
}

// 随机十六进制串：GetRand(n) 的长度就是 n。需要区分失败时用 GetRandSafe。
func ExampleGetRand() {
	fmt.Println(len(base.GetRand(16)))

	s, err := base.GetRandSafe(8)
	fmt.Println(len(s), err)

	// n<=0 返回空串，不报错
	fmt.Printf("%q\n", base.GetRand(0))

	// Output:
	// 16
	// 8 <nil>
	// ""
}

// AES-GCM 加解密：密钥只能是 16/24/32 字节，密文自带 nonce，直接存库即可。
func ExampleEncryptGCM() {
	key, err := base.NewAESKey(32)
	fmt.Println(len(key), err)

	ct, err := base.EncryptGCM(key, []byte("秘密"))
	fmt.Println(err)
	fmt.Println(len(ct) > len("秘密")) // nonce + tag 会让密文更长

	pt, err := base.DecryptGCM(key, ct)
	fmt.Println(string(pt), err)

	// 换把钥匙就解不开
	other, _ := base.NewAESKey(32)
	_, err = base.DecryptGCM(other, ct)
	fmt.Println(err != nil)

	// Output:
	// 32 <nil>
	// <nil>
	// true
	// 秘密 <nil>
	// true
}

// 哈希与口令加盐：EncodeSalt/DecodeSalt 是可逆的，Password 用的是不可逆的 sha1。
func ExampleGetSha256Sum() {
	fmt.Println(base.GetSha1Sum("abc"))
	fmt.Println(len(base.GetSha256Sum("abc")))

	// 被编码的字符必须都在 stream 里，否则解不回来
	enc := base.EncodeSalt("hello", "abcdefghijklmnopqrstuvwxyz", "salt")
	fmt.Println(base.DecodeSalt(enc, "abcdefghijklmnopqrstuvwxyz", "salt"))

	// Output:
	// a9993e364706816aba3e25717850c26c9cd0d89d
	// 64
	// hello
}
