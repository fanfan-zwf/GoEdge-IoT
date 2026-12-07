# pkg/conv — 通用类型转换

上级：[pkg](../README.md) ｜ 服务根目录：[Iot-User-Service](../../README.md)

放"标准库没有、项目里到处要用"的小类型。目前只有 `Duration`：让 JSON / YAML 里的时间跨度可以写成 `"3s"`、`"500ms"`、`"30m"`，而不用在每处手写 `time.ParseDuration`。

## 文件

| 文件 | 行数 | 内容 |
| --- | ---: | --- |
| `duration.go` | 42 | `type Duration time.Duration` + `String()` / `MarshalJSON()` / `UnmarshalJSON()` |

## 用法

```go
type Req struct {
    AccessTokenTTL  conv.Duration `json:"access_token_ttl"`  // "15m"
    RefreshTokenTTL conv.Duration `json:"refresh_token_ttl"` // "168h"
}
```

- 反序列化接受 `"15m"` 这类 `time.ParseDuration` 语法，也接受纯数字（按纳秒）以兼容旧请求；
- `MarshalJSON` 输出同样的字符串形式，前后端契约保持一致；
- 数据库里 TTL 存字符串（`normalizeDur` / `parseDur` 兜底默认值），读出来再转 `Duration`。

## 注意

- 零值 `0` 表示"未设置"，业务层需自己决定默认值（`repo/mysql` 的 `parseDur(s, def)` 就是这么做的）。
- 不要用 `int64` 秒替代它：前后端与配置都按字符串约定，混用会出现数量级错误。
