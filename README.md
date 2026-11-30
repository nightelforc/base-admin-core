# base-admin-core

**Gin + GORM** 的可复用后端服务基座，配 **Vben Admin 5 (Vue 3 + Naive UI)** 前端模板。

`backend/` 不绑定“管理后台”这一种形态：认证与会话、RBAC、审计、配置装载、日志、PostgreSQL/Redis 接入、超时与优雅退出都是通用能力，分层约定（handler → service → repository → pkg）对管理后台和对外服务同样适用。当前用管理后台的业务来驱动这些基础能力落地——它既是可用的后台，也是继续往上长业务之前的底座。`frontend/` 目前只覆盖管理后台一侧，作为基座的参考实现。

- 前端：[vue-vben-admin](https://github.com/vbenjs/vue-vben-admin) v5.7.0（`apps/web-naive` 精简为单应用 `frontend/apps/web`），UI 组件库为 Naive UI。
- 后端：Gin + GORM，PostgreSQL 18，Redis 7，JWT（access + refresh）+ Redis 会话，RBAC 权限，审计日志。
- 数据表统一前缀，默认 `base_`，通过环境变量 `DB_TABLE_PREFIX` 配置，可与其他系统共用一个数据库。
- 全量配置在 `backend/config.yaml`，按 L1/L2/L3 分级；环境变量（`backend/.env`、ConfigMap、Secret）只做覆盖，代码中不保留硬编码连接串与密钥。
- `backend/` 与 `frontend/` 目录彼此独立，可分别构建、分别部署、分别扩缩容；后端部署清单位于 `backend/deploy/`。

## 界面预览

| 登录 | 工作台 |
| --- | --- |
| ![登录](docs/screenshots/login.png) | ![工作台](docs/screenshots/dashboard.png) |

| 用户管理 | 角色权限分配 |
| --- | --- |
| ![用户管理](docs/screenshots/user.png) | ![角色管理](docs/screenshots/role.png) |

| 菜单管理 | 操作日志 |
| --- | --- |
| ![菜单管理](docs/screenshots/menu.png) | ![操作日志](docs/screenshots/operation-log.png) |

## 目录结构

```
base-admin-core/
├── backend/                     Go 服务
│   ├── cmd/
│   │   ├── server/              启动 HTTP 服务（不执行迁移）
│   │   └── migrate/             迁移、数据填充与首个管理员初始化（Job 入口）
│   ├── internal/                 应用私有代码（Go 编译期禁止外部 import）
│   │   ├── bootstrap/           首个管理员初始化（由 migrate Job 调用）
│   │   ├── config/              config.yaml 加载、环境变量覆盖与启动校验
│   │   ├── handler/             HTTP 处理器（参数绑定 + 调用 service）
│   │   ├── middleware/          请求 ID / 访问日志 / 恢复 / CORS / 认证 / 鉴权 / 操作日志
│   │   ├── model/               GORM 模型与常量
│   │   ├── repository/          数据访问层（仅此层出现 SQL）
│   │   ├── router/              路由注册（按模块分文件，权限码与路径同处声明）
│   │   ├── seeders/             基线数据 seeder（隐藏超管角色与菜单树）
│   │   ├── server/              HTTP 服务生命周期、请求 deadline 与优雅退出
│   │   ├── service/             业务逻辑层
│   │   └── throttle/            登录失败限流（应用策略，因此不前移到 pkg）
│   ├── pkg/                     可复用基础设施（不依赖 internal，可被其他项目 import）
│   │   ├── apperr/              业务错误码与 HTTP 状态映射
│   │   ├── jwt/                 JWT 签发与校验
│   │   ├── logger/              slog 日志与 GORM 适配
│   │   ├── migrate/             SQL 迁移执行器（前缀占位符 + 校验和）
│   │   ├── password/            bcrypt 密码哈希与随机密码
│   │   ├── postgres/            PostgreSQL / GORM 连接与连接池
│   │   ├── redis/               Redis 客户端
│   │   ├── response/            统一响应封装与参数绑定
│   │   ├── seed/                可重复数据填充执行器（事务 + 记账）
│   │   └── session/             Redis 会话存取
│   ├── database/                内嵌 SQL 迁移脚本（package database）
│   ├── deploy/                  后端部署清单
│   │   └── k8s/                 ConfigMap / Secret（envFrom 覆盖 config.yaml）
│   ├── config.yaml              全量配置（L1/L2/L3 分级，含默认值）
│   └── .env.example             环境变量覆盖示例
├── frontend/                    Vben 5 monorepo（仅保留 Naive UI 应用）
│   └── apps/web/                src/api、src/views、src/router、src/store
├── docs/                        架构、接口、部署说明
├── Makefile                     常用命令
└── .dev/env.ps1                 Windows 本地开发环境变量（把 Go/pnpm 缓存放仓库内）
```

## 快速开始

### 1. 后端

```bash
cd backend
cp .env.example .env      # 可选：覆盖数据库口令、Redis 口令、JWT_SECRET 等
go run ./cmd/migrate      # 建表 + seed + 首个管理员（可重复执行）
go run ./cmd/server       # 默认监听 :8080，不再执行迁移
```

`cmd/migrate` 是给集群 Job 用的独立入口：迁移持 advisory lock、按 checksum 校验，bootstrap 幂等。若 `BOOTSTRAP_ADMIN_PASSWORD` 留空，会生成随机密码并在 Job 日志中打印一次；生产建议在 Secret 中显式设置。初始管理员用户名由 `BOOTSTRAP_ADMIN_USERNAME` 决定。

### 2. 前端

```bash
cd frontend
pnpm install
pnpm dev                  # http://127.0.0.1:5888，/api 代理到 http://127.0.0.1:8080
```

生产构建：`pnpm build`，产物位于 `frontend/apps/web/dist`（同时生成 `dist.zip`）。

### Windows 本地开发说明

本仓库的 Go 缓存与 pnpm store 都落在仓库内的 `.cache/`（`.gitignore` 已忽略），避免污染全局目录：

```powershell
iex (Get-Content .dev\env.ps1 -Raw)      # 设置 GOPATH/GOMODCACHE/GOCACHE/PNPM_HOME 等
```

若安装依赖时跳过了生命周期脚本（`pnpm install --ignore-scripts`），vben 的 workspace 包需要手工生成 stub，否则
`vite.config.ts` 会报 `Failed to resolve entry for package "@vben/vite-config"`：

```bash
pnpm -F @vben/vite-config run stub
pnpm -F @vben/node-utils run stub
```

> `frontend/.npmrc` 中显式设置了 `node-linker=hoisted`：vben 的 `stub`（tsdown）在部分沙箱/受限环境下无法穿透
> pnpm 的 junction 软链，改为平铺安装可避免 `Cannot find package 'ansis'` 一类的解析失败。

### 3. 常用命令

```bash
make help                 # 查看全部命令
make backend-migrate      # 建表 + seed + 首个管理员（可重复执行）
make backend-db-reset     # 本地清库并重跑迁移（不可恢复）
make backend-check        # gofmt + go vet + go test
make frontend-typecheck   # vue-tsc 类型检查
make check                # 前后端一起检查
```

## 配置

配置按“`backend/config.yaml` < 环境变量”加载：`config.yaml` 是全量配置，也是默认值的唯一来源；环境变量只覆盖需要按环境改的项。全量配置与分级注释见
[`backend/config.yaml`](backend/config.yaml)，需要覆盖的示例见
[`backend/.env.example`](backend/.env.example) 与 [docs/deployment.md](docs/deployment.md)。
`CONFIG_FILE` 可指定配置文件路径；未设置时依次查找 `./config.yaml`、`./backend/config.yaml`。

关键项（默认值均来自 `backend/config.yaml`，环境变量只覆盖显式设置的项）：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `CONFIG_FILE` | 自动查找 | 全量配置文件路径 |
| `HTTP_REQUEST_TIMEOUT` | `30s` | 单请求处理时限，超时返回 504；`0` 关闭 |
| `DB_TABLE_PREFIX` | `base_` | 数据表统一前缀，可为空 |
| `DB_HOST` / `DB_PORT` / `DB_USER` / `DB_PASSWORD` / `DB_NAME` | - | PostgreSQL 连接 |
| `REDIS_MODE` | `standalone` | `standalone` 直连；`sentinel` 经哨兵发现主节点 |
| `REDIS_ADDRS` | `127.0.0.1:6379` | 连接目标地址，逗号分隔；单机恰好一个，哨兵填哨兵节点 |
| `REDIS_MASTER_NAME` | - | 哨兵模式必填：主节点名 |
| `REDIS_USERNAME` / `REDIS_PASSWORD` / `REDIS_DB` | - | 数据节点凭据与库号 |
| `REDIS_KEY_PREFIX` | `base-admin:` | Redis key 命名空间，避免与其他系统冲突 |
| `REDIS_TLS_ENABLED` | `false` | 开启传输加密；托管 Redis 强制 in-transit encryption 时打开 |
| `REDIS_TLS_CA_FILE` / `REDIS_TLS_SERVER_NAME` | - | 私有 CA 路径、证书校验名；留空分别用系统根证书与连接地址主机名 |
| `REDIS_TLS_CERT_FILE` / `REDIS_TLS_KEY_FILE` | - | 客户端证书与私钥（mTLS），必须成对出现 |
| `JWT_SECRET` | - | 必填，至少 32 字符（`openssl rand -base64 48`） |
| `JWT_ACCESS_TTL` / `JWT_REFRESH_TTL` | `30m` / `168h` | access / refresh 有效期 |
| `SECURITY_LOGIN_MAX_ATTEMPTS` | `5` | 登录失败次数阈值（窗口内） |
| `BOOTSTRAP_ADMIN_USERNAME` / `BOOTSTRAP_ADMIN_PASSWORD` | `admin` / 空 | 超级管理员初始化 |

## 接口约定

- 统一前缀 `/api/v1`，统一响应体 `{"code":0,"message":"ok","data":...}`，`code=0` 表示成功。
- 认证：`Authorization: Bearer <accessToken>`；access 过期用 `POST /auth/refresh` 换新（refresh token 轮换）。
- 菜单即路由：`GET /auth/menus` 返回 Vben 后端模式可直接消费的路由记录。
- 权限码：`GET /auth/codes` 返回当前用户权限码（如 `system:user:create`），前端用 `v-access:code` 控制按钮。

明细见 [docs/api.md](docs/api.md)。

## 文档

- [架构说明](docs/architecture.md)：分层、认证与权限、表前缀与迁移、审计日志。
- [架构决策](docs/adr/README.md)：已定稿的决策记录，权限模型见 [ADR 0001](docs/adr/0001-rbac-permission-model.md)。
- [接口文档](docs/api.md)：全部接口与请求/响应示例。
- [部署说明](docs/deployment.md)：构建、反向代理、systemd、环境变量清单。
- [配置说明](docs/backend/config.md)：分层装配、配置文件查找、扩展方式。
- [监控模块](docs/backend/monitor.md)：采样调度、判定策略、日志契约、扩展与已知缺口。
- [技术笔记](docs/note/README.md)：信号与进程退出、`context` 取消树、Go 并发控制的学习顺序。


## License

[MIT](LICENSE)
