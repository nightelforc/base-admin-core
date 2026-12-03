# REBUILD.md — base-admin-core 学习型重建计划

> 版本：v1 · 2026-12-03
> 适用：新仓库 `admin-core-v2`（名字可改）
> 原则：**业务代码你自己写，AI 只做评审、答疑、出题。**

## 0. 目标

### 0.1 一句话

用 8–12 周业余时间，重建一个**你能闭卷讲清楚**的后端核心；保留 `pkg` 中经过验证的基础设施；不追求功能平替。

### 0.2 验收标准（只有三条）

1. 你能不看代码讲清三条链路：启动、登录/刷新、鉴权。
2. 你能独立加一个端到端功能（迁移 → 模型 → 仓储 → 服务 → 接口 → 权限 → 测试）。
3. 你能独立定位并修复一个 P1 级问题，并写出会先失败、后通过的测试。

外加一条软标准：把仓库交给一个陌生人，他按 README 能在 10 分钟内跑起来。

### 0.3 时间预算

- 每周 8–10 小时，总预算 70–100 小时，折算 8–12 周。
- 按**里程碑**推进，不按日期；业余时间不可预测，日期只会制造焦虑。
- 任一里程碑超时，砍功能，不延时间（见 §8）。

### 0.4 为什么值得重建

- 这是模板，没有真实用户/数据，重建的运行时成本低。
- 旧仓库的 `pkg` 已经证明底座可用；你要重写的是 `internal` 这层“业务与装配”。
- 手工开发形成记忆，是因为你在**生成**代码；AI 开发失控，是因为你只在**识别**代码。重建的本质是恢复“生成”的比例，不是拒绝 AI。

## 1. 范围

### 1.1 MVP 必须包含

- 认证：登录、刷新、登出、`me`
- 用户：CRUD + 分页 + 基础校验
- RBAC：用户-角色-权限 + 中间件
- 迁移：内嵌 SQL、checksum、advisory lock
- Seed：幂等创建管理员
- 基础设施：配置、日志、Postgres、Redis、健康检查、优雅退出
- 契约：统一错误码 + 响应信封

### 1.2 明确不做（Non-goals）

- 部门 / 数据权限（data scope）
- 菜单管理 / 动态路由
- 审计日志 / 操作日志
- 多租户、字典、文件上传、消息通知
- 完整前端（Vben）
- K8s / 监控告警 / 生产级高可用
- 迁移回滚（down migration）：只做 forward-only

> 想做的功能一律记到 `docs/backlog.md`，M6 之前不实现。

### 1.3 前端策略

v2 先只做后端。前端暂不复用完整 Vben，避免被菜单/路由契约拖着走。验收用 `docs/http/*.http`（VS Code REST Client）或 curl。接口保持 `/api/v1` + 统一信封，以后接任何前端都行。

## 2. 资产处置

### 2.1 从旧仓库带走的

| 资产 | 处理 | 阅读量 | 说明 |
|---|---|---|---|
| `pkg/apperr` | 原样带走，通读 | 146 行 | 错误模型，v2 的契约基础 |
| `pkg/logger` | 原样带走，通读 | 229 行 | slog + GORM 适配 |
| `pkg/response` | 原样带走，通读 | 169 行 | 信封 + 绑定 |
| `pkg/password` | 原样带走，通读 | 149 行 | bcrypt + 策略 |
| `pkg/postgres` | 原样带走，通读 | 133 行 | 连接池 + 前缀 |
| `pkg/redis` | 带走，先修 5 行 panic | 246 行 | 见 §M0 |
| `pkg/jwt` | 带走，自己补测试 | 116 行 | 不重写 |
| `pkg/migrate` | 带走，先当黑盒 | 先读 `Run`/`Status` | 不重写；v2 不使用 reset |
| `pkg/seed` | 带走，先当黑盒 | 先读 `Run` | 不重写；后续可加锁 |
| `pkg/session` | **不带走，自己重写** | 236 行 | 认证核心，最佳学习目标 |

### 2.2 不带走的

- `internal/*`：你要重建的就是这一层。**禁止复制**，允许只读参考。
- `frontend/*`：M6 之前不碰。
- `docs/*`：只带走 `docs/note` 作为教材，其余文档作为参考，不照抄。

### 2.3 旧仓库冻结

```bash
git tag ref-2026-12-03
# 如有远程：git push origin ref-2026-12-03
```

在旧仓库 README 顶部加一行：

> 本仓库已冻结为参考实现（tag `ref-2026-12-03`），后续开发见 `admin-core-v2`。

规则：旧仓库**只读**；可以查，但查完关掉，凭记忆写。禁止复制 `internal` 代码。

## 3. 技术栈与目录

### 3.1 技术栈

与旧仓库保持一致，减少变量：

- Go 1.25.x
- Gin 1.11 / GORM 1.31 / pgx 5.13
- go-redis v9.22 / golang-jwt v5.3
- validator v10 / caarlos0/env v11
- PostgreSQL 18 / Redis 7
- 标准库 `log/slog`、`net/http`、`context`

### 3.2 目录（feature-first）

```
admin-core-v2/
├── cmd/
│   ├── api/main.go              # HTTP 服务
│   └── migrate/main.go          # 迁移 + seed（Job 入口）
├── internal/
│   ├── config/                  # env 加载 + 启动校验
│   ├── platform/                # postgres/redis/logger 装配、httpserver 生命周期
│   ├── transport/               # router、request id、recovery、access log
│   ├── auth/                    # handler/service/session/middleware
│   ├── user/                    # handler/service/repository/model
│   └── rbac/                    # handler/service/repository/middleware
├── migrations/                  # 0001_users.sql, 0002_rbac.sql
├── pkg/                         # 从旧仓库带走的那 9 个包
├── docs/
│   ├── journal/                 # 每日 3 行
│   ├── adr/                     # 设计决策
│   ├── http/                    # .http 验收脚本
│   └── notes/                   # 你自己的学习笔记
├── compose.yaml
├── Makefile
├── .env.example
└── README.md
```

### 3.3 分层规则

- 依赖方向：`transport → auth/user/rbac → pkg`；`pkg` 永不 import `internal`。
- 每个 feature 包自带 handler/service/repository/model，**按功能切，不按层切**；找一个功能只进一个目录。
- 跨 feature 只走接口：`auth` 需要用户信息时，定义 `UserReader` 接口，由 `user.Service` 实现，在 `platform` 装配。
- 禁止包级全局变量；依赖一律构造函数注入（沿用 `pkg` 的 Options 风格）。
- `internal/platform` 只做装配和生命周期，不写业务。

## 4. 关键设计决策（先定，避免边写边改）

### 4.1 认证

- access token：JWT，HS256，15 分钟；claims 含 `uid`、`sid`、`ver`。
- refresh token：`sid.secret`，secret 32 字节随机；Redis 只存 `sha256(secret)`；有效期 7 天。
- 会话：`sess:{sid}` hash（uid、ver、refresh_hash、prev_hash、ip、ua、created_at），`user_sessions:{uid}` set 做索引；TTL 7 天。
- 刷新：一次一换。当前 hash 匹配 → 轮换，`prev_hash` 记录上一枚；`prev_hash` 匹配 → 判定重放，删除会话并 401；都不匹配 → 401，**不吊销**（避免拿 sid 恶意吊销）。
- 登出：删除会话 + 索引。
- 改密：`users.auth_version + 1`，删除该用户全部会话。
- 鉴权中间件：解析 JWT → 读会话 → 校验 `uid/ver` 一致 → 加载权限。任何一步失败都 401/403，fail closed。
- **v1 不做宽限窗口**。理解“一次一换”后，再按 §M6 的可选任务加宽限，并写出“宽限不能被无限续期”的测试。

### 4.2 RBAC

- 表：`users`、`roles`、`permissions`、`user_roles`、`role_permissions`。
- 权限码：`资源:动作`，如 `user:list`、`user:create`。
- 中间件：`Require("user:list")`；每请求一条 SQL 取权限集合；`super_admin` 角色短路。
- 不在 v1 做权限缓存；等 M6 之后再考虑，且必须先有基准测试。

### 4.3 错误与响应

- 复用 `pkg/apperr` + `pkg/response`。
- 信封：`{"code":0,"message":"ok","data":...}`；失败时 `data` 省略。
- 业务码与 HTTP 状态分离：`40101` 凭证无效、`40102` 令牌过期、`40301` 无权限、`40401` 不存在、`40901` 冲突、`42201` 校验失败、`50001` 内部错误。
- 5xx 只记日志，不把 `Cause` 返回客户端。

### 4.4 配置

- env-first，12-factor；不引入 YAML 分层（旧仓库的 L1/L2/L3 是刻意放弃的复杂度）。
- 启动时校验：`DATABASE_URL`、`JWT_SECRET`（≥32 字节）、TTL 为正、端口合法；失败直接退出并打印缺哪项。
- `.env.example` 写全，`config` 包只读 env，不读文件。

### 4.5 迁移与 seed

- SQL 文件放 `migrations/`，`//go:embed` 进 `cmd/migrate`。
- 用 `pkg/migrate`：checksum 不可变、advisory lock、forward-only；**不提供 reset**。
- 表前缀 `app_`，SQL 里用 `{{prefix}}` 占位。
- seed 用 `pkg/seed`：管理员幂等创建（`ON CONFLICT (username) DO NOTHING`），密码来自 `BOOTSTRAP_ADMIN_PASSWORD`，为空则随机生成并打印一次。

### 4.6 测试

- `go test ./...` 只跑无外部依赖的单测；session 用 miniredis。
- 仓储集成测试放 `//go:build integration`，`TEST_DATABASE_URL` 存在才跑；`make test-integration`。
- handler 用 `httptest` + fake service。
- 覆盖目标：auth/session/rbac ≥ 80%，整体 ≥ 60%；不追求数字，追求“关键失败路径都有用例”。

## 5. 里程碑

> 每个里程碑结束都要：跑 `make check`、写 journal、让 AI 闭卷考你 10 题。未通过不进下一个。

### M0 冻结与开工（4–6 小时）

交付：

- 旧仓库打 tag、加冻结说明。
- 新仓库 `git init`，提交 README、`.gitignore`、`go.mod`、本文件。
- 复制 9 个 pkg（除 `session`），改 import 路径为新 module，`go test ./pkg/...` 全绿。
- 修 `pkg/redis` 的 sentinel panic：`mode=sentinel` 且 `RouteByLatency/RouteRandomly` 为真时返回错误；补一个表驱动测试。
- 首次提交信息写清“为什么带走这些包”。

验收：`go test ./pkg/...` 通过；你能说出每个包一句话职责。

### M1 能启动（8–12 小时）

交付：

- `internal/config`：env 加载 + 校验。
- `internal/platform`：logger、postgres、redis 装配；`Close` 收口。
- `internal/transport`：router、request id、recovery、access log。
- `/healthz`（进程活着）、`/readyz`（DB/Redis ping）。
- `cmd/api`：`signal.NotifyContext` + `http.Server.Shutdown`。
- `Makefile`：`run/test/vet/fmt/check`；`compose.yaml`：PG 18 + Redis 7。

验收：

```bash
docker compose up -d
make run
curl -i http://127.0.0.1:8080/healthz   # 200
curl -i http://127.0.0.1:8080/readyz    # 200，停掉 Redis 后 503
```

Ctrl+C 后日志出现 “shutdown complete”，无 panic。

### M2 能建库（8–12 小时）

交付：

- `migrations/0001_users.sql`：users 表（id、username 唯一、password_hash、display_name、status、auth_version、created_at、updated_at）。
- `cmd/migrate`：apply + `status` 子命令；embed migrations；接线 `pkg/migrate`。
- seed：管理员角色 + 管理员用户（`pkg/seed` + `pkg/password`）。
- `make migrate`、`make migrate-status`。

验收：

- 连续跑两次 `make migrate`，第二次是无操作；`migrate-status` 显示已应用。
- 连续跑两次 seed，只有一个管理员。
- 改一个已应用 SQL 文件再跑，必须报 checksum 错。

### M3 能登录（16–24 小时，分水岭）

交付：

- `internal/auth/session`：自己写，键布局与 §4.1 一致；轮换/重放/登出。
- `internal/auth`：密码校验、JWT 签发/解析、登录/刷新/登出/me。
- 中间件：Bearer 解析 + 会话校验 + `auth_version`。
- 测试：登录成功/失败、过期 access、刷新轮换、旧 refresh 重放吊销、登出后 401。
- `docs/adr/0001-auth-session.md`：一页，写清为什么这样设计、放弃了什么。
- `docs/http/auth.http`：可重复执行的验收脚本。

验收：

```bash
curl -s -X POST localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"..."}'
# 拿到 access_token / refresh_token
# 刷新后旧 refresh 再用一次 → 401，且会话被吊销
```

### M4 能鉴权（12–16 小时）

交付：

- `migrations/0002_rbac.sql`：roles、permissions、user_roles、role_permissions。
- seed：`super_admin` 角色、`user:list` 等权限、绑定管理员。
- `internal/rbac`：权限查询 + `Require(code)` 中间件。
- 用 `user:list` 保护 `GET /api/v1/users`（先返回空列表即可）。

验收矩阵：

| 场景 | 期望 |
|---|---|
| 无 token | 401 |
| 伪造/过期 token | 401 |
| 有效 token、无权限 | 403 |
| 有效 token、有权限 | 200 |
| 登出后 | 401 |

### M5 能管用户（12–16 小时）

交付：

- 用户 CRUD：列表（分页 `page/page_size`，上限 100）、创建、详情、更新、删除。
- 校验：用户名格式/唯一、密码长度、状态枚举；冲突返回 409。
- 安全：不能删除自己；不能删除最后一个 `super_admin`。
- 测试：service 表驱动 + handler httptest + 一个集成用例。

验收：用 `.http` 脚本从创建到删除跑通；重复用户名返回 409；越权返回 403。

### M6 能当模板（8–12 小时）

交付：

- README：快速开始、架构图（mermaid）、接口清单、目录说明、设计决策链接。
- `docs/adding-a-feature.md`：从迁移到测试的 8 步清单。
- CI：`go vet ./...`、`go test ./...`、`go build ./...`。
- Dockerfile（多阶段）。
- 可选：给 refresh 加 60 秒宽限，并写出“宽限不可无限续期”的测试（这时你已经理解为什么）。
- tag `v0.1.0`。

验收：删掉本地环境，按 README 从零跑起来；`make check` 全绿；让 AI 以“陌生人”视角挑 README 的漏洞。

## 6. AI 协作规则

1. **每一行业务代码你自己敲。** AI 不生成完整文件/模块，最多给 5 行示例。
2. **AI 只做五件事**：解释概念、review 你的代码、给测试用例清单、出题考你、给调试线索。
3. **30 分钟规则**：卡住先自己想 30 分钟；问 AI 时要“提示”，不要“答案”。
4. **当天消化**：任何 AI 给的片段，当天用自己的话写进 journal；写不出来就删掉重写。
5. **每周闭卷**：让 AI 就本周代码问 10 个问题，你答，它纠错；答不出的进下周阅读清单。

> 把 AI 当资深同事，不是外包团队。它可以挑毛病、讲原理、陪你复盘，但不替你写作业。

## 7. 认知保障机制

- **三句话提交门禁**：每个 commit 必须能说清——改了什么、为什么、回滚会坏什么。说不清就 squash 或重写。
- **journal**：`docs/journal/YYYY-MM-DD.md`，每天 3 行：做了什么 / 学到什么 / 还不懂什么。第三行是第二天的阅读清单。
- **教学回讲**：每个里程碑结束，写一段“如果我要教别人这个模块，我会怎么讲”。讲不顺就是没懂。
- **只读对照**：可以查旧仓库，但查完关掉，凭记忆写；写完再 diff。
- **WIP=1**：同时只做一个里程碑；想加的功能进 backlog。
- **自审 diff**：提交前像 review 别人的代码一样读一遍自己的 diff，尤其看错误路径。

## 8. 风险与止损

| 风险 | 征兆 | 对策 |
|---|---|---|
| 范围膨胀 | 想加部门/菜单/审计 | 回 §1.2，记 backlog，M6 前不做 |
| AI 接管 | 一次让 AI 写整个模块 | 触发 §6；删掉重写 |
| 完美主义 | 反复重构、迟迟不提交 | 里程碑优先；M6 前不优化 |
| 战线过长 | 两周没有可运行的提交 | 缩小当前 M，先做能 demo 的最小切片 |
| 对比焦虑 | 觉得旧仓库功能多 | 旧仓库是参考，不是 KPI |
| 重写失败 | 12 周还没到 M5 | 停止扩张，保留为学习项目，回旧仓库继续维护；不启动 v3 |

**硬止损**：M3 超过 4 周 → 砍掉 RBAC 缓存、分页、宽限，只保留“登录/刷新/登出 + 一个受保护接口”；仍不延期。

## 9. 第一周清单

- [ ] 旧仓库打 tag `ref-2026-12-03`，README 加冻结说明
- [ ] 新建仓库，提交 README、`.gitignore`、`go.mod`、本文件
- [ ] 复制 9 个 pkg（除 session），改 import 路径，`go test ./pkg/...` 全绿
- [ ] 修 redis sentinel panic + 测试（第一个自己修的 P1）
- [ ] 通读 apperr、logger，各写一页笔记
- [ ] 搭 M1 骨架：config/logger/postgres/redis/healthz
- [ ] 写第一篇 journal，让 AI 考你 5 题

## 10. 完成定义（DoD）

一个里程碑只有同时满足以下五条才算完成：

1. `make check` 通过（fmt + vet + test）。
2. 你能不看代码讲清这个里程碑的链路。
3. journal 已写，且“还不懂”一栏为空或已转成 backlog。
4. 没有 `TODO(learn)` 残留；有就说明还没消化。
5. commit 信息包含“为什么”，不只是“改了什么”。

## 附录 A：pkg 阅读地图

| 包 | 先读 | 练习 |
|---|---|---|
| apperr | 全部 | 加一个 `ErrConflict` 哨兵 + 测试 |
| logger | `logger.go` | 给 access log 加一个字段 |
| response | 全部 | 补一个 422 映射测试 |
| password | 全部 | 写 72/73 字节边界测试 |
| postgres | `Open` | 用 env 改连接池，观察启动日志 |
| redis | `newClient` | 修 sentinel route 校验 + 测试 |
| jwt | 全部 | 补过期/错类型/错密钥测试 |
| migrate | `Run`、`Status` | 解释 checksum 与 advisory lock |
| seed | `Run` | 加一个 `ON CONFLICT` seeder |
| session | **先别读** | 自己写完，再和旧实现对比 |

已有笔记按里程碑重读：

- M1：`docs/note/context取消树.md`、`从信号到进程退出.md`、`Redis客户端为什么没做成全局变量.md`
- M2：新写一篇“checksum 与 advisory lock”
- M3：`Bearer与OAuth2和JWT的区别.md`、`刷新令牌一次性使用.md`
- M4：`RBAC权限模型讲解.md`

## 附录 B：MVP 接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/auth/login` | 公开 | 用户名密码换 token |
| POST | `/api/v1/auth/refresh` | 公开 | refresh 换新对 |
| POST | `/api/v1/auth/logout` | 登录 | 吊销当前会话 |
| GET | `/api/v1/auth/me` | 登录 | 当前用户信息 |
| GET | `/api/v1/users` | `user:list` | 分页列表 |
| POST | `/api/v1/users` | `user:create` | 创建 |
| GET | `/api/v1/users/:id` | `user:read` | 详情 |
| PUT | `/api/v1/users/:id` | `user:update` | 更新 |
| DELETE | `/api/v1/users/:id` | `user:delete` | 删除 |

成功：`{"code":0,"message":"ok","data":{...}}`
失败：`{"code":40101,"message":"invalid credentials"}`

## 附录 C：MVP 表结构

```sql
{{prefix}}users (
  id bigint generated always as identity primary key,
  username text not null unique,
  password_hash text not null,
  display_name text not null default '',
  status smallint not null default 1,
  auth_version bigint not null default 1,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);

{{prefix}}roles (
  id bigint generated always as identity primary key,
  code text not null unique,
  name text not null
);

{{prefix}}permissions (
  id bigint generated always as identity primary key,
  code text not null unique,
  name text not null
);

{{prefix}}user_roles (
  user_id bigint not null references {{prefix}}users(id) on delete cascade,
  role_id bigint not null references {{prefix}}roles(id) on delete cascade,
  primary key (user_id, role_id)
);

{{prefix}}role_permissions (
  role_id bigint not null references {{prefix}}roles(id) on delete cascade,
  permission_id bigint not null references {{prefix}}permissions(id) on delete cascade,
  primary key (role_id, permission_id)
);
```

## 附录 D：journal 模板

```markdown
# 2026-12-XX

## 做了什么
-

## 学到什么
-

## 还不懂 / 明天读什么
-
```

## 附录 E：术语

- **access token**：短期 JWT，放 `Authorization: Bearer`。
- **refresh token**：长期不透明令牌，只用于换新 access。
- **session**：Redis 里的服务端会话，可被吊销。
- **auth_version**：用户级版本号，改密时 +1，旧 token 全部失效。
- **RBAC**：用户 → 角色 → 权限，鉴权看权限码。
- **envelope**：统一响应信封 `{code,message,data}`。
- **walking skeleton**：能端到端跑通的最小链路，先跑通再长肉。
