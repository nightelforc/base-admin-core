# 数据库迁移（migrate）

`cmd/migrate` 是唯一执行 DDL 与引导数据的入口，供集群 Job 在服务启动前调用，
也可以在本地直接用 `go run` 运行。`cmd/server` 永远不建表、不跑 AutoMigrate。

SQL 放在 `backend/database/`（`package database` 用 `go:embed` 导出 `FS`），
执行器在 `pkg/migrate`，seed 执行器在 `pkg/seed`、注册表在 `internal/seeders`。

## 一条命令

```bash
go run ./cmd/migrate            # schema → seed → bootstrap（Job 默认）
go run ./cmd/migrate schema     # 只应用结构变更
go run ./cmd/migrate seed       # 只运行数据填充
go run ./cmd/migrate status     # 只读对比本地文件与数据库记账表
go run ./cmd/migrate --dry-run  # 打印将要发生的事，不写库
```

本地快捷方式：

```bash
make backend-migrate         # 等同于 go run ./cmd/migrate
make backend-migrate-status  # 等同于 go run ./cmd/migrate status
```

超时可以用 flag 覆盖（`0` 表示使用默认值，负值表示不设限）：

| flag | 默认 | 作用 |
| --- | --- | --- |
| `--lock-timeout` | 3s | 单条语句等表锁的上限；被长事务占表时快速失败 |
| `--statement-timeout` | 5m | 单条迁移语句的执行上限 |
| `--lock-wait` | 30s | 等迁移 advisory lock 的总预算 |

## 文件约定

迁移文件放在 `backend/database/`，由 `//go:embed *.sql` 打进二进制。

- 命名 `NNNN_snake_case.sql`：四位编号严格递增、不复用；编号允许有空洞（如
  `0001`、`0005`），但不允许两个文件同号。
- 所有表名、索引名、约束名都写 `{{prefix}}`，执行器替换 `DB_TABLE_PREFIX`；
  不要写死 `base_`、也不要写 `public.`。
- 编码固定 UTF-8（无 BOM）+ LF。执行器会拒绝 BOM 与 CRLF，否则 checksum 会
  因平台而异。
- 文件内不要写 `BEGIN` / `COMMIT`：事务由执行器按文件开启。
- 确实必须在事务外执行的单条幂等语句（如 `CREATE INDEX CONCURRENTLY`），在
  文件头写 `-- migrate:no-transaction`。执行器会校验它恰好只有一条语句。
- 一个文件承载一个逻辑变更；发布前可以改，发布后只能追加。

## 执行语义

1. `Load` 校验命名、编号、编码，并渲染前缀；
2. 连接 PostgreSQL（简单协议，允许一个文件包含多条语句）；
3. `pg_try_advisory_lock` 轮询拿锁，超时报“另一个迁移正在运行”；
4. 记账表不存在时创建 `{{prefix}}schema_migrations`；
5. 按文件名顺序逐条应用：默认每条一个事务，事务内执行文件、写入 filename /
   checksum / duration_ms 后提交；
6. 已应用文件的 checksum 不一致时硬失败，不尝试修复；
7. 返回执行条数；0 条表示已是最新。

失败一律非零退出；因为每条迁移只提交一次，重跑是安全的。`55P03`（等锁超时）
与 `57014`（语句超时）会被翻译成带“重试”提示的错误，方便 Job 的 backoff 判断。

## 发布前 vs 发布后

- 迁移文件是**变更日志**，不是当前 schema 的说明书：新环境从 `0001` 重放到
  终态，生产库真实经历每一步。
- 只要文件被应用到任何共享环境（staging / 生产），就冻结：改它会让 checksum
  冲突，也会让各环境的历史分叉。
- 第一次正式发布之前属于“发布前窗口”：`0001` 可以整体重写；一个功能分支内
  新增的迁移在合并前压成一个。发布之后只追加（`0005_...`）。
- 服务迁到新环境靠“从 `0001` 全量重放”，不是拷库；几百个文件再考虑“基线 +
  标记已应用”的压平方案。

## 与 seed 的分工

- 结构变更走迁移：一次性、不可变、带 checksum，文件在 `backend/database/`。
- 基线数据与需要随代码演进的数据走 seeder：每次部署都跑，按业务自然键幂等
  写入，不覆盖运营手工修改过的字段。执行器在 `pkg/seed`，数据注册在
  `internal/seeders`（`var All []seed.Seeder`）。
- 目前 `seeders.All` 为空：角色、菜单、授权等 RBAC 内容要等权限模型定稿后再注册，
  顺序按依赖（roles → menus → grants）。框架本身已就绪，注册即生效。
- 每个 seeder 一个事务，成功后在同一个事务里写 `seed_runs`（`applied_at`、
  `duration_ms`）；`migrate status` 会展示已跑、未跑、以及已从代码移除
  （stale）的 seeder。
- 种子数据回归后继续用固定 ID，并把序列推到
  `GREATEST(MAX(id), 1000/10000)`，后续通过接口创建的行不会撞号。
- `ON CONFLICT DO NOTHING` 保证运营改过的内置行不被覆盖；代价是软删除的内置
  行不会自动复活，依赖它的步骤会明确报错。

## 在 Job 中使用

Job 只调用同一个二进制，不需要单独的脚本：

```yaml
command: ["/app/migrate"]
args: ["migrate"]        # 或 status / schema / seed
backoffLimit: 3
activeDeadlineSeconds: 600
```

建议在滚动更新前先跑一次 `status` 确认没有 checksum 冲突；冲突重试也不会好，
必须先修文件或补一条新迁移。

## 常见错误

| 错误 | 含义 | 处理 |
| --- | --- | --- |
| `was modified after being applied` | 已应用文件被改 | 恢复原内容；确需变更就新增一条迁移 |
| `another migration is running` | 另一个实例持有 advisory lock | 等它结束；不要强杀持锁会话 |
| `database object is locked by another session` | 表被长事务占用 | 查 `pg_stat_activity`，结束后重试 |
| `exceeded statement_timeout` | 单条语句超过 5m | 拆成多条；确需长跑再调大或关闭上限并评审 |
| `does not follow the NNNN_snake_case.sql` | 文件名不合规 | 重命名；不要用 `add_xxx.sql` |
| `uses CRLF line endings` | 换行符被平台改写 | 用 LF 保存（仓库 `.gitattributes` 已固定） |

## 还没做

- Stage 4：Job 清单、`make db-reset` 等本地一键流程；
- 可选：`cmd/server` 启动时调用 `migrate.Status` 做只读自检；
- Stage 5：按 RBAC 模型重写 `0001` / `0002`（含菜单 seeder）。
