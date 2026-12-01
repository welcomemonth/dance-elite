-- 0025: 独立音频核对批次。
--
-- 用于「线下收集音频、不建赛事」的核对场景：一次批量上传 = 一个
-- audio_review_sessions，选手条目在 audio_review_items，免登录 H5 按
-- token 访问。与 events.audio_review_token（赛事报名动态读取）并存，
-- 互不影响。文件名按「组别-编号-姓名-节目名.mp3」解析后落库，原始
-- 文件名保留供 H5 展示与人工核对。

CREATE TABLE audio_review_sessions (
    id         INTEGER PRIMARY KEY,
    event_id   INTEGER REFERENCES events(id),
    title      TEXT NOT NULL,
    token      TEXT NOT NULL UNIQUE,
    created_by INTEGER REFERENCES admins(id),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%S', 'now', 'localtime') || '+08:00'),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%S', 'now', 'localtime') || '+08:00')
);

CREATE INDEX idx_audio_review_sessions_event ON audio_review_sessions(event_id);

CREATE TRIGGER trg_audio_review_sessions_updated_at
AFTER UPDATE ON audio_review_sessions
FOR EACH ROW
WHEN NEW.updated_at IS OLD.updated_at
BEGIN
    UPDATE audio_review_sessions
    SET updated_at = strftime('%Y-%m-%dT%H:%M:%S', 'now', 'localtime') || '+08:00'
    WHERE id = NEW.id;
END;

CREATE TABLE audio_review_items (
    id                INTEGER PRIMARY KEY,
    session_id        INTEGER NOT NULL REFERENCES audio_review_sessions(id) ON DELETE CASCADE,
    group_name        TEXT,
    entry_no          TEXT,
    player_name       TEXT,
    program_name      TEXT,
    original_filename TEXT NOT NULL,
    audio_path        TEXT NOT NULL,
    sort_order        INTEGER NOT NULL DEFAULT 0,
    created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%S', 'now', 'localtime') || '+08:00')
);

CREATE INDEX idx_audio_review_items_session ON audio_review_items(session_id, sort_order, id);
