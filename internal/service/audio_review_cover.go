package service

import (
	"context"
	"database/sql"
	"errors"
	"image"
	"io"
	"path"
	"strings"

	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/store"
)

// 音频核对批次封面图限制：png/jpg，≤2MB。
const (
	MaxAudioReviewCoverBytes        = 2 << 20
	MaxAudioReviewCoverRequestBytes = MaxAudioReviewCoverBytes + (1 << 20)
	maxAudioReviewCoverPixels       = 20_000_000

	actionAudioReviewSessionCover = "audio_review_session_cover"
)

// AudioReviewCoverFile 是一次批次封面图上传的文件内容。
type AudioReviewCoverFile struct {
	Filename string
	Size     int64
	Content  io.ReadSeeker
}

// UploadCover 上传批次封面图：校验 → 落盘 → 事务内写路径并记审计，
// 提交后清理被替换的旧封面。
func (s *AudioReviewSessionService) UploadCover(ctx context.Context, adminID, sessionID int64,
	file *AudioReviewCoverFile) (*model.AdminAudioReviewSession, error) {
	session, err := s.loadSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	ext, err := validateAudioReviewCover(file)
	if err != nil {
		return nil, err
	}
	if _, err := file.Content.Seek(0, io.SeekStart); err != nil {
		return nil, httpx.ErrInternal(err, "读取图片失败，请重试")
	}
	staged, err := s.files.StageAudioReviewCover(sessionID, ext, file.Content)
	if err != nil {
		return nil, httpx.ErrInternal(err, "保存封面图失败，请稍后重试")
	}
	defer s.files.Discard(staged)

	committed := false
	err = s.stores.WithTx(ctx, func(tx *sql.Tx) error {
		if err := s.files.Commit(staged); err != nil {
			return err
		}
		committed = true
		if err := s.stores.AudioReview.UpdateCoverImage(ctx, tx, sessionID, staged.RelPath); err != nil {
			return err
		}
		targetType := "audio_review_session"
		return adminLog(ctx, s.stores, tx, &adminID, actionAudioReviewSessionCover, &targetType, &sessionID,
			map[string]any{"cover_image": staged.RelPath})
	})
	if err != nil {
		if committed {
			_ = s.files.Remove(staged.RelPath)
		}
		if errors.Is(err, store.ErrNotFound) {
			return nil, httpx.ErrNotFound("音频核对批次不存在")
		}
		return nil, httpx.ErrInternal(err, "保存封面图失败，请稍后重试")
	}

	// 事务提交后再删除旧封面；失败不回滚（孤儿文件可由人工清理）。
	if session.CoverImagePath != "" && session.CoverImagePath != staged.RelPath {
		_ = s.files.Remove(session.CoverImagePath)
	}
	return s.sessionResponse(ctx, sessionID)
}

// validateAudioReviewCover 校验扩展名、大小与真实图片内容，返回规范扩展名。
func validateAudioReviewCover(f *AudioReviewCoverFile) (string, error) {
	if f == nil || f.Content == nil || f.Size <= 0 {
		return "", httpx.ErrBadRequest("请选择图片文件")
	}
	if f.Size > MaxAudioReviewCoverBytes {
		return "", httpx.ErrBadRequest("图片不能超过 2MB")
	}
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(f.Filename, "\\", "/")))
	var wantFormat, outExt string
	switch ext {
	case ".jpg", ".jpeg":
		wantFormat, outExt = "jpeg", "jpg"
	case ".png":
		wantFormat, outExt = "png", "png"
	default:
		return "", httpx.ErrBadRequest("图片仅支持 png/jpg 格式")
	}
	if _, err := f.Content.Seek(0, io.SeekStart); err != nil {
		return "", httpx.ErrInternal(err, "读取图片失败，请重试")
	}
	cfg, format, err := image.DecodeConfig(f.Content)
	if err != nil || format != wantFormat {
		return "", httpx.ErrBadRequest("图片文件格式不合法，请重新上传")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxAudioReviewCoverPixels {
		return "", httpx.ErrBadRequest("图片尺寸不合法，请重新上传")
	}
	if _, err := f.Content.Seek(0, io.SeekStart); err != nil {
		return "", httpx.ErrInternal(err, "读取图片失败，请重试")
	}
	if _, decoded, err := image.Decode(f.Content); err != nil || decoded != wantFormat {
		return "", httpx.ErrBadRequest("图片文件格式不合法，请重新上传")
	}
	return outExt, nil
}
