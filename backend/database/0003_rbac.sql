-- 0003_rbac.sql — RBAC0：角色、菜单（含按钮权限点）、用户-角色、角色-菜单。
--
-- 模型见 docs/adr/0001-rbac-permission-model.md：
--   * 权限点挂在菜单上：页面给 `xxx:list`，按钮给动作码（§4）。
--   * permission 上没有唯一索引，也不建权限表：同一个码允许挂在多个节点（§4.4）。
--   * built_in 标记由代码（seeder）维护的记录，结构性字段的覆盖只作用于它（§7.4）。
--   * 外键只用于硬删清理；软删时由查询过滤，不在这里做清理（§5、§6）。
--
-- 所有标识符都用 {{prefix}}（DB_TABLE_PREFIX）模板化，由迁移执行器在运行前
-- 替换；不要写不带前缀的表名。

CREATE TABLE IF NOT EXISTS {{prefix}}roles (
    id          bigserial    PRIMARY KEY,          -- 主键
    code        varchar(64)  NOT NULL,             -- 角色标识，软删后唯一性释放
    name        varchar(64)  NOT NULL,             -- 角色名称
    description varchar(255) NOT NULL DEFAULT '',  -- 角色描述
    sort        integer      NOT NULL DEFAULT 0,   -- 排序值，越小越靠前
    status      smallint     NOT NULL DEFAULT 1,   -- 状态：1 启用、0 停用
    built_in    boolean      NOT NULL DEFAULT false, -- 是否内置，由 seeder 维护
    created_at  timestamptz  NOT NULL DEFAULT now(), -- 创建时间
    updated_at  timestamptz  NOT NULL DEFAULT now(), -- 更新时间
    deleted_at  timestamptz                        -- 软删时间，非空即已删除
);

COMMENT ON TABLE {{prefix}}roles IS 'RBAC 角色';
COMMENT ON COLUMN {{prefix}}roles.id IS '主键';
COMMENT ON COLUMN {{prefix}}roles.code IS '角色标识，软删后唯一性释放；super_admin 为引导账号保留，不出现在角色管理中';
COMMENT ON COLUMN {{prefix}}roles.name IS '角色名称';
COMMENT ON COLUMN {{prefix}}roles.description IS '角色描述';
COMMENT ON COLUMN {{prefix}}roles.sort IS '排序值，越小越靠前';
COMMENT ON COLUMN {{prefix}}roles.status IS '状态：1 启用、0 停用；内置角色不允许停用';
COMMENT ON COLUMN {{prefix}}roles.built_in IS '是否内置，由 seeder 维护；结构字段归代码所有';
COMMENT ON COLUMN {{prefix}}roles.created_at IS '创建时间';
COMMENT ON COLUMN {{prefix}}roles.updated_at IS '更新时间';
COMMENT ON COLUMN {{prefix}}roles.deleted_at IS '软删时间，非空即已删除';

CREATE UNIQUE INDEX IF NOT EXISTS ux_{{prefix}}roles_code
    ON {{prefix}}roles (code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_{{prefix}}roles_status ON {{prefix}}roles (status);
CREATE INDEX IF NOT EXISTS ix_{{prefix}}roles_deleted_at ON {{prefix}}roles (deleted_at);

CREATE TABLE IF NOT EXISTS {{prefix}}menus (
    id          bigserial    PRIMARY KEY,          -- 主键
    parent_id   bigint       NOT NULL DEFAULT 0,   -- 上级菜单 ID，0 表示根节点
    type        varchar(16)  NOT NULL DEFAULT 'menu', -- 节点类型：catalog/menu/button/embedded/link
    name        varchar(64)  NOT NULL,             -- 路由名，软删后唯一性释放
    title       varchar(64)  NOT NULL,             -- 显示标题
    path        varchar(255) NOT NULL DEFAULT '',  -- 路由路径，目录与页面以 / 开头
    component   varchar(255) NOT NULL DEFAULT '',  -- 前端组件路径，目录固定为 BasicLayout
    redirect    varchar(255) NOT NULL DEFAULT '',  -- 访问父节点时重定向到的子路由
    icon        varchar(64)  NOT NULL DEFAULT '',  -- 图标名，例如 lucide:users
    link        varchar(512) NOT NULL DEFAULT '',  -- 外链地址，仅 embedded/link 使用
    permission  varchar(128) NOT NULL DEFAULT '',  -- 权限码：页面用 xxx:list，按钮用动作码
    sort        integer      NOT NULL DEFAULT 0,   -- 排序值，越小越靠前
    visible     boolean      NOT NULL DEFAULT true,  -- 是否在侧边菜单显示
    keep_alive  boolean      NOT NULL DEFAULT false, -- 页面是否保活
    affix_tab   boolean      NOT NULL DEFAULT false, -- 是否固定在标签栏
    status      smallint     NOT NULL DEFAULT 1,   -- 状态：1 启用、0 停用
    built_in    boolean      NOT NULL DEFAULT false, -- 是否内置，由 seeder 维护
    created_at  timestamptz  NOT NULL DEFAULT now(), -- 创建时间
    updated_at  timestamptz  NOT NULL DEFAULT now(), -- 更新时间
    deleted_at  timestamptz                        -- 软删时间，非空即已删除
);

COMMENT ON TABLE {{prefix}}menus IS '导航树与权限点（catalog/menu/button/embedded/link）';
COMMENT ON COLUMN {{prefix}}menus.id IS '主键';
COMMENT ON COLUMN {{prefix}}menus.parent_id IS '上级菜单 ID，0 表示根节点';
COMMENT ON COLUMN {{prefix}}menus.type IS '节点类型：catalog 目录、menu 页面、button 按钮、embedded 内嵌、link 外链';
COMMENT ON COLUMN {{prefix}}menus.name IS '路由名，软删后唯一性释放';
COMMENT ON COLUMN {{prefix}}menus.title IS '显示标题';
COMMENT ON COLUMN {{prefix}}menus.path IS '路由路径；目录与页面以 / 开头';
COMMENT ON COLUMN {{prefix}}menus.component IS '前端组件路径；目录固定为 BasicLayout';
COMMENT ON COLUMN {{prefix}}menus.redirect IS '访问父节点时重定向到的子路由';
COMMENT ON COLUMN {{prefix}}menus.icon IS '图标名，例如 lucide:users';
COMMENT ON COLUMN {{prefix}}menus.link IS '外链地址，仅 embedded/link 使用';
COMMENT ON COLUMN {{prefix}}menus.permission IS '权限码：页面用 xxx:list，按钮用动作码；目录与外链为空';
COMMENT ON COLUMN {{prefix}}menus.sort IS '排序值，越小越靠前';
COMMENT ON COLUMN {{prefix}}menus.visible IS '是否在侧边菜单显示';
COMMENT ON COLUMN {{prefix}}menus.keep_alive IS '页面是否保活';
COMMENT ON COLUMN {{prefix}}menus.affix_tab IS '是否固定在标签栏';
COMMENT ON COLUMN {{prefix}}menus.status IS '状态：1 启用、0 停用';
COMMENT ON COLUMN {{prefix}}menus.built_in IS '是否内置，由 seeder 维护；结构字段归代码所有';
COMMENT ON COLUMN {{prefix}}menus.created_at IS '创建时间';
COMMENT ON COLUMN {{prefix}}menus.updated_at IS '更新时间';
COMMENT ON COLUMN {{prefix}}menus.deleted_at IS '软删时间，非空即已删除';

CREATE UNIQUE INDEX IF NOT EXISTS ux_{{prefix}}menus_name
    ON {{prefix}}menus (name) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_{{prefix}}menus_parent_id ON {{prefix}}menus (parent_id);
CREATE INDEX IF NOT EXISTS ix_{{prefix}}menus_deleted_at ON {{prefix}}menus (deleted_at);

CREATE TABLE IF NOT EXISTS {{prefix}}user_roles (
    user_id    bigint      NOT NULL REFERENCES {{prefix}}users (id) ON DELETE CASCADE, -- 用户 ID
    role_id    bigint      NOT NULL REFERENCES {{prefix}}roles (id) ON DELETE CASCADE, -- 角色 ID
    created_at timestamptz NOT NULL DEFAULT now(), -- 授权时间
    PRIMARY KEY (user_id, role_id)
);

COMMENT ON TABLE {{prefix}}user_roles IS '用户与角色的分配关系';
COMMENT ON COLUMN {{prefix}}user_roles.user_id IS '用户 ID，外键 users(id)，硬删级联';
COMMENT ON COLUMN {{prefix}}user_roles.role_id IS '角色 ID，外键 roles(id)，硬删级联';
COMMENT ON COLUMN {{prefix}}user_roles.created_at IS '授权时间';

CREATE INDEX IF NOT EXISTS ix_{{prefix}}user_roles_role_id ON {{prefix}}user_roles (role_id);

CREATE TABLE IF NOT EXISTS {{prefix}}role_menus (
    role_id    bigint      NOT NULL REFERENCES {{prefix}}roles (id) ON DELETE CASCADE, -- 角色 ID
    menu_id    bigint      NOT NULL REFERENCES {{prefix}}menus (id) ON DELETE CASCADE, -- 菜单 ID
    created_at timestamptz NOT NULL DEFAULT now(), -- 授权时间
    PRIMARY KEY (role_id, menu_id)
);

COMMENT ON TABLE {{prefix}}role_menus IS '角色与菜单的授权关系；按钮节点承载动作码';
COMMENT ON COLUMN {{prefix}}role_menus.role_id IS '角色 ID，外键 roles(id)，硬删级联';
COMMENT ON COLUMN {{prefix}}role_menus.menu_id IS '菜单 ID，外键 menus(id)，硬删级联；按钮节点承载动作码';
COMMENT ON COLUMN {{prefix}}role_menus.created_at IS '授权时间';

CREATE INDEX IF NOT EXISTS ix_{{prefix}}role_menus_menu_id ON {{prefix}}role_menus (menu_id);
