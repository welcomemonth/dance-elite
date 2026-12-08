-- 0028: 音频核对批次自定义封面图。
--
-- H5 页面顶部默认使用内置 /cover.jpg；后台可为每个批次上传独立封面，
-- 存储相对路径形如 uploads/audio-review/{session_id}/cover_xxx.jpg，
-- 为空表示使用默认封面。批次删除时随目录一并清理。

ALTER TABLE audio_review_sessions ADD COLUMN cover_image_path TEXT;
