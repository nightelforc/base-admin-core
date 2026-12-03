# ADR 0001：RBAC 权限模型（基线）

- 日期：2026-11-27
- 状态：已接受（本文件是基线；代码按第 13 节落地）
- 结论：用户—角色—菜单三层、角色平级（RBAC0），菜单树同时是路由表和权限点注册表；每个页面的查看/新增/修改/删除/导出/导入分别是一个可独立勾选的动作权限点；`super_admin` 按角色 code 短路且不落授权行；菜单结构只由代码与 seeder 维护，后台运行时只能调整标题、排序、显隐；基线数据由两个幂等 seeder 维护。

## 1. 目标

给后台定义一套**从零设计**的权限基线：既能表达"只能看不能改"，也能表达"能增能改不能删"，同时不引入第二套权限来源、不让运营在授权界面上做不可能完成的勾选。

本文只定模型与基线数据，不写实现细节到函数级；实现落点见 §13。

## 2. 需求

| 编号 | 需求 |
| --- | --- |
| R1 | 角色按岗位划分（管理员、纯浏览、审计…），一个用户可挂多个角色，权限取并集 |
| R2 | 页面内的动作可独立授权：查看、新增、修改、删除、导出、导入逐项控制 |
| R3 | 能建出"纯浏览角色"：能进页面、能查列表，不能做任何写操作，也不能导出 |
| R4 | 也能建出"可增可改、不可删"的角色（如运营），删除只留给管理员 |
| R5 | 导出是独立权限，不与查看共用：能看不等于能导 |
| R6 | 权限变更即时生效，不要求重新登录或手动踢会话 |
| R7 | 基线数据（角色/菜单/按钮/授权）由代码维护，部署幂等，且不覆盖运营改过的开关 |
| R8 | 菜单结构不提供运行时新增/删除/改码/启停入口，全部由代码与 seeder 维护；后台只可调整标题、排序、显隐；内置角色不可删、不可改名 |
| R9 | 菜单即路由：`/auth/menus` 直接输出前端可消费的路由树 |
| R10 | 越权风险有兜底：授权、改角色这类操作自身也受权限码和提升规则约束 |

## 3. 模型

### 3.1 实体与关系

```
users ──< user_roles >── roles ──< role_menus >── menus(树)
                                                    ├─ catalog   目录，仅导航
                                                    ├─ menu      页面，携带 xxx:list
                                                    └─ button    动作权限点（不渲染成路由）
```

- `roles`：角色，平级，无父子。
- `menus` 是一棵树，三种节点承担不同职责：`catalog` 只做分组，`menu` 是页面（对应一个前端组件和一个查询入口），`button` 是页面下的动作（新增/修改/删除/导出/导入/分配…），不产生路由。
- `user_roles`、`role_menus` 是两张纯关联表，没有额外字段（`created_at` 之外）。
- 一个用户的权限码 = 其所有启用角色所授菜单节点上的非空 `permission` 去重集合；路由 = 其所有启用角色所授、可路由且启用的菜单节点组成的树。

### 3.2 模型级别：RBAC0

| 模型 | 一句话 | 本系统 |
| --- | --- | --- |
| RBAC0 | 用户挂角色，角色挂权限，角色平级 | **采用** |
| RBAC1 | 角色可继承角色（父角色自动拥有子角色权限） | 不做，用"一人挂多角色"取并集替代 |
| RBAC2 | 加运行期约束：互斥角色、数量上限、先决角色 | 不做；只保留静态保护规则（§9） |
| RBAC3 | RBAC1 + RBAC2 | 不做 |

两点必须写清，避免后来的读者误判：

- **菜单树的父子不是角色继承**。目录→页面→按钮是导航与权限点的结构；角色之间没有任何层级关系，`super_admin` 也不是 `admin` 的父角色，它是代码里的一次短路。
- 需要"管理员天然拥有普通用户权限"时，正确做法是给管理员多挂一个角色，而不是加角色继承。只有当角色数量多到必须复用层级时，才值得引入 `roles.parent_id` 并把权限查询改成沿链展开（届时新增 ADR）。

### 3.3 为什么权限点长在菜单树上

一份数据同时是三种视图：前端路由、权限码注册表、后台"角色授权"的可勾选树。三处引用同一份记录，不会出现"菜单删了码还在"或"码改了菜单不知道"。

否决的方案：

- **独立 `permissions` 表**：需要与菜单表双写并互相对账，还要定义"没挂到任何菜单的码"如何展示；授权界面要么两棵树，要么把权限树映射回菜单树，复杂度更高而无收益。
- **casbin 之类的策略引擎**：策略存在自己的 adapter 里，等于第二套授权来源，菜单管理面和策略管理面各维护一份。
- **用户直授权限**：绕过角色，回收、审计、批量调整都变难，且与"角色即岗位"的运营模型冲突。

## 4. 权限码规范

### 4.1 格式

`{域}:{资源}:{动作}`，全小写，段内允许数字和连字符。

```
system:user:create          // 系统域 / 用户 / 新增
system:log:export           // 系统域 / 日志 / 导出
```

### 4.2 动作闭集

动作段必须是下表之一，新增动作先在此登记、再写常量、再挂节点：

| 动作 | 含义 | 典型位置 |
| --- | --- | --- |
| `list` | 进入页面 / 查询列表 | 页面节点（`menu`） |
| `create` | 新增 | 按钮 |
| `update` | 修改、状态切换 | 按钮 |
| `delete` | 删除 | 按钮 |
| `export` | 导出（数据外带） | 按钮 |
| `import` | 导入 | 按钮 |
| `assign` | 分配类操作（分配权限、分配角色） | 按钮 |
| `copy` | 以现有记录为模板复制（角色复制） | 按钮 |
| `reset-password` | 重置密码（敏感） | 按钮 |

不设 `view`、`read`、`detail`：查看就是 `list`，详情页复用 `list`，否则同一件事会有三种写法。

### 4.3 节点与码的对应规则

| 节点类型 | `permission` | 规则 |
| --- | --- | --- |
| `catalog` | 必须为空 | 不承载权限 |
| `menu` | 可空；非空必须是 `:list` | 仅需登录即可访问的页面（如工作台）留空 |
| `button` | 必须非空，且动作 ≠ `list` | 每个动作一个节点 |
| `embedded` / `link` | 必须为空 | 外链不涉及后端鉴权 |

这些规则是**基线数据约定**：菜单结构由 seeder 维护，码的格式、动作白名单、类型对应关系在评审与 seed 测试中保证；`service/menu.go` 不再提供菜单结构写入口，只有 `UpdateDisplay` 修改 `title/sort/visible`（§9.5）。

### 4.4 码是能力标识，允许重复

同一能力可以挂在多个节点上。基线里就有两例：

- 登录日志页与操作日志页共用 `system:log:list`；
- 两页的导出按钮共用 `system:log:export`。

语义是"只要授了其中任一节点，该码就生效；全部撤掉才失效"。因此**不建 `permission` 唯一索引**，后台授权树的说明文案也必须写明这一点，否则运营会以为"勾一个节点只授一个页面"。

### 4.5 导出单独成码

能看不等于能导：导出意味着数据离开系统，通常比在页面上看更敏感。`export` 一律独立成码，不复用 `list`。

- 导出若在浏览器端生成文件（当前实现方式），码只控制按钮显隐，数据本身受 `list` 保护；
- 将来若改为服务端生成，导出接口挂同一个 `export` 码即可，前端无需改动。

### 4.6 不新建权限表

权限点的唯一事实来源是 `menus.permission`。`model/consts.go` 里的常量是给代码用的名字，不是另一个注册表；新增权限的 PR 必须同时改常量、seeder、handler 挂码、前端按钮，四处缺一即视为缺陷。

## 5. 生效规则

用户当前生效的权限码与路由，必须同时满足：

```
用户启用且未软删
角色启用且未软删
菜单启用且未软删
```

- **停用角色立即收回其全部授权**，不要求运营先清空 `role_menus`。这条必须由查询保证：权限码与路由查询都要 join `roles` 并过滤 `status = 1 AND deleted_at IS NULL`。
- 停用目录只影响导航展示（前端拿不到该目录下的路由）；子页面自身的码是否生效只看该页面节点自己的状态。要让某页彻底失效，停用它本身。
- 停用页面立即收回该页的 `list` 码；停用按钮节点立即收回对应动作码。
- 软删的角色/菜单与其授权行不再参与任何查询；`role_menus` 里残留的行不清理，恢复即恢复。
- 鉴权入口默认拒绝：除公开接口（登录、刷新）和"仅需登录"接口（profile、改密、登出、codes、menus、dashboard）外，每个接口必须显式挂 `RequirePermission`。新增接口漏挂码视为缺陷。
- `super_admin` 例外：不查授权，`Can` 直接放行，`/auth/codes` 返回全量码，`/auth/menus` 返回全量路由。

## 6. 数据模型

`0003_rbac.sql`，四张表（均带表前缀）：

```sql
CREATE TABLE {{prefix}}roles (
    id          bigserial    PRIMARY KEY,
    code        varchar(64)  NOT NULL,
    name        varchar(64)  NOT NULL,
    description varchar(255) NOT NULL DEFAULT '',
    sort        integer      NOT NULL DEFAULT 0,
    status      smallint     NOT NULL DEFAULT 1,
    built_in    boolean      NOT NULL DEFAULT false,
    created_at  timestamptz  NOT NULL DEFAULT now(),
    updated_at  timestamptz  NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);
CREATE UNIQUE INDEX ux_{{prefix}}roles_code ON {{prefix}}roles (code) WHERE deleted_at IS NULL;
CREATE INDEX ix_{{prefix}}roles_status ON {{prefix}}roles (status);
CREATE INDEX ix_{{prefix}}roles_deleted_at ON {{prefix}}roles (deleted_at);

CREATE TABLE {{prefix}}menus (
    id          bigserial    PRIMARY KEY,
    parent_id   bigint       NOT NULL DEFAULT 0,
    type        varchar(16)  NOT NULL DEFAULT 'menu',
    name        varchar(64)  NOT NULL,
    title       varchar(64)  NOT NULL,
    path        varchar(255) NOT NULL DEFAULT '',
    component   varchar(255) NOT NULL DEFAULT '',
    redirect    varchar(255) NOT NULL DEFAULT '',
    icon        varchar(64)  NOT NULL DEFAULT '',
    link        varchar(512) NOT NULL DEFAULT '',
    permission  varchar(128) NOT NULL DEFAULT '',
    sort        integer      NOT NULL DEFAULT 0,
    visible     boolean      NOT NULL DEFAULT true,
    keep_alive  boolean      NOT NULL DEFAULT false,
    affix_tab   boolean      NOT NULL DEFAULT false,
    status      smallint     NOT NULL DEFAULT 1,
    built_in    boolean      NOT NULL DEFAULT false,
    created_at  timestamptz  NOT NULL DEFAULT now(),
    updated_at  timestamptz  NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);
CREATE UNIQUE INDEX ux_{{prefix}}menus_name ON {{prefix}}menus (name) WHERE deleted_at IS NULL;
CREATE INDEX ix_{{prefix}}menus_parent_id ON {{prefix}}menus (parent_id);
CREATE INDEX ix_{{prefix}}menus_deleted_at ON {{prefix}}menus (deleted_at);

CREATE TABLE {{prefix}}user_roles (
    user_id    bigint      NOT NULL REFERENCES {{prefix}}users (id) ON DELETE CASCADE,
    role_id    bigint      NOT NULL REFERENCES {{prefix}}roles (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX ix_{{prefix}}user_roles_role_id ON {{prefix}}user_roles (role_id);

CREATE TABLE {{prefix}}role_menus (
    role_id    bigint      NOT NULL REFERENCES {{prefix}}roles (id) ON DELETE CASCADE,
    menu_id    bigint      NOT NULL REFERENCES {{prefix}}menus (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (role_id, menu_id)
);
CREATE INDEX ix_{{prefix}}role_menus_menu_id ON {{prefix}}role_menus (menu_id);
```

要点：

- `permission` 上没有唯一索引（§4.4），也没有单独的权限表。
- `built_in` 标记"由代码维护"的记录：seeder 的结构覆盖只作用于它，运营也改不动它的结构性字段（§9）。内置判定读字段，不再硬编码角色 code 列表；`super_admin` 的短路判定仍按 `code`（它必须能用，不依赖授权数据）。
- 外键只用于硬删清理；软删时授权行不删，由查询过滤（§5），恢复角色/菜单即恢复授权。
- 索引只覆盖实际查询：`roles.status`（鉴权 join）、`user_roles.role_id`（按角色删/数人）、`role_menus.menu_id`（删菜单清授权、按菜单反查）。
- `description`、`sort`、`visible`、`keep_alive`、`affix_tab` 是展示/运营字段，不参与鉴权。

## 7. 基线数据

### 7.1 角色

初始化只创建一个角色，而且它是一个**不可见角色**：

| code | name | built_in | 说明 |
| --- | --- | --- | --- |
| `super_admin` | 超级管理员 | 是 | 引导账号专有身份；按 code 短路，不写授权行；不可删除、不可停用、不可授予其他账号 |

`super_admin` 不出现在 `GET /roles`、角色下拉和角色管理页里，它是引导账号的身份而不是可运营的角色。系统初始化后只有一个账号持有它（bootstrap 创建的 `admin`），并且**始终只有一个**：任何账号把它授给别的账号都会被拒绝（§9.1）。

除此之外不预置任何角色。`admin`、`readonly` 这类"示例档位"不种子化——预置角色容易被当成约定俗成去改，权限边界反而变得不可控。运营需要几档权限，就由超管登录后按岗位自建，最省事的入口是 §8 的"复制角色"。

### 7.2 菜单与权限码

```text
Dashboard             catalog  /dashboard
  Workbench           menu     /dashboard/workbench        component=/dashboard/index
System                catalog  /system
  SystemUser          menu     /system/user                system:user:list   component=/system/user/index
    SystemUserCreate  button                               system:user:create
    SystemUserUpdate  button                               system:user:update
    SystemUserDelete  button                               system:user:delete
    SystemUserExport  button                               system:user:export
    SystemUserResetPassword button                           system:user:reset-password
  SystemRole          menu     /system/role                system:role:list   component=/system/role/index
    SystemRoleCreate  button                               system:role:create
    SystemRoleUpdate  button                               system:role:update
    SystemRoleDelete  button                               system:role:delete
    SystemRoleAssign  button                               system:role:assign
    SystemRoleCopy    button                               system:role:copy
  SystemMenu          menu     /system/menu                system:menu:list   component=/system/menu/index
    SystemMenuUpdate  button                               system:menu:update
  SystemLoginLog      menu     /system/log/login           system:log:list    component=/system/log/login/index
    SystemLoginLogExport button                            system:log:export
  SystemOperationLog  menu     /system/log/operation       system:log:list    component=/system/log/operation/index
    SystemOperationLogExport button                        system:log:export
```

共 2 个目录、6 个页面、13 个按钮；16 个不同的权限码。菜单结构由代码维护，后台只在菜单管理页调整标题、排序与显隐（§9.5）。

### 7.3 初始授权

初始化**不写任何 `role_menus` 行**。所有授权都发生在超管建出角色之后，通过"分配权限"抽屉产生；`super_admin` 自身不需要授权行（§5 短路）。

第一批权限通常这样产生：先建一个接近"管理员"的角色，把页面与按钮按岗位勾好；再建只读角色或按模块收窄的角色。授权是可运营数据，不是部署数据，所以不进 seeder。

### 7.4 seeder 规则

两个 seeder，注册进 `internal/seeders`，部署时按固定顺序执行：`roles` → `menus`。每个 seeder 一个事务，与 `seed_runs` 记账同事务；重复执行不产生重复数据。

- **自然键**：角色用 `code`，菜单用 `name`。不写死 ID，授权行通过查询把 code/name 解析成 ID。跨环境自增序列不同，固定 ID 只在一次性迁移里成立。
- **半托管 upsert**：`built_in = true` 的记录，结构字段（`parent_id/type/name/path/component/redirect/link/permission/status`）以代码为准，每次部署覆盖；展示字段中只有 `title/sort/visible` 允许后台调整，`icon/keep_alive/affix_tab` 没有运行期入口；展示字段只在插入时给默认值，已存在则不动，运营改过的标题和开关不会被部署改回。运营自建（`built_in = false`）的记录结构同样冻结，只保留展示调整（§9.6）。
- **下线内置菜单**：从基线移除的内置 `name`（当前 `SystemMenuCreate`、`SystemMenuDelete`）由 seeder 按 `name + built_in = true` 幂等软删；旧环境的授权行保留但立即失效，不做物理删除。
- **不种授权**：没有 `grants` seeder。授权是运营数据，部署不能替运营决定"谁该有什么"，也不能把运营收回的权限悄悄补回去。
- **软删检测**：按自然键查找必须包含 `deleted_at IS NOT NULL` 的行；命中软删的内置记录直接报错并给出恢复/改名提示，不能静默新建，否则会出现两个同名节点（一个活的、一个被删的）。
- **执行顺序**：`roles` 建角色，`menus` 建树（菜单有自己的 parent 依赖）。`seed_runs` 记录执行历史，不是版本号，也不控制"是否执行"。

## 8. 授权界面契约

后台的"分配权限"抽屉必须满足：

- **父子不联动**：勾页面不自动勾按钮，勾按钮不自动勾兄弟。`NTree` 不能开 `cascade`（当前 `frontend/apps/web/src/views/system/role/index.vue:446` 开了，这是"纯浏览角色"在界面上勾不出来的直接原因）；需要精确控制时再开 `check-strictly`，保存前统一补祖先。
- **勾按钮自动补父节点**：只补祖先（用于路由可达），不补后代；保存时提交选中集合本身。后端 `PUT /roles/:id/menus` 也会补祖先，界面补一次只是为了让回显与提交保持一致，不能反过来依赖界面。
- **批量操作**：每个页面节点旁提供"全选本页动作""清空本页动作"两个快捷操作，避免 13 个按钮逐个点。
- **显示权限码**：每个节点展示 `permission`，运营能对着后端文档核对。
- **一次取数**：授权抽屉只调 `GET /roles/:id/menus`，同时拿到菜单树与已选项；不要再去借 `/menus/tree`，否则"分配权限"会隐含"菜单列表"权限。
- **复制角色**：以现有角色为模板创建新角色，避免"每模块 × 每动作组合"手勾一遍。独立授权码 `system:role:copy`；`POST /roles/:id/copy` 在一个事务里创建角色并复制源角色的菜单授权，不需要 `system:role:create` 或 `system:role:assign`。复制同样受提权约束：调用者不持有的权限码不能通过复制间接获得，`super_admin` 禁止复制。
- **超管不可见、不可分配**：`super_admin` 不出现在角色列表和用户角色下拉里，因此没有"给超管配权限"或"把超管授给别人"的入口；`GET /roles/:id/menus` 对超管只读返回全量、`PUT` 拒绝，作为接口层兜底。
- **菜单页只调展示**：菜单管理页不提供新增、删除、改码、启停，只允许调整 `title/sort/visible`；结构字段由代码维护，页面用文案说明。内置角色不可删、`code` 不可改（当前内置角色只有不可见的 `super_admin`，规则保留为防御）。

前端 `v-access` / 按钮显隐只是体验，后端权限才是边界。

## 9. 不变量

实现与测试都要覆盖：

1. **唯一超管账号**：`super_admin` 角色只属于 bootstrap 创建的账号。任何账号（包括超管自己）都不能把 `super_admin` 授予其他账号，系统中始终至多一个超管账号；角色列表与角色下拉也不出现它。
2. 不能删除或停用自己。
3. 不能删除、停用或降级最后一个启用的 `super_admin`。
4. 仍有用户绑定的角色不可删除（软删同理，先解绑）。
5. **菜单结构不可运行时修改**：`type/name/parent_id/path/component/redirect/icon/link/permission/status` 只由代码与 seeder 维护；`PUT /menus/:id` 只接收 `title/sort/visible`，其余字段不读不写。内置菜单不可删除。
6. **菜单无运行时增删**：不提供新增/删除接口；下线内置菜单由 seeder 软删，旧授权行保留但立即失效，不做物理删除。
7. **提权约束**：非超管在分配角色或修改角色授权时，授出的权限码必须是自己已拥有的，不能授出自己没有的能力（否则一个"能管角色"的账号可以先建一个"菜单写入"角色再授给自己；菜单结构已无运行时写入入口，本条继续约束角色授权）。
8. **授权集合对祖先封闭**：`role_menus` 永远只包含完整的子树。授予按钮时，其所属页面与目录由服务端自动补齐（补出来的祖先也计入第 7 条提权校验）。接口不假设调用方会传闭合集合。
9. 授权接口：`super_admin` 的 `GET /roles/:id/menus` 只读返回全量 ID，`PUT` 拒绝并给出明确提示。
10. **重置密码不能越过自己的权限**：持有 `system:user:reset-password` 的非超管重置他人密码时，目标账号的潜在权限（角色已绑定、含停用角色与停用菜单上的码，排除已软删的行）必须全部是操作者已有的权限；目标持有 `super_admin` 时只有超管本人可以操作。`PUT /users/:id/password` 在写库前校验，拒绝返回 403 并列出缺的码。重置自己仍然要求旧密码，不走本接口。
11. **菜单写入不参与授权**：菜单接口的任何字段都不能改变某个角色或用户的有效权限码；权限码集合只由 `role_menus` 与菜单基线决定。
12. **凭据版本与会话绑定**：`users.auth_version` 在密码变更（修改、重置、登录时的透明 rehash）与账号状态切换（停用、恢复启用）的同一条 UPDATE 中递增；会话记录创建时的版本，受保护接口与刷新都要求会话版本与数据库一致，不一致返回 `401` 并要求重新登录。登录的透明 rehash 使用 `WHERE id = ? AND password_hash = ?` 的条件更新，0 行即放弃本次登录并提示重试。目的：避免"登录已完成验密、但尚未写入会话"的并发窗口把旧密码重新写回，或留下由旧密码建立的可用会话。

## 10. 接口契约

| 接口 | 行为 |
| --- | --- |
| `GET /auth/codes` | 当前用户权限码数组，去重；超管返回全量 |
| `GET /auth/menus` | 当前用户路由树，不含 `button`；超管返回全量 |
| `GET /roles` | 角色分页列表，**不含 `super_admin`** |
| `GET /roles/options` | 可分配角色下拉，**不含 `super_admin`** |
| `GET /roles/:id/menus` | `{"menus": 全量菜单树（含 button）, "checkedKeys": 已授权 ID 数组}`；超管 `checkedKeys` 返回全量（只读） |
| `PUT /roles/:id/menus` | 覆盖式授权，服务端补齐祖先；超管拒绝 |
| `GET /menus/tree` | 全量菜单树（含 `button`），供菜单管理页只读展示 |
| `PUT /menus/:id` | 只更新 `title/sort/visible`；请求中的 `type/permission/status` 等结构字段被忽略，无法借此改变权限码 |
| 业务接口 | 每个接口显式挂码；未挂码不放行 |

`401` 表示会话失效（需要重新登录），`403` 表示有登录但缺权限（提示"无权限"），两者不可混用。

## 11. 性能与缓存

v1 每个受保护请求 2 条 SQL（角色、权限码），`Principal` 在请求内复用，不缓存、不把权限写进 token。理由：变更即时生效，不需要"改完授权去踢会话"；当前规模下两条走索引的查询足够。

**重开条件**（写进基线，免得将来无据可依）：鉴权 SQL 的 p95 超过 5ms，或 API 常态 QPS 超过 200 时，引入权限版本号：`role/role_menus/menu` 写入时 `INCR perms:version`，缓存 key 为 `perms:{userID}:{version}`，读缓存前先取版本号。版本号**不能**放进 JWT，否则又变成"等 token 过期"。

否决：登录时把权限快照进 Redis 且不失效（撤销权限要手动踢人，一定会忘）；权限嵌进 JWT（有效期内撤不掉）。

## 12. 非目标与扩展点

- 本期不做：数据权限（全部/本部门/本人/自定义）、字段级权限、多租户、运行期职责分离（互斥角色）、审批流、用户级授权覆盖。
- 不预留 `data_scope` 之类空字段：没有查询层注入就是死字段。将来需要时新增 `role_data_scopes`，在 repository 查询构造处统一注入。
- 若将来引入 casbin/ABAC，替换 `RequirePermission` 的实现，不与本模型并存两套判定。
- 角色继承按 §3.2 的处理方式重开 ADR，不在本期预埋 `parent_id`。

## 13. 落地清单

按顺序执行，每步可独立验收：

1. **迁移**：新增 `backend/database/0003_rbac.sql`（§6）。空库与已有库各跑一次，`migrate check` 通过；不修改已发布的 `0001`/`0002`。
2. **模型**：`model/role.go`、`model/menu.go` 增加 `BuiltIn` 字段；`IsBuiltIn` 改为读字段；`model/consts.go` 增加 `PermUserExport`、`PermLogExport`。
3. **鉴权查询**（缺一不可，否则 §5 不成立）：
   - `repository/user.go:176-190` `RolesOfUser` 增加 `r.status = 1`；
   - `repository/user.go:265-282` `PermissionCodes` join `roles` 并过滤 `status/deleted_at`；
   - `repository/menu.go:29-45` `ListForUser` 同样过滤角色状态。
4. **超管只读**：`handler/role.go:119-132` 对超管返回全量菜单 ID。
5. **菜单入口收窄**：菜单只提供 `GET /menus/tree` 与 `PUT /menus/:id`（仅 `title/sort/visible`）；删除创建/删除接口与 `system:menu:create`/`system:menu:delete` 两个码，结构由 seeder 维护（§9.5）。
6. **角色保护**：`service/role.go` 的保护改读 `built_in` 字段；`service/user.go:142,188` 与 `service/role.go` 的授权入口按 §9 增加调用者判定（拒绝授出调用者没有的码、拒绝把 `super_admin` 授予任何其他账号）；`repository/role.go` 的列表与下拉排除 `super_admin`。
7. **seeders**：`internal/seeders` 实现 `roles`/`menus` 并注册（§7.4），不实现 `grants`，补幂等测试（连跑两次）与软删报错测试。
8. **前端**：`views/system/role/index.vue` 去掉 `cascade`、加"全选/清空本页动作"、节点显示权限码、角色复制；`views/system/menu/index.vue` 只保留展示调整（标题/排序/显隐），不提供新增/删除/改码/启停。
9. **文档**：`docs/architecture.md` §3 表清单与 §5、`docs/api.md` 的权限码与角色接口说明、`docs/backend/migrate.md` 的 Stage 5 指向同步更新。
10. **BE-01 回归**：`PUT /menus/:id` 携带 `permission/status/type` 不生效；低权账号改完标题/排序/显隐后 `/auth/codes` 保持不变；`POST /menus`、`DELETE /menus/:id` 返回 404/405。

验收用例：

- 空库初始化：`roles` 只有 1 行内置的 `super_admin`，`role_menus` 为 0 行，`user_roles` 只有引导账号那 1 行；`GET /roles` 返回空列表。
- 超管自建"只读"角色并授予某账号后：该账号能进全部页面、能看到列表；调用户新增/删除接口 403；导出按钮不可见。
- 超管自建"可增可改不可删"角色：授 `list/create/update` 后，删除按钮不显示、`DELETE /users/:id` 403。
- 授 `system:role:list` + `system:role:copy` 的角色：复制入口可见，`POST /roles/:id/copy` 成功且副本的菜单授权与源角色一致；副本不能携带调用者自己没有的权限码（403）。
- 停用某个自定义角色后，其用户 `/auth/codes`、`/auth/menus` 立即变空（不重新登录）。
- 软删菜单后，其码与路由一起消失；恢复后一起回来。
- 连跑两次 `migrate` + `seed`：数据不重复，`seed_runs` 各一条，`role_menus` 仍为 0 行（种子不写授权）。
- 给任何账号（包括超管给自己）传 `roleIds: [super_admin]` → 403；`GET /roles` 与 `GET /roles/options` 不返回 `super_admin`。
- 一个能管角色的非超管账号，建一个带 `system:menu:update` 的角色并授权（自己并无该码）→ 403。
- 普通管理员（持有 `system:user:reset-password`）重置超管密码 → 403，超管密码与会话均不受影响；重置潜在权限更高（含停用角色/菜单、不含软删）的账号 → 403 并列出缺码；重置同级或更低权限账号 → 204；超管重置自己 → 204。
- `POST /menus`、`DELETE /menus/:id` → 404/405；`PUT /menus/:id` 只改 `title/sort/visible`，带 `permission/status/type` 不生效，`/auth/codes` 不变。
- 旧环境存在 `SystemMenuCreate`/`SystemMenuDelete` 时，重跑 `seed` 后两行被软删，`/auth/codes` 中对应码消失。
- 登录闭环：`login → profile → codes → menus → refresh → logout → 改密`。
- 并发登录回归（BE-03）：登录完成验密后、写会话前密码被重置 → 透明 rehash 的条件更新影响 0 行，本次登录放弃、新密码保持有效；改密、重置、停用/恢复启用后 `auth_version` 递增，旧版本会话在鉴权与刷新时返回 `401`。

## 14. 遗留

- [x] `roleIds` 的提权拦截已落到 service 层：`service.Actor` 由 handler 构造后传入，`service/user.go` 不再需要回调 handler（`service/actor.go`）。
- [x] 菜单管理页只保留展示调整（标题/排序/显隐）；结构字段、权限码与启停由代码维护，运行时不可新增/删除/改码（BE-01）。
- [x] 授权集合对祖先封闭（`service/role.go` 的 `expandAncestors`），`GET /roles/:id/menus` 一次返回菜单树与已选项，授权抽屉不再依赖 `system:menu:list`。
- [ ] 服务端导出尚未实现；实现时复用 `export` 码，不新增码。
- [ ] 内置角色只剩 `super_admin`，它永久禁止停用；自定义角色可停用，停用后其授权立即不再生效（§5.2），界面在停用时提示"该角色下账号的权限将立即失效"。
- [ ] `system:log:list` 共享码在授权树上会让"只授登录日志"与"只授操作日志"看起来等价；若运营确实需要分开控制，改为两个码需新增 ADR 并同步 §4.4。

如果只看一行：RBAC0 + 菜单树承载权限点，页面给 `list`、按钮给动作码、导出独立成码，超管按 code 短路，权限变更即时生效，基线由两个幂等 seeder（roles、menus）维护且不种授权。
