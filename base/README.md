# Package base

Insight 0+0 各包共同使用的辅助函数。没有任何第三方依赖，也不依赖本项目的其他包。

需要 Go 1.24 及以上（`nst`、`webs` 用到了 `os.Root`，`base` 本身只用到 1.22 的语法）。

## 输入处理 InputProcessor

`NewInputProcessor()` 创建一个处理器。它本身不持有请求数据，但每次校验都会读到 `SetEscape` / `SetRuneCount` 的当前设置，所以不要一个实例跨 goroutine 边改设置边用。

```go
ip := base.NewInputProcessor()
title, err := ip.Text(" hello ", false, 1, 100) // err=0，返回 "hello"
```

### 两个可选开关

| 方法 | 默认 | 说明 |
| --- | --- | --- |
| `SetEscape(bool)` | `true` | 是否做 HTML 实体转义。**接口（JSON）或直接入库建议关掉**，转义放到输出环节做 |
| `SetRuneCount(bool)` | `false` | 长度按字节还是按字符（rune）算。默认按字节，与旧版本一致；中文场景建议开 `true` |

### 各方法的返回约定

所有校验方法返回 `(值, err)`，`err` 的含义统一：

| err | 含义 |
| --- | --- |
| 0 | 通过 |
| 1 | 不能为空（`cannull=false` 且输入为空） |
| 2 | 格式不对 / 长度不足 |
| 3 | 超出最大长度或超出数值范围 |
| 4 | 格式不合法（邮箱、URL 协议、正则不匹配等） |

`ip.ErrText(err)` 可以把错误码翻译成中文说明。

### 方法一览

| 方法 | 用途 |
| --- | --- |
| `Text(text, cannull, min, max)` | 普通文本，去首尾空白、转义、判长度 |
| `Mark(text, cannull, min, max)` | 标记，只允许 `A-Za-z0-9_-` |
| `EditorIn(text, cannull, min, max)` | 富文本/编辑器输入，剔除 `<script>`、`<iframe>`、`<form>` 等危险标签 |
| `EditorRe(text)` | 把入库的编辑器内容还原成可再次编辑的形态 |
| `TextareaOut(text, paragraph bool)` | 文本域输出，换行转 `<br>` 或 `<p>` |
| `Int(text, cannull, min, max)` | 整数 |
| `Float(text, cannull, min, max)` | 浮点 |
| `Enum(text, cannull, []string)` | 字符串枚举（`StringEnum` 是它的旧名字，行为一致） |
| `Email(text, cannull, min, max)` | 邮箱 |
| `Url(text, cannull, min, max)` | 链接，无协议时补 `http://` |
| `Regular(text, cannull, regexp)` | 自定义正则 |
| `Password(text, cannull)` | 密码，约定为 40 位十六进制（sha1 散列值） |
| `PasswordTwo(text, text2, cannull)` | 两遍密码 |

### 几个容易踩的点

- **`max <= 0` 表示不限制上限**。旧实现把 `max=0` 当成“最大值为 0”，结果任何非零输入都被拒。
- **`Url` 有协议白名单**：`http` / `https` / `ftp` / `ftps` / `mailto`。`javascript://`、`data:` 这类会被判 `err=4`。
- **长度校验在转义之前做**，所以 `&` 变成 `&amp;` 不会导致误判超长。
- **`EditorIn` 不是完整的 HTML 净化器**，只处理最常见的注入形态，输出侧仍应配 CSP。
- **`EscapeHTML(text)`** 单独导出，供输出环节使用（不裁剪、不判长度）。旧实现里 `"` 被转成了 `&guot;`，是个真实生成的坏实体，已修正。

## 加密

```go
key, _ := base.NewAESKey(32)          // 16 / 24 / 32 字节，传 0 默认 32
ct, _ := base.EncryptGCM(key, data)   // nonce 前缀 + 密文（含校验标签）
pt, err := base.DecryptGCM(key, ct)   // 密钥错或被篡改都会返回错误
```

`EncodeSalt` / `DecodeSalt` 是替换式混淆，**不具备加密强度**，已标记 `Deprecated`，新代码请用 AES-GCM。这两个函数在字符不在 `stream` 里时旧实现会负下标 panic，现在按 0 处理。

## 哈希与随机

| 函数 | 说明 |
| --- | --- |
| `GetSha1Sum` / `GetSha256Sum` / `GetSha512Sum` | 十六进制散列 |
| `GetSha1SumBytes(b []byte)` | 对字节切片求 sha1 |
| `GetRand(n)` | 长度 **n** 的十六进制随机串（旧实现返回 2n，与注释不符） |
| `GetRandSafe(n)` | 同上但会返回错误，安全性要求高的场景用这个 |
| `GetRandNum(max)` | `[0, max)` 的随机整数，`max<=0` 返回 0 |
| `Unid(length, text...)` | 唯一 ID，`length=1` 返回 40 字符，`length=k` 返回 `k*40` 字符 |

## 路径

| 函数 | 说明 |
| --- | --- |
| `FileExist(name)` | 存在返回 true；权限不足也算存在 |
| `IsAbsPath(path)` | 同时兼容 Unix（`/a/b`）、Windows（`C:\a\b`）与 UNC（`\\host\share`） |
| `GetCurrPath()` | 可执行文件所在目录，不会返回空串 |
| `DirMustEnd(dir)` | 保证目录字符串以分隔符结尾 |
| `PathMustBegin(path)` | 保证路径以 `/` 开头 |
| `LocalPath` / `LocalFile` | 把站内路径转成本机绝对路径（配合 `webs` 的 `static` 配置） |
| `AbsolutePath(path, abs)` / `AbsoluteFile(file, abs)` | 相对转绝对 |
| `SplitUrl(url)` | 拆出路径段与 `:key=value` 参数 |

## 其他

| 函数 | 说明 |
| --- | --- |
| `IsOdd(num)` | 是否奇数 |
| `StringInSlice(list, s)` | 线性查找。**不会修改传入的切片**（旧实现会就地 sort，有副作用且并发不安全） |
| `CommandSplit(cmd, trim)` | 拆命令行，双引号内视为整体，支持 `\"` 与 `\\`；引号未闭合返回错误 |
| `SplitWords(str)` | 中英混排按词切分（返回 `[][]string`） |

## 可运行示例

`example_test.go` 里每个 `Example` 都能直接跑，输出写在注释里，`go test` 会逐字比对：

| 示例 | 演示什么 |
| --- | --- |
| `ExampleNewInputProcessor` | 一次走通 Text / Int / Url / ErrText，看清错误码含义 |
| `ExampleInputProcessor_SetRuneCount` | 按字节与按字符计长的差别（中文三个字节一个字符） |
| `ExampleInputProcessor_SetEscape` | 关掉自动转义后自己调 `EscapeHTML` |
| `ExampleInputProcessor_PasswordTwo` | 两遍密码不一致时返回 3 而不是 2 |
| `ExampleCommandSplit` | 引号、转义、空参数怎么切 |
| `ExampleSplitUrl` | `/list:page=2:size=10` 拆成路径段与参数 |
| `ExampleUnid` | 40 位与 80 位 ID 的长度规则 |
| `ExampleGetRand` | `GetRand(n)` 返回 n 个十六进制字符 |
| `ExampleEncryptGCM` | AES-GCM 往返，密钥错时报错 |
| `ExampleGetSha256Sum` | 散列值，以及和 `EncodeSalt` 组合的用法 |

```bash
go test -run Example -v ./base    # 在仓库根目录执行
```

## 测试

```bash
go test -race -count=1 ./...      # 全部用例，含并发检查
go vet ./...
```
