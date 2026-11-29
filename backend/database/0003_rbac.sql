-- 0003_rbac.sql — RBAC0：角色、菜单（含按钮权限点）、用户-角色、角色-菜单。
--
-- 模型见 docs/adr/0001-rbac-permission-model.md：
--   * 权限点挂在菜单上：页面给 `xxx:list`，按钮给动作码（§4）。
--   * permission 上没有唯一索引，也不建权限表：同一个码允许挂在多个节点（§4.4）。
--   * built_in 标记由代码（seeder）维护的记录，结构性字段的覆盖只作用于它（§7.4）。
--   * 外键只用于硬删清理；软删时由查询过滤，不在这里做清理（§5、§6）。
--
-- Every identifier is templated with {{prefix}} (DB_TABLE_PREFIX)。不要漏掉前缀。

CREATE TABLE IF NOT EXISTS {{prefix}}roles (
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

COMMENT ON TABLE {{prefix}}roles IS 'rbac roles';
COMMENT ON COLUMN {{prefix}}roles.code IS 'stable identifier, referenced by super_admin short-circuit';
COMMENT ON COLUMN {{prefix}}roles.built_in IS 'maintained by seeders; structural fields are code-owned';
COMMENT ON COLUMN {{prefix}}roles.status IS '1 enabled, 0 disabled';

CREATE UNIQUE INDEX IF NOT EXISTS ux_{{prefix}}roles_code
    ON {{prefix}}roles (code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_{{prefix}}roles_status ON {{prefix}}roles (status);
CREATE INDEX IF NOT EXISTS ix_{{prefix}}roles_deleted_at ON {{prefix}}roles (deleted_at);

CREATE TABLE IF NOT EXISTS {{prefix}}menus (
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

COMMENT ON TABLE {{prefix}}menus IS 'navigation tree and permission points (catalog/menu/button/embedded/link)';
COMMENT ON COLUMN {{prefix}}menus.parent_id IS '0 for root nodes';
COMMENT ON COLUMN {{prefix}}menus.type IS 'catalog, menu, button, embedded, link';
COMMENT ON COLUMN {{prefix}}menus.permission IS 'permission code; non-empty for list pages and action buttons';
COMMENT ON COLUMN {{prefix}}menus.built_in IS 'maintained by seeders; structural fields are code-owned';

CREATE UNIQUE INDEX IF NOT EXISTS ux_{{prefix}}menus_name
    ON {{prefix}}menus (name) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_{{prefix}}menus_parent_id ON {{prefix}}menus (parent_id);
CREATE INDEX IF NOT EXISTS ix_{{prefix}}menus_deleted_at ON {{prefix}}menus (deleted_at);

CREATE TABLE IF NOT EXISTS {{prefix}}user_roles (
    user_id    bigint      NOT NULL REFERENCES {{prefix}}users (id) ON DELETE CASCADE,
    role_id    bigint      NOT NULL REFERENCES {{prefix}}roles (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role_id)
);

COMMENT ON TABLE {{prefix}}user_roles IS 'user to role assignment';

CREATE INDEX IF NOT EXISTS ix_{{prefix}}user_roles_role_id ON {{prefix}}user_roles (role_id);

CREATE TABLE IF NOT EXISTS {{prefix}}role_menus (
    role_id    bigint      NOT NULL REFERENCES {{prefix}}roles (id) ON DELETE CASCADE,
    menu_id    bigint      NOT NULL REFERENCES {{prefix}}menus (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (role_id, menu_id)
);

COMMENT ON TABLE {{prefix}}role_menus IS 'role to menu grant; button nodes carry action codes';

CREATE INDEX IF NOT EXISTS ix_{{prefix}}role_menus_menu_id ON {{prefix}}role_menus (menu_id);
