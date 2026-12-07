# pkg/security — 令牌与密码工具

上级：[pkg](../README.md) ｜ 服务根目录：[Iot-User-Service](../../README.md)

两个与安全相关的小工具：生成登录令牌随机串、bcrypt 密码哈希与校验。无数据库、无业务依赖。

## 文件

| 文件 | 行数 | 函数 | 说明 |
| --- | ---: | --- | --- |
| `key.go` | 30 | `GenKey(nBytes)` | `crypto/rand` 生成随机字节，base64url（无填充）输出；用于 access/refresh token 标识 |
| `pwd.go` | 34 | `HashPassword(pwd)` / `VerifyPassword(hash, pwd)` | bcrypt 哈希与校验；结果存 `user_account.Login_Pwd_Hash` |

## 约定

- 明文密码只在登录请求内短暂存在：入库前必 `HashPassword`，列表/详情接口绝不返回哈希。
- `GenKey` 的字节数决定熵：令牌建议 ≥ 32 字节；不要用 `math/rand` 替代。
- bcrypt 自带盐，同一密码每次哈希不同，校验只能走 `VerifyPassword`，不能用等值比较。
- 修改哈希成本（cost）会使旧哈希仍可校验（bcrypt 自带版本），但新写入使用新成本。
