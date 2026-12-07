-- 0027: 增值服务（独立目录，不挂赛事）。
--
-- 增值服务是全站统一可售的附加项目（赛事摄影 / 舞台化妆 / 演出视频等），
-- 报价按每位展演选手计。后台维护目录，小程序读取 enabled = 1 的项目。
-- 购买时订单/报名单应保存名称与单价的快照，后续调价不影响历史订单。

CREATE TABLE add_on_services (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    price      INTEGER NOT NULL DEFAULT 0 CHECK (price >= 0),
    summary    TEXT NOT NULL DEFAULT '',
    detail     TEXT NOT NULL DEFAULT '',
    enabled    INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%S', 'now', 'localtime') || '+08:00'),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%S', 'now', 'localtime') || '+08:00')
);

CREATE INDEX idx_add_on_services_enabled ON add_on_services(enabled);

CREATE TRIGGER trg_add_on_services_updated_at
AFTER UPDATE ON add_on_services
FOR EACH ROW
WHEN NEW.updated_at IS OLD.updated_at
BEGIN
    UPDATE add_on_services
    SET updated_at = strftime('%Y-%m-%dT%H:%M:%S', 'now', 'localtime') || '+08:00'
    WHERE id = NEW.id;
END;
