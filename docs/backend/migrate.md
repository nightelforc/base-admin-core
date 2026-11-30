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
go run ./cmd/migrate check      # 部署前自检：未对齐则退出 1（只读）
go run ./cmd/migrate reset --yes  # 删除本前缀的全部表（仅本地重建）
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
5. 先整体比对全部已应用文件的 checksum：任何一条不一致就退出，不应用任何
   pending——避免“改坏的 `0003` 排在待应用的 `0002` 之后”时库前进一半；
6. 按文件名顺序逐条应用：默认每条一个事务，事务内执行文件、写入 filename /
   checksum / duration_ms 后提交；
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

## 本地重建

改动了已应用的文件、或想把本地库清干净时，用 reset 重建：

```bash
make backend-db-reset                  # 删除本前缀全部表，再跑一次完整迁移
go run ./cmd/migrate reset --dry-run   # 只列出将被删除的表
```

`reset` 只删除名字以 `DB_TABLE_PREFIX` 开头的表（同一 schema 里别的系统的表
不受影响），并与 `Run` 共用 advisory lock。它必须带 `--yes` 才会真正执行；前缀
为空时直接拒绝，避免误删整个 schema。它不负责重新迁移，`make backend-db-reset`
会紧接着执行一次完整迁移。

## 与 seed 的分工

两者的边界不是“谁先跑”，而是**描述的是状态还是动作**：

- **迁移**描述“在某个时间点对数据做了什么”：一次性、不可变、带 checksum。
  适合结构变更、历史数据回填、既有默认值的一次性修正。
- **seeder** 描述“系统应该有什么状态”：每次部署都跑，按自然键幂等写入，
  结果收敛到代码里写的样子。适合角色、菜单、权限目录、默认配置项。

一句话：**希望“只发生一次”的，写迁移；希望“每次部署都对齐”的，写 seeder。**
把一次性动作写成 seeder，它会被每次部署重复执行；把期望状态写成迁移，
每加一条数据就要发一个版本。

### seeder 不会重填旧数据

seeder 每次部署全跑，但“全跑”不等于“重写一遍”：已有行是否变化由
`ON CONFLICT` 分支决定。

| 写法 | 语义 | 适合 |
| --- | --- | --- |
| `ON CONFLICT (key) DO NOTHING` | 只补缺，永不覆盖 | 运营可编辑的配置项、内置行 |
| `DO UPDATE SET … WHERE built_in` | 内置行以代码为准，运营新增的行不动 | 半托管数据集 |
| `DO UPDATE SET …`（无条件） | 每次部署都以代码为准 | 完全由代码控制的数据（权限目录） |

```go
tx.Exec(ctx, `
INSERT INTO `+tx.Table("settings")+` (key, value, built_in) VALUES
    ('page.size',  '20', true),
    ('feature.ai', 'on', true)
ON CONFLICT (key) DO NOTHING`)
```

新增一条默认配置时只往 `VALUES` 里加一行；已存在的行进入冲突分支后跳过。
只有空表（新环境）才会真正插入全集。

### 必须显式处理的边界

- **删除不会自动发生。** seeder 只 upsert；从列表里删掉一行，数据库里那行仍
  在。下线一个配置项要么写迁移 `DELETE`，要么在 seeder 里
  `DELETE … WHERE key NOT IN (…)`（等于维护“期望全集”，适合小表）。
- **无条件 upsert 会覆盖运营修改。** 只有确定“这个字段永远由代码说了算”时才
  用；否则加 `WHERE built_in` 或退回 `DO NOTHING`。
- **`seed_runs` 不是版本号。** 它只记录最近一次成功时间与耗时，不参与决策；
  不要拿它做“跑过就跳过”，否则代码改了也不生效。
- `DO NOTHING` 的代价：软删除的内置行不会自动复活，依赖它的步骤会明确报错。

### 拆分与键

- 按数据集拆 seeder（`roles`、`menus`），不要按版本拆
  （`settings_2026_11` 没有“只跑一次”的语义）；每个 seeder 一个事务。
- 幂等键用自然键（`code` / `name`），不要用自增 ID；本仓库的 RBAC 种子不写死
  ID，授权行由 name/code 反查得到。固定 ID 只在一次性迁移引用外键时使用。
- 种子数据使用固定 ID 时，把序列推到 `GREATEST(MAX(id), 1000/10000)`，后续
  通过接口创建的行不会撞号。
- 执行顺序等于注册顺序，依赖靠顺序表达：roles → menus。**不种授权**：
  `role_menus` 是运营数据，部署不能替运营决定谁该有什么。
- 每个 seeder 成功后在同一个事务里写 `seed_runs`（`applied_at`、`duration_ms`）；
  `migrate status` 展示已跑、未跑、以及已从代码移除（stale）的 seeder。
- 当前 `seeders.All` 注册 `roles`、`menus` 两个 seeder；旧的 `grants` 已移除。

## 在 Job 中使用

Job 只调用同一个二进制，不需要单独的脚本。清单在
`backend/deploy/k8s/job-migrate.yaml`，与 Deployment 使用同一镜像：

```bash
kubectl -n base-admin delete job base-admin-migrate --ignore-not-found
kubectl -n base-admin apply -f backend/deploy/k8s/job-migrate.yaml
kubectl -n base-admin wait --for=condition=complete --timeout=600s job/base-admin-migrate
```

Job 名固定，已完成的 Job 不会因再次 apply 而重跑，所以流水线要先删除再创建。
建议在滚动更新前先跑一次 `status` 确认没有 checksum 冲突；冲突重试也不会好，
必须先修文件或补一条新迁移。

服务本身不做启动自检：**Job 与 server 是两个独立的发布单元，顺序由发布流程保证**。

## 发布顺序

1. 可选：先跑 `status` 确认没有 checksum 冲突。
2. 跑迁移 Job，等它成功退出。
3. 再滚动 Deployment。

只要本次发布包含新的 `backend/database/*.sql`，第 2 步不能省：

```bash
git diff --name-only <上一个发布 tag>..HEAD -- 'backend/database/*.sql'
```

有输出就必须先发 Job。

Job 和 server 不同时发布时，规则不变——**永远是 Job 在前**：

- **只发 schema，server 稍后**：新迁移必须写成 expand 形态——只加表、加可空列、加索引，不删列、不改语义，保证仍在运行的旧 server 不受影响；删列、改类型这类收缩动作放到旧 server 全部下线之后。
- **server 先于 Job**：只允许本次没有任何 SQL 变更。新代码依赖新列而库还是旧的，会直接报错。
- **回滚**：先回滚 server，再评估 schema。迁移没有 down 脚本，schema 回滚只能新增一条反向迁移。

需要判定时随时手动执行 `go run ./cmd/migrate check`（只读，未对齐退出 1，可直接写进流水线）。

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

- Stage 5：按 [ADR 0001](../adr/0001-rbac-permission-model.md) 新增 `0003_rbac.sql`，并补 `roles → menus → grants` 三个 seeder。
