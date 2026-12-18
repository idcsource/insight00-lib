# Package yconf

一个使用 YAML 风格语言的配置文件管理。它是 `jconf` 的薄封装，节点语法、读写方法、错误行为与 `jconf` **完全一致**，只是输入输出换成 YAML。

## 与 jconf 的关系

读 YAML 时先用 `github.com/goccy/go-yaml` 把 YAML 转成 JSON，再交给 `jconf` 用标准库 `encoding/json` 处理；写的时候再转回 YAML。这样两个包的解析结果、类型转换规则、节点遍历逻辑不会出现分歧。

因此 `README` 里的节点说明全部沿用 `jconf` 那一套，`webs.Configer` 接口对两者都成立（除了少数不在接口里的方法）。

```go
conf := yconf.NewYamlConf()
if err := conf.ReadFile("config.yaml"); err != nil {
    return err
}

port, err := conf.GetString("port")
static, err := conf.GetString("web>static")
max, err := conf.GetInt64("web>max_routine")
```

对应的 YAML：

```yaml
port: "8080"
web:
  static: /home/web/static/
  max_routine: 100
```

## 与 jconf 的差异

| 项 | jconf | yconf |
| --- | --- | --- |
| 读入格式 | JSON | YAML |
| `OutputJson()` | 有 | 有（便于和 JSON 侧对齐/落库） |
| `OutputYaml()` | 无 | 有 |
| `WriteFile()` 写出的格式 | 缩进 JSON | YAML |
| 第三方依赖 | 无 | `github.com/goccy/go-yaml` |

其余方法（`GetValue`、`GetString`、`GetInt64`、`GetFloat64`、`GetBool`、`GetEnum`、`GetArray`、`GetStruct`、`Has`、`GetNode`、`SetValue`、`SetValueForce`、`AddValue`、`AddValueInRoot`、`DelValue`、`DelValueInRoot`、`Println`、`MarshalBinary`、`UnmarshalBinary`）签名与行为都和 `jconf` 一样，可以直接替换。

## 注意

- **`GetEnum` 的约定是逗号分隔字符串**，不是 YAML 数组：`types: "a,b,c"`。写成 YAML 列表会 `GetEnum` 失败，需要用 `GetArray`。
- **`GetNode` 返回的实例与父实例共享底层数据**，改子实例等于改父配置。
- 不是并发安全的，用法与 `jconf` 相同：启动时读，运行期只读；要改就整体替换实例。
- 旧实现里 `MarshalBinary` 输出 YAML 而 `UnmarshalBinary` 按 JSON 读，往返必定失败；现在两个方向都统一走 `jconf` 的 JSON 表示。用 `gob` 或 `nst` 传输配置可以正常工作。

## 可运行示例

| 示例 | 演示什么 |
| --- | --- |
| `ExampleNewYamlConf` | 读 YAML、按 `a>b` 取值 |
| `ExampleYamlConf_SetValue` | 改值后 OutputYaml 看结果 |
| `ExampleYamlConf_GetStruct` | 整棵树映到结构体 |
| `ExampleYamlConf_MarshalBinary` | 序列化后塞进别的协议 |

```bash
go test -run Example -v ./yconf
```
