-- 0001_init.sql — 基座 schema：账号与审计日志。
--
-- 权限模型（角色、菜单、授权）在 0003 中引入；这里只建账号与审计两类表。
--
-- 所有标识符都用 {{prefix}}（DB_TABLE_PREFIX）模板化，由迁移执行器在运行前
-- 替换；不要写不带前缀的表名。

CREATE TABLE IF NOT EXISTS {{prefix}}users (
    id            bigserial    PRIMARY KEY,          -- 主键
    username      varchar(64)  NOT NULL,             -- 登录账号，软删后唯一性释放
    password_hash varchar(255) NOT NULL,             -- bcrypt 哈希，不存明文
    nickname      varchar(64)  NOT NULL DEFAULT '',  -- 显示名称
    email         varchar(128) NOT NULL DEFAULT '',  -- 邮箱
    phone         varchar(32)  NOT NULL DEFAULT '',  -- 手机号
    avatar        varchar(512) NOT NULL DEFAULT '',  -- 头像 URL
    remark        varchar(255) NOT NULL DEFAULT '',  -- 备注
    status        smallint     NOT NULL DEFAULT 1,   -- 状态：1 启用、0 停用
    last_login_at timestamptz,                       -- 最近一次登录成功时间
    last_login_ip varchar(45)  NOT NULL DEFAULT '',  -- 最近一次登录 IP，兼容 IPv6
    created_at    timestamptz  NOT NULL DEFAULT now(), -- 创建时间
    updated_at    timestamptz  NOT NULL DEFAULT now(), -- 更新时间
    deleted_at    timestamptz                        -- 软删时间，非空即已删除
);

COMMENT ON TABLE {{prefix}}users IS '管理员账号';
COMMENT ON COLUMN {{prefix}}users.id IS '主键';
COMMENT ON COLUMN {{prefix}}users.username IS '登录账号，软删后唯一性释放';
COMMENT ON COLUMN {{prefix}}users.password_hash IS 'bcrypt 哈希，不存明文';
COMMENT ON COLUMN {{prefix}}users.nickname IS '显示名称';
COMMENT ON COLUMN {{prefix}}users.email IS '邮箱';
COMMENT ON COLUMN {{prefix}}users.phone IS '手机号';
COMMENT ON COLUMN {{prefix}}users.avatar IS '头像 URL';
COMMENT ON COLUMN {{prefix}}users.remark IS '备注';
COMMENT ON COLUMN {{prefix}}users.status IS '状态：1 启用、0 停用';
COMMENT ON COLUMN {{prefix}}users.last_login_at IS '最近一次登录成功时间';
COMMENT ON COLUMN {{prefix}}users.last_login_ip IS '最近一次登录 IP，兼容 IPv6';
COMMENT ON COLUMN {{prefix}}users.created_at IS '创建时间';
COMMENT ON COLUMN {{prefix}}users.updated_at IS '更新时间';
COMMENT ON COLUMN {{prefix}}users.deleted_at IS '软删时间，非空即已删除';

CREATE UNIQUE INDEX IF NOT EXISTS ux_{{prefix}}users_username
    ON {{prefix}}users (username) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS ix_{{prefix}}users_deleted_at ON {{prefix}}users (deleted_at);
CREATE INDEX IF NOT EXISTS ix_{{prefix}}users_status ON {{prefix}}users (status);

CREATE TABLE IF NOT EXISTS {{prefix}}login_logs (
    id         bigserial    PRIMARY KEY,          -- 主键
    user_id    bigint       NOT NULL DEFAULT 0,   -- 用户 ID，0 表示账号不存在
    username   varchar(64)  NOT NULL DEFAULT '',  -- 尝试登录的账号名快照
    ip         varchar(45)  NOT NULL DEFAULT '',  -- 来源 IP
    user_agent varchar(512) NOT NULL DEFAULT '',  -- 客户端 User-Agent
    success    boolean      NOT NULL DEFAULT false, -- 是否登录成功
    message    varchar(255) NOT NULL DEFAULT '',  -- 失败原因或补充信息
    created_at timestamptz  NOT NULL DEFAULT now() -- 发生时间
);

COMMENT ON TABLE {{prefix}}login_logs IS '登录尝试审计';
COMMENT ON COLUMN {{prefix}}login_logs.id IS '主键';
COMMENT ON COLUMN {{prefix}}login_logs.user_id IS '用户 ID，0 表示账号不存在';
COMMENT ON COLUMN {{prefix}}login_logs.username IS '尝试登录的账号名快照';
COMMENT ON COLUMN {{prefix}}login_logs.ip IS '来源 IP';
COMMENT ON COLUMN {{prefix}}login_logs.user_agent IS '客户端 User-Agent';
COMMENT ON COLUMN {{prefix}}login_logs.success IS '是否登录成功';
COMMENT ON COLUMN {{prefix}}login_logs.message IS '失败原因或补充信息';
COMMENT ON COLUMN {{prefix}}login_logs.created_at IS '发生时间';

CREATE INDEX IF NOT EXISTS ix_{{prefix}}login_logs_created_at ON {{prefix}}login_logs (created_at DESC);
CREATE INDEX IF NOT EXISTS ix_{{prefix}}login_logs_username ON {{prefix}}login_logs (username);

CREATE TABLE IF NOT EXISTS {{prefix}}operation_logs (
    id           bigserial    PRIMARY KEY,          -- 主键
    user_id      bigint       NOT NULL DEFAULT 0,   -- 操作者 ID
    username     varchar(64)  NOT NULL DEFAULT '',  -- 操作者账号名快照
    method       varchar(16)  NOT NULL DEFAULT '',  -- HTTP 方法
    path         varchar(255) NOT NULL DEFAULT '',  -- 请求路径
    ip           varchar(45)  NOT NULL DEFAULT '',  -- 来源 IP
    user_agent   varchar(512) NOT NULL DEFAULT '',  -- 客户端 User-Agent
    status_code  integer      NOT NULL DEFAULT 0,   -- 响应状态码
    latency_ms   bigint       NOT NULL DEFAULT 0,   -- 耗时（毫秒）
    request_body varchar(4096) NOT NULL DEFAULT '', -- 请求体，超长截断
    created_at   timestamptz  NOT NULL DEFAULT now() -- 发生时间
);

COMMENT ON TABLE {{prefix}}operation_logs IS '写操作审计';
COMMENT ON COLUMN {{prefix}}operation_logs.id IS '主键';
COMMENT ON COLUMN {{prefix}}operation_logs.user_id IS '操作者 ID';
COMMENT ON COLUMN {{prefix}}operation_logs.username IS '操作者账号名快照';
COMMENT ON COLUMN {{prefix}}operation_logs.method IS 'HTTP 方法';
COMMENT ON COLUMN {{prefix}}operation_logs.path IS '请求路径';
COMMENT ON COLUMN {{prefix}}operation_logs.ip IS '来源 IP';
COMMENT ON COLUMN {{prefix}}operation_logs.user_agent IS '客户端 User-Agent';
COMMENT ON COLUMN {{prefix}}operation_logs.status_code IS '响应状态码';
COMMENT ON COLUMN {{prefix}}operation_logs.latency_ms IS '耗时（毫秒）';
COMMENT ON COLUMN {{prefix}}operation_logs.request_body IS '请求体，超长截断';
COMMENT ON COLUMN {{prefix}}operation_logs.created_at IS '发生时间';

CREATE INDEX IF NOT EXISTS ix_{{prefix}}operation_logs_created_at ON {{prefix}}operation_logs (created_at DESC);
CREATE INDEX IF NOT EXISTS ix_{{prefix}}operation_logs_user_id ON {{prefix}}operation_logs (user_id);
