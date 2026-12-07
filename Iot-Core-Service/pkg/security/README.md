# pkg/security — 随机密钥工具

上级：[pkg](../README.md) ｜ 服务根目录：[Iot-Core-Service](../../README.md)

一个与安全相关的小工具：生成随机密钥串。无数据库、无业务依赖。

> 密码哈希（bcrypt）与令牌签发已随用户服务迁到 Iot-User-Service；Core 不再处理用户密码。

## 文件

| 文件 | 行数 | 函数 | 说明 |
| --- | ---: | --- | --- |
| `key.go` | 30 | `GenKey(nBytes)` | `crypto/rand` 生成随机字节，base64url（无填充）输出；当前用于采集器请求 nonce |

## 约定

- `GenKey` 的字节数决定熵：建议 ≥ 32 字节；不要用 `math/rand` 替代。
- 明文密码只在用户服务的登录请求内短暂存在，与本包无关。
