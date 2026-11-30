-- 0002_seed_runs.sql — 种子执行记账。
--
-- 迁移记账表由 pkg/migrate 管理；这张表记录每个 seeder 最近一次成功执行的时间
-- 与耗时，供 `migrate status` 展示。种子数据本身不放在迁移里：它们需要随代码
-- 演进、每次部署重跑，而迁移文件一旦发布就不可变。

CREATE TABLE IF NOT EXISTS {{prefix}}seed_runs (
    name        text        PRIMARY KEY,        -- seeder 名称
    applied_at  timestamptz NOT NULL DEFAULT now(), -- 最近一次成功执行时间
    duration_ms integer     NOT NULL            -- 最近一次执行耗时（毫秒）
);

COMMENT ON TABLE {{prefix}}seed_runs IS '每个数据 seeder 最近一次成功执行';
COMMENT ON COLUMN {{prefix}}seed_runs.name IS 'seeder 名称，对应 seed.Seeder.Name';
COMMENT ON COLUMN {{prefix}}seed_runs.applied_at IS '最近一次成功执行时间';
COMMENT ON COLUMN {{prefix}}seed_runs.duration_ms IS '最近一次执行耗时（毫秒）';
