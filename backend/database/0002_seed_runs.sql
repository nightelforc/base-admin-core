-- 0002_seed_runs.sql — bookkeeping for the data seeders.
--
-- 迁移记账表由 pkg/migrate 管理；这张表记录每个 seeder 最近一次成功执行的时间
-- 与耗时，供 `migrate status` 展示。种子数据本身不放在迁移里：它们需要随代码
-- 演进、每次部署重跑，而迁移文件一旦发布就不可变。

CREATE TABLE IF NOT EXISTS {{prefix}}seed_runs (
    name        text        PRIMARY KEY,
    applied_at  timestamptz NOT NULL DEFAULT now(),
    duration_ms integer     NOT NULL
);

COMMENT ON TABLE {{prefix}}seed_runs IS 'last successful run per data seeder';
COMMENT ON COLUMN {{prefix}}seed_runs.duration_ms IS 'wall-clock duration of the last run';
