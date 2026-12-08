package service

import (
	"context"
	"errors"
	"strings"

	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/pkg/storage"
	"github.com/meetmonth/dance-elite/internal/store"
)

// getSession 按 token 读取独立音频核对批次；未命中返回 ok=false 由调用方回退赛事。
func (s *AudioReviewService) getSession(ctx context.Context, token, keyword string) (
	*model.AudioReviewData, bool, error) {
	session, err := s.stores.AudioReview.GetSessionByToken(ctx, token)
	if errors.Is(err, store.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, httpx.ErrInternal(err, "加载审核数据失败，请稍后重试")
	}
	rows, err := s.stores.AudioReview.ListItems(ctx, session.ID, strings.TrimSpace(keyword))
	if err != nil {
		return nil, false, httpx.ErrInternal(err, "加载审核数据失败，请稍后重试")
	}
	sortAudioReviewItemsByFilename(rows)
	entries := make([]model.AudioReviewEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, model.AudioReviewEntry{
			PlayerName:       row.PlayerName,
			ProgramName:      row.ProgramName,
			AudioURL:         storage.PublicURL(row.AudioPath),
			UpdatedAt:        row.CreatedAt,
			OriginalFilename: row.OriginalFilename,
		})
	}
	return &model.AudioReviewData{
		EventName:     session.Title,
		CoverImageURL: storage.PublicURL(session.CoverImagePath),
		Entries:       entries,
	}, true, nil
}
