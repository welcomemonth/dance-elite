package service

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"strings"

	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/store"
)

// UploadItem 上传一条音频：校验 mp3 → 解析文件名 → 落盘 → 写库并记审计。
func (s *AudioReviewSessionService) UploadItem(ctx context.Context, adminID, sessionID int64,
	file *MaterialFile) (*model.AdminAudioReviewItem, error) {
	if _, err := s.loadSession(ctx, sessionID); err != nil {
		return nil, err
	}
	if file == nil {
		return nil, httpx.ErrBadRequest("请选择音频文件")
	}
	if err := validateAudio(file); err != nil {
		return nil, err
	}
	if _, err := file.Content.Seek(0, io.SeekStart); err != nil {
		return nil, httpx.ErrInternal(err, "读取音频失败，请重试")
	}

	parts := ParseAudioReviewFilename(file.Filename)
	staged, err := s.files.StageAudioReview(sessionID, "mp3", file.Content)
	if err != nil {
		return nil, httpx.ErrInternal(err, "保存音频失败，请稍后重试")
	}
	defer s.files.Discard(staged)

	var itemID int64
	committed := false
	err = s.stores.WithTx(ctx, func(tx *sql.Tx) error {
		if err := s.files.Commit(staged); err != nil {
			return err
		}
		committed = true
		id, err := s.stores.AudioReview.AddItem(ctx, tx, sessionID, store.AudioReviewItemParams{
			GroupName:        parts.GroupName,
			EntryNo:          parts.EntryNo,
			PlayerName:       parts.PlayerName,
			ProgramName:      parts.ProgramName,
			OriginalFilename: parts.OriginalFilename,
			AudioPath:        staged.RelPath,
		})
		if err != nil {
			return err
		}
		itemID = id
		targetType := "audio_review_item"
		return adminLog(ctx, s.stores, tx, &adminID, actionAudioReviewItemCreate, &targetType, &id,
			map[string]any{"filename": parts.OriginalFilename, "session_id": sessionID})
	})
	if err != nil {
		if committed {
			_ = s.files.Remove(staged.RelPath)
		}
		if errors.Is(err, store.ErrNotFound) {
			return nil, httpx.ErrNotFound("音频核对批次不存在")
		}
		return nil, httpx.ErrInternal(err, "保存音频失败，请稍后重试")
	}

	item, err := s.stores.AudioReview.GetItem(ctx, sessionID, itemID)
	if err != nil {
		return nil, httpx.ErrInternal(err, "加载音频条目失败，请稍后重试")
	}
	resp := toAudioReviewItem(*item)
	return &resp, nil
}

// UpdateItem 修改条目字段（nil 表示不修改）。
func (s *AudioReviewSessionService) UpdateItem(ctx context.Context, adminID, sessionID, itemID int64,
	req model.AdminAudioReviewItemUpdateRequest) (*model.AdminAudioReviewItem, error) {
	existing, err := s.stores.AudioReview.GetItem(ctx, sessionID, itemID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, httpx.ErrNotFound("音频条目不存在")
	}
	if err != nil {
		return nil, httpx.ErrInternal(err, "加载音频条目失败，请稍后重试")
	}

	params := store.AudioReviewItemParams{
		GroupName:        existing.GroupName,
		EntryNo:          existing.EntryNo,
		PlayerName:       existing.PlayerName,
		ProgramName:      existing.ProgramName,
		OriginalFilename: existing.OriginalFilename,
		AudioPath:        existing.AudioPath,
		SortOrder:        existing.SortOrder,
	}
	if req.GroupName != nil {
		params.GroupName = strings.TrimSpace(*req.GroupName)
	}
	if req.EntryNo != nil {
		params.EntryNo = strings.TrimSpace(*req.EntryNo)
	}
	if req.PlayerName != nil {
		params.PlayerName = strings.TrimSpace(*req.PlayerName)
	}
	if req.ProgramName != nil {
		params.ProgramName = strings.TrimSpace(*req.ProgramName)
	}
	if req.SortOrder != nil {
		if *req.SortOrder < 0 {
			return nil, httpx.ErrBadRequest("排序值不能为负数")
		}
		params.SortOrder = *req.SortOrder
	}

	err = s.stores.WithTx(ctx, func(tx *sql.Tx) error {
		if err := s.stores.AudioReview.UpdateItem(ctx, tx, sessionID, itemID, params); err != nil {
			return err
		}
		targetType := "audio_review_item"
		return adminLog(ctx, s.stores, tx, &adminID, actionAudioReviewItemUpdate, &targetType, &itemID, nil)
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, httpx.ErrNotFound("音频条目不存在")
	}
	if err != nil {
		return nil, httpx.ErrInternal(err, "更新音频条目失败，请稍后重试")
	}

	updated, err := s.stores.AudioReview.GetItem(ctx, sessionID, itemID)
	if err != nil {
		return nil, httpx.ErrInternal(err, "加载音频条目失败，请稍后重试")
	}
	resp := toAudioReviewItem(*updated)
	return &resp, nil
}

// DeleteItems 批量删除条目并清理音频文件，返回实际删除数量。
func (s *AudioReviewSessionService) DeleteItems(ctx context.Context, adminID, sessionID int64,
	ids []int64) (int, error) {
	if _, err := s.loadSession(ctx, sessionID); err != nil {
		return 0, err
	}
	ids = uniquePositiveIDs(ids)
	if len(ids) == 0 {
		return 0, httpx.ErrBadRequest("请选择要删除的音频")
	}
	if len(ids) > 500 {
		return 0, httpx.ErrBadRequest("单次最多删除 500 条")
	}

	var paths []string
	err := s.stores.WithTx(ctx, func(tx *sql.Tx) error {
		deleted, err := s.stores.AudioReview.DeleteItems(ctx, tx, sessionID, ids)
		if err != nil {
			return err
		}
		paths = deleted
		targetType := "audio_review_item"
		return adminLog(ctx, s.stores, tx, &adminID, actionAudioReviewItemDelete, &targetType, nil,
			map[string]any{"session_id": sessionID, "ids": ids, "deleted": len(deleted)})
	})
	if err != nil {
		return 0, httpx.ErrInternal(err, "批量删除音频失败，请稍后重试")
	}
	for _, path := range paths {
		_ = s.files.Remove(path)
	}
	return len(paths), nil
}

// uniquePositiveIDs 去重并过滤非法 ID，保持原顺序。
func uniquePositiveIDs(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// DeleteItem 删除单条条目并清理其音频文件。
func (s *AudioReviewSessionService) DeleteItem(ctx context.Context, adminID, sessionID, itemID int64) error {
	var audioPath string
	err := s.stores.WithTx(ctx, func(tx *sql.Tx) error {
		path, err := s.stores.AudioReview.DeleteItem(ctx, tx, sessionID, itemID)
		if err != nil {
			return err
		}
		audioPath = path
		targetType := "audio_review_item"
		return adminLog(ctx, s.stores, tx, &adminID, actionAudioReviewItemDelete, &targetType, &itemID,
			map[string]any{"session_id": sessionID})
	})
	if errors.Is(err, store.ErrNotFound) {
		return httpx.ErrNotFound("音频条目不存在")
	}
	if err != nil {
		return httpx.ErrInternal(err, "删除音频条目失败，请稍后重试")
	}
	if audioPath != "" {
		_ = s.files.Remove(audioPath)
	}
	return nil
}
