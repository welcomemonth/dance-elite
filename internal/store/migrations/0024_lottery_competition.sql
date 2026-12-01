-- 0024: 抽签 H5 展示的比赛时间与地点。
--
-- 仅「上传 Excel 且未关联赛事」的抽签需要后台手动填写（competition_time
-- 每行一个场次，competition_venue 为地点）；关联赛事的抽签由 H5 接口
-- 直接读取赛事 event_date / start_at / venue / city，不使用这两列。
ALTER TABLE lottery_sessions ADD COLUMN competition_time TEXT;
ALTER TABLE lottery_sessions ADD COLUMN competition_venue TEXT;
