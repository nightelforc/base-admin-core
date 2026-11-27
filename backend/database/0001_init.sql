-- 0001_init.sql — 基座 schema：账号与审计日志。
--
-- 权限模型（角色、菜单、授权）还没有定稿，因此这里不建 RBAC 表；等模型定稿后
-- 以新的迁移加入，避免把临时设计固化进第一个文件。
--
-- Every identifier is templated with {{prefix}} (DB_TABLE_PREFIX) so several
-- deployments can live in one PostgreSQL schema. The placeholder is replaced by
-- the migration runner before the script is executed; do not write table names
-- without it.

CREATE TABLE IF NOT EXISTS {{prefix}}users (
    id            bigserial    PRIMARY KEY,
    username      varchar(64)  NOT NULL,
    password_hash varchar(255) NOT NULL,
    nickname      varchar(64)  NOT NULL DEFAULT '',
    email         varchar(128) NOT NULL DEFAULT '',
    phone         varchar(32)  NOT NULL DEFAULT '',
    avatar        varchar(512) NOT NULL DEFAULT '',
    remark        varchar(255) NOT NULL DEFAULT '',
    status        smallint     NOT NULL DEFAULT 1,
    last_login_at timestamptz,
    last_login_ip varchar(45)  NOT NULL DEFAULT '',
    created_at    timestamptz  NOT NULL DEFAULT now(),
    updated_at    timestamptz  NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);

COMMENT ON TABLE {{prefix}}users IS 'administrator accounts';
COMMENT ON COLUMN {{prefix}}users.status IS '1 enabled, 0 disabled';
COMMENT ON COLUMN {{prefix}}users.deleted_at IS 'soft delete timestamp';

CREATE UNIQUE INDEX IF NOT EXISTS ux_{{prefix}}users_username
    ON {{prefix}}users (username) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_{{prefix}}users_deleted_at ON {{prefix}}users (deleted_at);
CREATE INDEX IF NOT EXISTS ix_{{prefix}}users_status ON {{prefix}}users (status);

CREATE TABLE IF NOT EXISTS {{prefix}}login_logs (
    id         bigserial    PRIMARY KEY,
    user_id    bigint       NOT NULL DEFAULT 0,
    username   varchar(64)  NOT NULL DEFAULT '',
    ip         varchar(45)  NOT NULL DEFAULT '',
    user_agent varchar(512) NOT NULL DEFAULT '',
    success    boolean      NOT NULL DEFAULT false,
    message    varchar(255) NOT NULL DEFAULT '',
    created_at timestamptz  NOT NULL DEFAULT now()
);

COMMENT ON TABLE {{prefix}}login_logs IS 'authentication attempts audit trail';

CREATE INDEX IF NOT EXISTS ix_{{prefix}}login_logs_created_at ON {{prefix}}login_logs (created_at DESC);
CREATE INDEX IF NOT EXISTS ix_{{prefix}}login_logs_username ON {{prefix}}login_logs (username);

CREATE TABLE IF NOT EXISTS {{prefix}}operation_logs (
    id           bigserial    PRIMARY KEY,
    user_id      bigint       NOT NULL DEFAULT 0,
    username     varchar(64)  NOT NULL DEFAULT '',
    method       varchar(16)  NOT NULL DEFAULT '',
    path         varchar(255) NOT NULL DEFAULT '',
    ip           varchar(45)  NOT NULL DEFAULT '',
    user_agent   varchar(512) NOT NULL DEFAULT '',
    status_code  integer      NOT NULL DEFAULT 0,
    latency_ms   bigint       NOT NULL DEFAULT 0,
    request_body varchar(4096) NOT NULL DEFAULT '',
    created_at   timestamptz  NOT NULL DEFAULT now()
);

COMMENT ON TABLE {{prefix}}operation_logs IS 'mutating API calls audit trail';

CREATE INDEX IF NOT EXISTS ix_{{prefix}}operation_logs_created_at ON {{prefix}}operation_logs (created_at DESC);
CREATE INDEX IF NOT EXISTS ix_{{prefix}}operation_logs_user_id ON {{prefix}}operation_logs (user_id);
