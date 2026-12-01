# Bearer 与 OAuth2、JWT 的区别

日期：2026-12-01
状态：已定
结论：OAuth2 是授权协议，JWT 是令牌格式，Bearer 是传输方案；本项目是自建第一方登录，只借用了后两者。

## 1. 三个层次，先分开

| 层次 | 本项目 | 对应标准 | 回答的问题 |
|---|---|---|---|
| 协议 | 自建登录 | OAuth 2.0（RFC 6749） | 谁把哪些权限、授权给谁 |
| 令牌格式 | JWT | RFC 7519 | 令牌里装什么、怎么验证没被改 |
| 传输方案 | Bearer | RFC 6750 | 令牌怎么随请求带过去 |

这三者互不隶属。可以只用 JWT 不用 OAuth2（本项目），也可以用 OAuth2 但发不透明字符串（很多实现），还可以把 JWT 放在 Cookie 里而不是 `Authorization` 头里。之所以容易被混为一谈，是因为 OAuth2 的示例通常长成"Bearer + JWT"。

## 2. OAuth2 到底解决什么问题

OAuth2 的核心是**委托**：用户要让一个第三方应用访问自己在别处的资源，但不想把密码交给这个第三方。

四个角色：

- 资源所有者（用户）
- 客户端（第三方应用）
- 授权服务器（发令牌）
- 资源服务器（验令牌、给数据）

流程的关键是"用户到授权服务器上同意，客户端拿到授权码，再用授权码换令牌"。配套概念：`client_id` / `client_secret`、`grant_type`、`scope`、`redirect_uri`、PKCE、`/oauth/token`、`/oauth/introspect`、`/.well-known/oauth-authorization-server`。

OIDC 是在 OAuth2 上加了一层身份认证：多一个 `id_token`（也是 JWT）、`/userinfo`、发现文档。本项目也没有这些。

## 3. 为什么本项目不是 OAuth2

逐条对照：

- 没有授权服务器，登录端点就是业务后端自己的 `/auth/login`；
- 没有客户端注册，前端不是"第三方"，和用户属于同一个产品；
- 没有 `grant_type`、`scope`、`state`、`redirect_uri`、授权码、PKCE；
- 没有同意页，用户不需要"授权给某个应用"；
- 没有标准的令牌端点、内省端点、撤销端点；
- 没有 `id_token`、`userinfo`、发现文档，所以也不是 OIDC。

最接近的类比是 OAuth2 里早已不推荐、并在 OAuth 2.1 草案中移除的 **Resource Owner Password Credentials**（直接把账号密码交给客户端换令牌）。但即便是 ROPC，也要求客户端认证和标准令牌端点，本项目没有。

它真正是：**用 JWT 代替 Cookie 的第一方会话认证**。相同的只是"短命 access + 长命 refresh"这种工程惯例。

## 4. Bearer 是什么

`Bearer` 是 HTTP `Authorization` 头里的**认证方案名**，定义在 RFC 6750：

```
Authorization: Bearer eyJhbGciOiJIUzI1NiIs...
```

语义是：**谁持有这串令牌，谁就被授权**。请求本身不需要再用密钥对内容签名，服务端也不校验"你是不是当初登录的那个人"，只校验令牌。

对比其他方案：

| 方案 | 形式 | 特点 |
|---|---|---|
| Basic | `Basic base64(user:password)` | 每个请求都带密码，必须配 TLS |
| Bearer | `Bearer <token>` | 持有即授权，实现简单，泄露即失窃 |
| MAC / Hawk | 请求内容参与签名 | 持有证明，防重放和篡改，实现复杂 |

方案名大小写不敏感，习惯写 `Bearer`。它不规定令牌长什么样——可以是 JWT，也可以是随机串。

## 5. 为什么每个请求都要带

HTTP 是无状态的：服务端不会记得"上一个请求是谁"。所以每个受保护请求都必须重新出示凭据。

浏览器只会**自动**附带 Cookie，不会自动附带 `Authorization`。因此前端必须显式写进去：

- 前端在请求拦截器里拼头（[`frontend/apps/web/src/api/request.ts:157`](../../frontend/apps/web/src/api/request.ts)）。

`Bearer ` 这 7 个字符不是装饰，而是在告诉服务端"请按 bearer 规则解析后面的字符串"。少了它，服务端不知道这是哪种凭据。

## 6. 为什么不用 Cookie

| 维度 | Cookie | Authorization: Bearer |
|---|---|---|
| 浏览器自动携带 | 是 | 否，需前端代码 |
| CSRF | 需要 `SameSite` / CSRF token 防护 | 天然免疫（跨站表单带不上这个头） |
| 跨域 | 需要 CORS 凭证、`Domain`、`SameSite` 配合 | 只要服务端允许该头即可 |
| 移动端/桌面端 | 需要 Cookie 容器 | 统一用 HTTP 头 |
| XSS 可读性 | httpOnly 时 JS 读不到 | 存在 localStorage/Pinia，JS 可读 |
| 服务端撤销 | 依赖会话存储 | 同样依赖会话存储（本项目每请求查 Redis） |

选 Bearer 的主要收益是**免 CSRF、跨端一致、前后端分离配置简单**；主要代价是**XSS 一旦得手就能直接偷走**。更稳妥的做法是 refresh token 放 `httpOnly + Secure + SameSite` Cookie，access token 只放内存，本项目目前两个都在前端存储里，属于偏简单的取舍。

## 7. 一个容易忽略的点：这里的 access 不是无状态的

通常说"JWT 无状态、不用查库"，但这个项目不是：

- 每个请求验签后，还要 `sessions.Get(sid)` 查会话（[`backend/internal/middleware/auth.go:55`](../../backend/internal/middleware/auth.go)）；
- 再查用户是否仍存在、是否启用（`:72`）；
- 最后查角色与权限码（`:144` 的 `RequirePermission`）。

所以 access 的短寿命买到的是**令牌被复制后的有效窗口**，不是"省掉一次查询"。这个设计换来的是即时吊销：删掉 `session:{sid}`，未过期的 JWT 也立刻失效。

理解这一点，就不会把"JWT 无状态"当成这条链路的实际属性，也不会误以为改密后旧 access 还能用到过期。

## 如果只看一行

> Bearer 管"怎么带"，JWT 管"带的是什么"，OAuth2 管"谁授权给谁"——三者不是同一个层次的东西。
