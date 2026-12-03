# 接口文档

- Base URL：`http://127.0.0.1:8080/api/v1`
- 认证：除登录/刷新外，所有接口都需要 `Authorization: Bearer <accessToken>`
- 响应体统一为：

```json
{ "code": 0, "message": "ok", "data": { } }
```

`code = 0` 表示成功，非 0 见文末错误码。分页响应的 `data` 为：

```json
{ "list": [], "total": 0, "page": 1, "pageSize": 20 }
```

## 健康检查

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | 存活检查，恒返回 `{"status":"ok","time":...}` |
| GET | `/readyz` | 就绪检查，探测 PostgreSQL + Redis，失败返回 503 |

## 认证

### POST /auth/login

```json
{ "username": "admin", "password": "Admin@123456" }
```

```json
{
  "code": 0,
  "data": {
    "accessToken": "eyJhbGciOi...",
    "refreshToken": "eyJhbGciOi...",
    "tokenType": "Bearer",
    "expiresIn": 1800
  }
}
```

失败：`40010` 用户名或密码错误；`40010` 且 `message` 为"登录凭据已变更，请重新登录"表示验密期间密码被并发修改，重试即可；`40301` 账号已禁用；`42901` 登录过于频繁（`message` 含剩余时间）。

### POST /auth/refresh

```json
{ "refreshToken": "eyJhbGciOi..." }
```

返回与登录相同的结构（两个 token 都会轮换）。刷新令牌一次性使用：旧令牌在 60 秒宽限窗口内被再次提交视为"响应丢失后的重试"，窗口之外再次出现则视为重放，服务端吊销该会话并返回 `401`。会话记录的凭据版本与用户当前 `auth_version` 不一致时（密码被修改或重置、账号停用后又启用），服务端删除该会话并返回 `401`。

### POST /auth/logout

删除当前会话，无请求体，`data: null`。

### GET /auth/profile

```json
{
  "userId": 1,
  "username": "admin",
  "realName": "超级管理员",
  "nickname": "超级管理员",
  "email": "admin@example.com",
  "phone": "",
  "avatar": "",
  "roles": ["super_admin"],
  "homePath": "/dashboard/workbench"
}
```

`homePath` 按账号实际可见的菜单计算：被授予工作台时为 `/dashboard/workbench`，否则取该账号路由树中的第一个可访问页面（例如只有角色查看权限时为 `/system/role`）；一个可访问页面都没有时返回空字符串 `""`，前端据此展示“无可用菜单”提示页，不再回退到该账号并不存在的工作台路由。

### PUT /auth/profile

```json
{ "nickname": "张三", "email": "zhangsan@example.com", "phone": "13800000000" }
```

### PUT /auth/password

```json
{ "oldPassword": "Admin@123456", "newPassword": "NewPass@2026" }
```

成功后该用户所有会话失效，需要重新登录。

### GET /auth/codes

```json
["system:user:list", "system:user:create", "system:role:list"]
```

码格式为 `{域}:{资源}:{动作}`，动作是闭集（`list/create/update/delete/export/import/assign/copy/reset-password`），见 [ADR 0001](adr/0001-rbac-permission-model.md)。`super_admin` 返回全量码；码允许在多个菜单节点上重复（如两个日志页共用 `system:log:list`），返回值为去重集合。

### GET /auth/menus

返回当前用户可见的路由树（Vben 后端模式格式）：

```json
[
  {
    "path": "/dashboard",
    "name": "Dashboard",
    "redirect": "/dashboard/workbench",
    "meta": { "title": "仪表盘", "icon": "lucide:layout-dashboard", "order": 10 },
    "children": [
      {
        "path": "/dashboard/workbench",
        "name": "Workbench",
        "component": "/dashboard/index",
        "meta": { "title": "工作台", "keepAlive": true, "affixTab": true }
      }
    ]
  }
]
```

## 仪表盘

### GET /dashboard/overview

```json
{
  "userTotal": 12,
  "userEnabled": 11,
  "roleTotal": 3,
  "menuTotal": 19,
  "loginToday": 5,
  "loginFailedToday": 1,
  "operationToday": 23,
  "trend": [{ "date": "2026-11-14", "total": 5, "success": 4, "failed": 1 }],
  "generatedAt": "2026-11-14T23:10:00+08:00"
}
```

## 用户

| 方法 | 路径 | 权限码 | 说明 |
| --- | --- | --- | --- |
| GET | `/users?keyword=&status=&roleId=&page=1&pageSize=20` | `system:user:list` | 分页列表 |
| POST | `/users` | `system:user:create` | 创建 |
| PUT | `/users/:id` | `system:user:update` | 更新；停用或从停用恢复启用时注销该用户全部会话 |
| DELETE | `/users/:id` | `system:user:delete` | 软删除，同时注销该用户的全部会话 |
| PUT | `/users/:id/password` | `system:user:reset-password` | 重置密码；非超管不得重置超管账号，也不能重置潜在权限高于自己的账号（403） |
| PUT | `/users/:id/status` | `system:user:update` | 启用/禁用；切换状态时注销该用户全部会话 |

列表项：

```json
{
  "id": 2,
  "username": "demo",
  "nickname": "演示账号",
  "email": "demo@example.com",
  "phone": "",
  "avatar": "",
  "remark": "",
  "status": 1,
  "roleIds": [2],
  "roleCodes": ["admin"],
  "roleNames": ["管理员"],
  "lastLoginAt": "2026-11-14T22:00:00+08:00",
  "lastLoginIp": "127.0.0.1",
  "createdAt": "2026-11-14T21:00:00+08:00"
}
```

创建：

```json
{
  "username": "demo",
  "password": "Demo@123456",
  "nickname": "演示账号",
  "email": "demo@example.com",
  "phone": "",
  "remark": "",
  "status": 1,
  "roleIds": [2]
}
```

更新不含 `username`（用户名不可改）与密码，`status` 必填（`0` 停用 / `1` 启用）。停用或从停用恢复启用时，服务端会注销该用户全部会话，因此重新启用后旧令牌不会恢复可用。重置密码 `{"password":"..."}`，状态 `{"status":1}`。重置密码等价于接管账号：目标账号持有 `super_admin` 时，只有超管本人可以操作；普通管理员即使持有 `system:user:reset-password`，对超管账号的请求也会返回 403。非超管也不能重置潜在权限高于自己的账号：目标账号的角色/菜单（含停用状态，排除软删）里只要有一个码是操作者没有的，就返回 403，并在错误信息中列出缺的码。

## 角色

| 方法 | 路径 | 权限码 | 说明 |
| --- | --- | --- | --- |
| GET | `/roles?keyword=&status=&page=1&pageSize=20` | `system:role:list` | 分页列表，**不含 `super_admin`** |
| GET | `/roles/options` | `system:user:list` | 下拉选项 `[{id,code,name}]`，**不含 `super_admin`** |
| POST | `/roles` | `system:role:create` | 创建（`code` 不可用保留值 `super_admin`） |
| POST | `/roles/:id/copy` | `system:role:copy` | 以源角色为模板创建新角色，事务内复制其菜单授权；不能复制 `super_admin`，且不能复制出调用者自己没有的权限码 |
| PUT | `/roles/:id` | `system:role:update` | 更新（内置角色不可改 code/status；保留 code 不能占用） |
| DELETE | `/roles/:id` | `system:role:delete` | 删除（内置角色或仍有用户时拒绝） |
| GET | `/roles/:id/menus` | `system:role:assign` | `{"menus": 全量菜单树（含 button）, "checkedKeys": [1,2,3]}`；`super_admin` 的 `checkedKeys` 返回全量（只读） |
| PUT | `/roles/:id/menus` | `system:role:assign` | 覆盖式授权 `{"menuIds":[1,2]}`；服务端自动补齐祖先；`super_admin` 拒绝 |

角色字段：`{id,code,name,description,sort,status,builtIn,userCount,createdAt}`。

`super_admin` 是 bootstrap 引导账号的隐藏身份，不是可运营的角色：不出现在列表与下拉里，也不能授予任何账号（`roleIds` 含它一律 403，超管自己操作也一样）。初始化后系统只有这一个超管账号，其余角色和授权都由它登录后创建。

## 菜单

| 方法 | 路径 | 权限码 | 说明 |
| --- | --- | --- | --- |
| GET | `/menus/tree` | `system:menu:list` | 全量菜单树（含按钮），供菜单管理页展示 |
| PUT | `/menus/:id` | `system:menu:update` | 只更新 `title/sort/visible`；请求中的 `type/permission/status` 等结构字段被忽略 |

菜单结构（类型、层级、权限码、启停）由代码与 seeder 维护，运行时不提供新增、删除、改码、启停入口。

菜单字段：

```json
{
  "id": 21,
  "parentId": 20,
  "type": "menu",
  "name": "SystemUser",
  "title": "用户管理",
  "path": "/system/user",
  "component": "/system/user/index",
  "redirect": "",
  "icon": "lucide:users",
  "link": "",
  "permission": "",
  "sort": 1,
  "visible": true,
  "keepAlive": true,
  "affixTab": false,
  "status": 1,
  "builtIn": false,
  "createdAt": "2026-11-14T21:00:00+08:00",
  "children": []
}
```

`type` 取值与要求（只约束代码里的菜单数据，接口不接收这些字段的写入）：

- `catalog`：目录，必须有以 `/` 开头的 `path`，忽略 `component`，`permission` 强制为空；
- `menu`：页面，`path` 与 `component` 都必须以 `/` 开头，`component` 为 `views` 下的相对路径（不带 `.vue`）；`permission` 可空（仅需登录的页面），非空必须以 `:list` 结尾；
- `button`：按钮，`parentId > 0`，`permission` 必须是动作码（`create/update/delete/export/import/assign/copy/reset-password` 之一），不能是 `list`；
- `embedded` / `link`：外链，`link` 必须是 `http(s)://` 地址，`permission` 强制为空。

权限码格式 `{域}:{资源}:{动作}`，完整规则见 [ADR 0001](adr/0001-rbac-permission-model.md)。菜单的结构字段全部只读；`PUT /menus/:id` 只接受 `title`、`sort`、`visible`，改这些字段不会改变任何权限码。

## 日志

| 方法 | 路径 | 权限码 | 说明 |
| --- | --- | --- | --- |
| GET | `/logs/login?keyword=&userId=&success=1&from=&to=&page=&pageSize=` | `system:log:list` | 登录日志 |
| GET | `/logs/operation?...` | `system:log:list` | 操作日志 |

`from` / `to` 支持 RFC3339 或 `2006-01-02`。

登录日志项：`{id,userId,username,ip,userAgent,success,message,createdAt}`。
操作日志项：`{id,userId,username,method,path,ip,userAgent,statusCode,latencyMs,requestBody,createdAt}`。

## 错误码

| code | HTTP | 含义 |
| --- | --- | --- |
| 0 | 200 | 成功 |
| 40000 | 400 | 参数错误 |
| 40010 | 400 | 用户名或密码错误 |
| 40011 | 400 | 原密码不正确 |
| 40012 | 400 | 密码强度不足 |
| 40013 | 400 | 新密码不能与旧密码相同 |
| 40014 | 400 | 用户名不可修改 |
| 40100 | 401 | 未登录或会话已失效 |
| 40101 | 401 | Token 无效（账号被删除时也返回此码，前端需重新登录） |
| 40102 | 401 | Token 已过期 |
| 40300 | 403 | 无权限 |
| 40301 | 403 | 账号已被禁用 |
| 40302 | 403 | 账号已被管理员停用 |
| 40400 | 404 | 资源不存在 |
| 40401 / 40402 / 40403 | 404 | 用户 / 角色 / 菜单不存在 |
| 40900 | 409 | 冲突 |
| 40901 / 40902 | 409 | 用户名 / 角色标识已存在 |
| 40904 | 409 | 不能删除自己 |
| 40905 | 409 | 不能停用自己 |
| 40906 | 409 | 内置角色或最后一个超级管理员受保护 |
| 40908 | 409 | 角色仍被用户使用 |
| 42900 | 429 | 请求过于频繁 |
| 42901 | 429 | 登录失败次数过多 |
| 50000 | 500 | 服务器内部错误 |
| 50400 | 504 | 请求超过处理预算（`HTTP_REQUEST_TIMEOUT`），上下文已取消、下游调用已中断；写操作的结果可能未知，请刷新确认后再重试 |
