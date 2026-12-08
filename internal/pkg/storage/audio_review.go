package storage

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// audioReviewDirPrefix 是独立音频核对批次的相对目录前缀。
const audioReviewDirPrefix = relPrefix + "audio-review/"

// StageAudioReview 把音频写入临时文件，最终路径为
// uploads/audio-review/{session_id}/audio_{随机hex}.mp3。
// 调用方须在业务校验通过后调用 Commit 才会出现在最终目录。
func (s *Store) StageAudioReview(sessionID int64, ext string, src io.Reader) (*StagedFile, error) {
	if sessionID <= 0 {
		return nil, fmt.Errorf("invalid audio review session id %d", sessionID)
	}
	dir := fmt.Sprintf("%s%d", audioReviewDirPrefix, sessionID)
	return s.stage(dir, fmt.Sprintf("audio_%s.%s", randomHex(8), trimDot(ext)), src)
}

// StageAudioReviewCover 把批次封面图写入临时文件，最终路径为
// uploads/audio-review/{session_id}/cover_{随机hex}.{ext}。
func (s *Store) StageAudioReviewCover(sessionID int64, ext string, src io.Reader) (*StagedFile, error) {
	if sessionID <= 0 {
		return nil, fmt.Errorf("invalid audio review session id %d", sessionID)
	}
	dir := fmt.Sprintf("%s%d", audioReviewDirPrefix, sessionID)
	return s.stage(dir, fmt.Sprintf("cover_%s.%s", randomHex(8), trimDot(ext)), src)
}

// RemoveAudioReviewDir 删除某批次的音频目录，返回删除的文件数。
// 目录不存在视为成功（返回 0），保证删除批次幂等。
func (s *Store) RemoveAudioReviewDir(sessionID int64) (int, error) {
	if sessionID <= 0 {
		return 0, fmt.Errorf("invalid audio review session id %d", sessionID)
	}
	dir := s.abs(fmt.Sprintf("%s%d", audioReviewDirPrefix, sessionID))
	removed := 0
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !d.IsDir() {
			removed++
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return 0, fmt.Errorf("walk audio review dir %q: %w", dir, err)
	}
	if err := os.RemoveAll(dir); err != nil {
		return 0, fmt.Errorf("remove audio review dir %q: %w", dir, err)
	}
	return removed, nil
}
