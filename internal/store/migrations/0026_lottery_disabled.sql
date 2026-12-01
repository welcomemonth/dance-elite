-- 0026: 抽签链接停用开关。
--
-- disabled = 1 时 H5 停止查询与抽签、定时任务跳过自动分配与短信；
-- 数据保留，可随时重新启用。默认 0 不影响已有抽签。
ALTER TABLE lottery_sessions ADD COLUMN disabled INTEGER NOT NULL DEFAULT 0;
