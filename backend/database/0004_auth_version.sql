-- 0004_auth_version.sql —— 凭据版本号：密码变更或账号停用时递增。
--
-- 用途见 docs/adr/0001-rbac-permission-model.md §9.10：
--   * 登录成功后把版本号写进 Redis 会话，鉴权与刷新时与数据库比对；
--   * 重置密码、修改密码、停用/恢复启用都在同一条 UPDATE 里递增；
--   * 旧版本会话因此立即失效，并发登录也无法把旧密码的登录态“补写”回来
--     （BE-03：并发登录恢复旧密码 / 留下旧密码创建的会话）。
--
-- 存量账号默认 0，升级前写入的 Redis 会话缺省也解析为 0，因此上线后不会
-- 强制全体用户重新登录；第一次改密或停用才会让该账号的旧会话失效。
ALTER TABLE {{prefix}}users ADD COLUMN IF NOT EXISTS auth_version bigint NOT NULL DEFAULT 0;

COMMENT ON COLUMN {{prefix}}users.auth_version IS '凭据版本号：密码变更或账号停用时递增，用于判定会话是否仍然有效';
