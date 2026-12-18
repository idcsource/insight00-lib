// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

// Package base 收集 Insight 0+0 各包都要用到的小工具：输入校验、路径处理、
// 命令行切分、随机串与散列、AES-GCM 加解密、文本转义。
//
// 它没有任何外部依赖，只依赖标准库，可以单独拿去做别的项目的基础件。
//
// # 分成几块
//
//   - 输入处理：InputProcessor，把用户提交的字符串过一遍类型与长度校验，
//     统一返回 (值, 错误码)，错误码用 ErrText 翻成人话。
//   - 路径：AbsolutePath / LocalPath / PathMustBegin / DirMustEnd 等，
//     专门处理"站点根目录 + 相对路径"这种拼接，顺手挡掉 ../ 穿越。
//   - 命令行：CommandSplit 按 shell 的规则切分命令，处理引号与转义。
//   - URL：SplitUrl、StringInSlice、IsAbsPath 等零碎判断。
//   - 随机与散列：GetRand / GetRandSafe / Unid / GetSha1Sum / GetSha256Sum 等。
//   - 加密：EncryptGCM / DecryptGCM / NewAESKey，密钥长度必须是 16/24/32 字节。
//
// # 用法
//
// 输入校验：
//
//	ip := base.NewInputProcessor()
//	name, err := ip.Text(input, false, 2, 16) // 不允许空，2~16 字
//	if err != 0 {
//		fmt.Println(ip.ErrText(err))
//	}
//
// 路径拼接（第二个参数是站点根目录）：
//
//	abs := base.AbsolutePath("/download/a.txt", "/srv/www")
//	// /srv/www/download/a.txt
//
// 随机串：
//
//	token := base.GetRand(40)          // 可能用弱随机源，快，适合做展示用的 id
//	safe, err := base.GetRandSafe(40)  // crypto/rand，适合做令牌
//
// # 需要留意的地方
//
//   - Text / EditorIn 不是完整的 HTML 净化器，只做常见注入形态的过滤，
//     真正上线还要配合模板转义和 CSP。
//   - Password 约定的"密码"是 40 位十六进制字符串，也就是前端先做一次
//     sha1 再传上来；服务端不存明文。
//   - EncodeSalt / DecodeSalt 是字符替换式混淆，不是加密，别拿它当安全存储。
//   - AbsolutePath 会在结果越出根目录时回退到根目录，不会返回根目录之外的路径。
//
// 更多可运行的例子见 example_test.go，执行：
//
//	go test -run Example -v
package base
