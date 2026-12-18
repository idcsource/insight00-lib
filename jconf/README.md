# Package jconf

一个使用 JSON 风格语言的配置文件管理。零第三方依赖，`webs` 的配置文件就基于它（通过 `webs.Configer` 接口，也可以换成 `yconf`）。

使用 `NewJsonConf()` 新建实例，之后用 `ReadFile()` 或 `ReadString()` 读取配置。也可以 `NewJsonConfFromMap(m)` 用一个已有 map 直接构造，或 `NewJsonConf()` 之后 `SetValue` 逐项填。

## 节点

节点用 `>` 分隔，形如 `node1>node2>node3`：

```go
conf := jconf.NewJsonConf()
if err := conf.ReadFile("config.json"); err != nil {
    return err
}

port, err := conf.GetString("port")
max, err := conf.GetInt64("db>max_conn")
```

- **节点不能跨过 JSON 数组**。数组只能用 `GetValue()` / `GetArray()` 整体取出，或者用 `GetStruct()` 装进结构体。想取"数组第 3 个元素的 name"，先 `GetArray` 再自己断言。
- 节点不存在、中间层级不是对象、类型对不上，都会返回错误，不会 panic。

## 读出

| 方法 | 返回 | 说明 |
| --- | --- | --- |
| `GetValue(node)` | `interface{}` | 原样取出 |
| `GetString(node)` | `string` | |
| `GetInt64(node)` | `int64` | JSON 数字默认解析成 `float64`，这里同时容忍 `int`、`int64`、`json.Number` 和纯数字字符串 |
| `GetFloat64(node)` | `float64` | |
| `GetBool(node)` | `bool` | 容忍 `true/false`、`1/0`、`"yes"/"no"` 等写法 |
| `GetEnum(node)` | `[]string` | 配置里写成 `"a,b,c,d"` 逗号分隔的字符串，返回切片（**这是本包的约定，不是 JSON 数组**） |
| `GetArray(node)` | `[]interface{}` | |
| `GetStruct(node, &v)` | `error` | 装进结构体，`node` 传 `""` 表示根 |
| `Has(node)` | `bool` | 节点是否存在（不报错） |
| `GetNode(node)` | `*JsonConf` | 取出子树成为新实例，空节点 `""` 返回根 |

**`GetNode` 返回的新实例与父实例共享同一份 map**，对新实例的任何修改都会反映到原配置里。需要独立副本就先 `OutputJson()` 再 `ReadString()`。

## 写入

| 方法 | 说明 |
| --- | --- |
| `SetValue(node, value)` | 改一个节点的值：父节点必须已存在，叶子本身可以是新键；`value` 可以是标量、结构体、map、数组 |
| `SetValueForce(node, value)` | 同上，但**路径不存在时自动创建**中间层级 |
| `AddValue(node, name, value)` | 在 `node` 这个父节点下加一项 |
| `AddValueInRoot(name, value)` | 在根节点下加一项 |
| `DelValue(node, name)` | 删除节点下的一项，**幂等**：名字不存在也算成功 |
| `DelValueInRoot(name)` | 在根节点下删除 |
| `WriteFile(fname)` | 写回文件，缩进 JSON，权限 0644 |

`AddValue` / `DelValue` 有专门的根节点版本，是为了避免 `node` 参数里出现无意义的 `nil` 或 `""`。

写入结构体或 map 时会做一次归一化：结构体转成 map、`int` 保持 `int`（不会被悄悄转成 `float64`），嵌套结构也能正确展开成节点。

## 输出与序列化

```go
s, err := conf.OutputJson()        // 缩进格式的 JSON 字符串
err = conf.WriteFile("config.json")
conf.Println()                     // 直接打到标准输出，调试用，无返回值
```

实现了 `encoding.BinaryMarshaler` / `encoding.BinaryUnmarshaler`，可以直接塞进 `gob` 或放进 `nst` 的传输帧里。`yconf.YamlConf` 的这两个方法也是转调这里的。

## 并发

`JsonConf` **不是并发安全的**。常见用法是启动时读一次，之后只读，多 goroutine 只读没有问题；运行期要改配置，请在外层加锁或整体替换实例。

## 与 yconf 的关系

`yconf` 是 `JsonConf` 的薄封装：读 YAML 时先转成通用结构，再交给 `JsonConf` 处理；写的时候再转回 YAML。所以两个包的节点语法、错误行为、读写方法完全一致，`webs.Configer` 接口对两者都成立。`yconf` 额外提供 `OutputYaml()`，`jconf` 额外提供 `OutputJson()`（`yconf` 也有，用于输出 JSON）。

> 勘误：旧版本文档里写的是 `OutPutJson()`，实际方法名是 `OutputJson()`。

## 可运行示例

| 示例 | 演示什么 |
| --- | --- |
| `ExampleNewJsonConf` | 读 JSON、按 `a>b` 取值、Has 判断 |
| `ExampleJsonConf_SetValue` | 父节点存在可直接加叶子；不存在要用 SetValueForce |
| `ExampleJsonConf_GetStruct` | 传空节点 "" 把整棵树映到结构体 |
| `ExampleJsonConf_GetEnum` | 逗号分隔串与 JSON 数组都认 |
| `ExampleJsonConf_GetNode` | 子节点与父配置共享内存，要副本得重新解析 |
| `ExampleNewJsonConfFromMap` | 用已有 map 建配置（不深拷贝） |

```bash
go test -run Example -v ./jconf
```
