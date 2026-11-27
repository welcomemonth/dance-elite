-- 0023: 抽签 H5 微信分享配置。
--
-- 每场抽签可单独配置分享卡片的描述与缩略图；为空时前端使用默认文案与
-- 站内 /lottery.jpg。图片支持 http(s) 绝对地址或以 / 开头的站内路径。
ALTER TABLE lottery_sessions ADD COLUMN share_desc TEXT;
ALTER TABLE lottery_sessions ADD COLUMN share_image TEXT;
