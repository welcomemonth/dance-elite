package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/pkg/storage"
	"github.com/meetmonth/dance-elite/internal/store"
)

// 音频核对批次的后台审计动作。
const (
	actionAudioReviewSessionCreate = "audio_review_session_create"
	actionAudioReviewSessionToken  = "audio_review_session_token"
	actionAudioReviewSessionDelete = "audio_review_session_delete"
	actionAudioReviewItemCreate    = "audio_review_item_create"
	actionAudioReviewItemUpdate    = "audio_review_item_update"
	actionAudioReviewItemDelete    = "audio_review_item_delete"

	audioReviewTitleMaxRunes = 100
)

// AudioReviewSessionService 是后台独立音频核对批次的业务层。
//
// 场景：线下收集一批 mp3，按「组别-编号-姓名-节目名.mp3」命名后批量上传，
// 生成免登录链接供评委试听。与赛事报名审核（events.audio_review_token）
// 并存，H5 接口优先按批次 token 解析，再回退赛事 token。
type AudioReviewSessionService struct {
	stores        *store.Store
	files         *storage.Store
	publicBaseURL string
}

// NewAudioReviewSessionService 构造批次服务；publicBaseURL 为空时返回相对路径。
func NewAudioReviewSessionService(stores *store.Store, files *storage.Store, publicBaseURL string) *AudioReviewSessionService {
	return &AudioReviewSessionService{
		stores:        stores,
		files:         files,
		publicBaseURL: strings.TrimRight(publicBaseURL, "/"),
	}
}

// Create 新建批次并生成免登录 token。
func (s *AudioReviewSessionService) Create(ctx context.Context, adminID int64,
	req model.AdminAudioReviewSessionCreateRequest) (*model.AdminAudioReviewSession, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, httpx.ErrBadRequest("请填写批次名称")
	}
	if utf8.RuneCountInString(title) > audioReviewTitleMaxRunes {
		return nil, httpx.ErrBadRequest("批次名称不能超过 100 个字")
	}
	if req.EventID != nil {
		if *req.EventID <= 0 {
			return nil, httpx.ErrBadRequest("赛事 ID 不合法")
		}
		if _, err := s.stores.Events.Get(ctx, *req.EventID); errors.Is(err, store.ErrNotFound) {
			return nil, httpx.ErrNotFound("关联赛事不存在")
		} else if err != nil {
			return nil, httpx.ErrInternal(err, "加载赛事失败，请稍后重试")
		}
	}

	token, err := s.newToken(ctx)
	if err != nil {
		return nil, err
	}

	var sessionID int64
	err = s.stores.WithTx(ctx, func(tx *sql.Tx) error {
		id, err := s.stores.AudioReview.CreateSession(ctx, tx, store.AudioReviewSessionParams{
			EventID:   req.EventID,
			Title:     title,
			Token:     token,
			CreatedBy: &adminID,
		})
		if err != nil {
			return err
		}
		sessionID = id
		targetType := "audio_review_session"
		return adminLog(ctx, s.stores, tx, &adminID, actionAudioReviewSessionCreate, &targetType, &id,
			map[string]any{"title": title, "token": token})
	})
	if err != nil {
		return nil, httpx.ErrInternal(err, "创建音频核对批次失败，请稍后重试")
	}
	return s.sessionResponse(ctx, sessionID)
}

// List 返回全部批次（按更新时间倒序）。
func (s *AudioReviewSessionService) List(ctx context.Context) ([]model.AdminAudioReviewSession, error) {
	rows, err := s.stores.AudioReview.ListSessions(ctx)
	if err != nil {
		return nil, httpx.ErrInternal(err, "加载音频核对批次失败，请稍后重试")
	}
	list := make([]model.AdminAudioReviewSession, 0, len(rows))
	for _, row := range rows {
		list = append(list, s.toSessionResponse(row))
	}
	return list, nil
}

// Get 返回批次详情（含全部条目）。
func (s *AudioReviewSessionService) Get(ctx context.Context, id int64) (*model.AdminAudioReviewSessionDetail, error) {
	session, err := s.loadSession(ctx, id)
	if err != nil {
		return nil, err
	}
	items, err := s.listItems(ctx, id)
	if err != nil {
		return nil, err
	}
	base := s.toSessionResponse(*session)
	return &model.AdminAudioReviewSessionDetail{
		AdminAudioReviewSession: base,
		Items:                   items,
	}, nil
}

// RegenerateToken 重新生成批次 token（旧链接立即失效）。
func (s *AudioReviewSessionService) RegenerateToken(ctx context.Context, adminID, id int64) (*model.AdminAudioReviewSession, error) {
	if _, err := s.loadSession(ctx, id); err != nil {
		return nil, err
	}
	token, err := s.newToken(ctx)
	if err != nil {
		return nil, err
	}
	err = s.stores.WithTx(ctx, func(tx *sql.Tx) error {
		if err := s.stores.AudioReview.UpdateToken(ctx, tx, id, token); err != nil {
			return err
		}
		targetType := "audio_review_session"
		return adminLog(ctx, s.stores, tx, &adminID, actionAudioReviewSessionToken, &targetType, &id,
			map[string]any{"token": token})
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, httpx.ErrNotFound("音频核对批次不存在")
	}
	if err != nil {
		return nil, httpx.ErrInternal(err, "重新生成链接失败，请稍后重试")
	}
	return s.sessionResponse(ctx, id)
}

// Delete 删除批次及其条目，并清理音频目录。
func (s *AudioReviewSessionService) Delete(ctx context.Context, adminID, id int64) error {
	err := s.stores.WithTx(ctx, func(tx *sql.Tx) error {
		if err := s.stores.AudioReview.DeleteSession(ctx, tx, id); err != nil {
			return err
		}
		targetType := "audio_review_session"
		return adminLog(ctx, s.stores, tx, &adminID, actionAudioReviewSessionDelete, &targetType, &id, nil)
	})
	if errors.Is(err, store.ErrNotFound) {
		return httpx.ErrNotFound("音频核对批次不存在")
	}
	if err != nil {
		return httpx.ErrInternal(err, "删除音频核对批次失败，请稍后重试")
	}
	// 事务已提交，文件清理失败不影响结果（目录可由运维兜底清理）。
	_, _ = s.files.RemoveAudioReviewDir(id)
	return nil
}

// loadSession 加载批次，不存在映射为 404。
func (s *AudioReviewSessionService) loadSession(ctx context.Context, id int64) (*store.AudioReviewSession, error) {
	session, err := s.stores.AudioReview.GetSession(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, httpx.ErrNotFound("音频核对批次不存在")
	}
	if err != nil {
		return nil, httpx.ErrInternal(err, "加载音频核对批次失败，请稍后重试")
	}
	return session, nil
}

// listItems 读取批次全部条目并映射为后台 DTO。
func (s *AudioReviewSessionService) listItems(ctx context.Context, sessionID int64) ([]model.AdminAudioReviewItem, error) {
	rows, err := s.stores.AudioReview.ListItems(ctx, sessionID, "")
	if err != nil {
		return nil, httpx.ErrInternal(err, "加载音频条目失败，请稍后重试")
	}
	sortAudioReviewItemsByFilename(rows)
	items := make([]model.AdminAudioReviewItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAudioReviewItem(row))
	}
	return items, nil
}

// sessionResponse 读取单个批次的响应。
func (s *AudioReviewSessionService) sessionResponse(ctx context.Context, id int64) (*model.AdminAudioReviewSession, error) {
	session, err := s.loadSession(ctx, id)
	if err != nil {
		return nil, err
	}
	resp := s.toSessionResponse(*session)
	return &resp, nil
}

// toSessionResponse 把 store 行映射为响应（含完整链接）。
func (s *AudioReviewSessionService) toSessionResponse(row store.AudioReviewSession) model.AdminAudioReviewSession {
	return model.AdminAudioReviewSession{
		ID:            row.ID,
		EventID:       row.EventID,
		Title:         row.Title,
		Token:         row.Token,
		Link:          s.publicBaseURL + "/audio-review/" + row.Token,
		CoverImageURL: storage.PublicURL(row.CoverImagePath),
		ItemCount:     row.ItemCount,
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}
}

// toAudioReviewItem 把 store 行映射为后台条目响应。
func toAudioReviewItem(row store.AudioReviewItem) model.AdminAudioReviewItem {
	return model.AdminAudioReviewItem{
		ID:               row.ID,
		GroupName:        row.GroupName,
		EntryNo:          row.EntryNo,
		PlayerName:       row.PlayerName,
		ProgramName:      row.ProgramName,
		OriginalFilename: row.OriginalFilename,
		AudioURL:         storage.PublicURL(row.AudioPath),
		SortOrder:        row.SortOrder,
		CreatedAt:        row.CreatedAt,
	}
}

// newToken 生成未被占用（批次或赛事审核）的 8 位 token。
func (s *AudioReviewSessionService) newToken(ctx context.Context) (string, error) {
	for i := 0; i < 10; i++ {
		token, err := newAudioReviewToken()
		if err != nil {
			return "", httpx.ErrInternal(err, "生成审核链接失败，请稍后重试")
		}
		taken, err := s.stores.AudioReview.TokenTaken(ctx, token)
		if err != nil {
			return "", httpx.ErrInternal(err, "生成审核链接失败，请稍后重试")
		}
		if !taken {
			return token, nil
		}
	}
	return "", httpx.ErrInternal(fmt.Errorf("audio review token collision"), "生成审核链接失败，请稍后重试")
}
