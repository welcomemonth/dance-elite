-- 0022: 抽签微信昵称/头像（公众号网页授权 scope=snsapi_userinfo）。
--
-- 0021 用 snsapi_base 只拿到 openid/unionid；改为 snsapi_userinfo 后，
-- 授权回调可读取昵称与头像，便于后台直接识别操作抽签的微信。
-- 系统自动分配（auto_drawn=1）没有操作人，两列为 NULL。
ALTER TABLE lottery_players ADD COLUMN drawn_nickname TEXT;
ALTER TABLE lottery_players ADD COLUMN drawn_avatar_url TEXT;
