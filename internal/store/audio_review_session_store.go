package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// AudioReviewSessionStore 是独立音频核对批次的数据访问层
// （audio_review_sessions / audio_review_items）。
//
// 与 events.audio_review_token 的赛事报名审核并存：本 store 负责线下批量
// 上传的静态条目，赛事报名审核仍由 EventStore 动态读取。
type AudioReviewSessionStore struct{ db *DB }

// NewAudioReviewSessionStore 构造音频核对批次 store。
func NewAudioReviewSessionStore(db *DB) *AudioReviewSessionStore {
	return &AudioReviewSessionStore{db: db}
}

// AudioReviewSessionParams 是新建音频核对批次的字段。
type AudioReviewSessionParams struct {
	EventID   *int64
	Title     string
	Token     string
	CreatedBy *int64
}

// AudioReviewItemParams 是写入一条音频条目的字段。
type AudioReviewItemParams struct {
	GroupName        string
	EntryNo          string
	PlayerName       string
	ProgramName      string
	OriginalFilename string
	AudioPath        string
	SortOrder        int
}

// AudioReviewSession 是一条约对批次（含条目数）。
type AudioReviewSession struct {
	ID             int64
	EventID        *int64
	Title          string
	Token          string
	CoverImagePath string
	ItemCount      int
	CreatedAt      string
	UpdatedAt      string
}

// AudioReviewItem 是一条音频条目。
type AudioReviewItem struct {
	ID               int64
	SessionID        int64
	GroupName        string
	EntryNo          string
	PlayerName       string
	ProgramName      string
	OriginalFilename string
	AudioPath        string
	SortOrder        int
	CreatedAt        string
}

const audioReviewSessionColumns = `s.id, s.event_id, s.title, s.token,
	COALESCE(s.cover_image_path, ''), s.created_at, s.updated_at`

const audioReviewItemColumns = `id, session_id, COALESCE(group_name, ''), COALESCE(entry_no, ''),
	COALESCE(player_name, ''), COALESCE(program_name, ''), original_filename, audio_path,
	sort_order, created_at`

// CreateSession 新建音频核对批次，返回 session id。
func (s *AudioReviewSessionStore) CreateSession(ctx context.Context, tx *sql.Tx,
	params AudioReviewSessionParams) (int64, error) {
	res, err := tx.ExecContext(ctx, `
		INSERT INTO audio_review_sessions (event_id, title, token, created_by)
		VALUES (?, ?, ?, ?)`,
		params.EventID, params.Title, params.Token, params.CreatedBy)
	if err != nil {
		return 0, fmt.Errorf("insert audio review session: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("audio review session id: %w", err)
	}
	return id, nil
}

// ListSessions 返回全部批次（按更新时间倒序），带条目数。
func (s *AudioReviewSessionStore) ListSessions(ctx context.Context) ([]AudioReviewSession, error) {
	rows, err := s.db.sql.QueryContext(ctx, `
		SELECT `+audioReviewSessionColumns+`, COUNT(i.id)
		FROM audio_review_sessions s
		LEFT JOIN audio_review_items i ON i.session_id = s.id
		GROUP BY s.id
		ORDER BY s.updated_at DESC, s.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list audio review sessions: %w", err)
	}
	defer rows.Close()

	list := make([]AudioReviewSession, 0, 8)
	for rows.Next() {
		var item AudioReviewSession
		if err := rows.Scan(&item.ID, &item.EventID, &item.Title, &item.Token,
			&item.CoverImagePath, &item.CreatedAt, &item.UpdatedAt, &item.ItemCount); err != nil {
			return nil, fmt.Errorf("scan audio review session: %w", err)
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

// GetSession 按 id 查询批次；不存在返回 ErrNotFound。
func (s *AudioReviewSessionStore) GetSession(ctx context.Context, id int64) (*AudioReviewSession, error) {
	row := s.db.sql.QueryRowContext(ctx, `
		SELECT `+audioReviewSessionColumns+`,
			(SELECT COUNT(1) FROM audio_review_items WHERE session_id = s.id)
		FROM audio_review_sessions s WHERE s.id = ?`, id)
	return scanAudioReviewSession(row)
}

// GetSessionByToken 按 token 查询批次（H5 免登录入口）；不存在返回 ErrNotFound。
func (s *AudioReviewSessionStore) GetSessionByToken(ctx context.Context, token string) (*AudioReviewSession, error) {
	row := s.db.sql.QueryRowContext(ctx, `
		SELECT `+audioReviewSessionColumns+`,
			(SELECT COUNT(1) FROM audio_review_items WHERE session_id = s.id)
		FROM audio_review_sessions s WHERE s.token = ?`, token)
	return scanAudioReviewSession(row)
}

// UpdateToken 覆盖批次 token（旧链接立即失效）。
func (s *AudioReviewSessionStore) UpdateToken(ctx context.Context, tx *sql.Tx, id int64, token string) error {
	res, err := tx.ExecContext(ctx, `UPDATE audio_review_sessions SET token = ? WHERE id = ?`, token, id)
	if err != nil {
		return fmt.Errorf("update audio review token of session %d: %w", id, err)
	}
	return affectedOrNotFound(res, "audio review session", id)
}

// UpdateCoverImage 覆盖批次封面图相对路径；不存在返回 ErrNotFound。
func (s *AudioReviewSessionStore) UpdateCoverImage(ctx context.Context, tx *sql.Tx, id int64, relPath string) error {
	res, err := tx.ExecContext(ctx,
		`UPDATE audio_review_sessions SET cover_image_path = ? WHERE id = ?`, relPath, id)
	if err != nil {
		return fmt.Errorf("update audio review cover of session %d: %w", id, err)
	}
	return affectedOrNotFound(res, "audio review session", id)
}

// DeleteSession 删除批次及其全部条目（显式删除条目，不依赖外键级联）。
func (s *AudioReviewSessionStore) DeleteSession(ctx context.Context, tx *sql.Tx, id int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM audio_review_items WHERE session_id = ?`, id); err != nil {
		return fmt.Errorf("delete audio review items of session %d: %w", id, err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM audio_review_sessions WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete audio review session %d: %w", id, err)
	}
	return affectedOrNotFound(res, "audio review session", id)
}

// ListItems 返回批次条目（可按姓名/节目名/原文件名过滤，按 sort_order 排序）。
func (s *AudioReviewSessionStore) ListItems(ctx context.Context, sessionID int64, keyword string) ([]AudioReviewItem, error) {
	query := `SELECT ` + audioReviewItemColumns + `
		FROM audio_review_items WHERE session_id = ?`
	args := []any{sessionID}
	if keyword != "" {
		like := "%" + keyword + "%"
		query += ` AND (player_name LIKE ? OR program_name LIKE ? OR original_filename LIKE ?)`
		args = append(args, like, like, like)
	}
	query += ` ORDER BY sort_order, id`

	rows, err := s.db.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list audio review items of session %d: %w", sessionID, err)
	}
	defer rows.Close()

	list := make([]AudioReviewItem, 0, 16)
	for rows.Next() {
		var item AudioReviewItem
		if err := rows.Scan(&item.ID, &item.SessionID, &item.GroupName, &item.EntryNo,
			&item.PlayerName, &item.ProgramName, &item.OriginalFilename, &item.AudioPath,
			&item.SortOrder, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan audio review item: %w", err)
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

// GetItem 查询批次内单条条目；不存在返回 ErrNotFound。
func (s *AudioReviewSessionStore) GetItem(ctx context.Context, sessionID, itemID int64) (*AudioReviewItem, error) {
	row := s.db.sql.QueryRowContext(ctx, `SELECT `+audioReviewItemColumns+`
		FROM audio_review_items WHERE id = ? AND session_id = ?`, itemID, sessionID)
	var item AudioReviewItem
	err := row.Scan(&item.ID, &item.SessionID, &item.GroupName, &item.EntryNo,
		&item.PlayerName, &item.ProgramName, &item.OriginalFilename, &item.AudioPath,
		&item.SortOrder, &item.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get audio review item %d: %w", itemID, err)
	}
	return &item, nil
}

// AddItem 在事务内追加条目；sort_order 为 0 时自动取当前最大值 +1。
func (s *AudioReviewSessionStore) AddItem(ctx context.Context, tx *sql.Tx,
	sessionID int64, params AudioReviewItemParams) (int64, error) {
	sortOrder := params.SortOrder
	if sortOrder == 0 {
		if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(MAX(sort_order), 0) + 1 FROM audio_review_items WHERE session_id = ?`,
			sessionID).Scan(&sortOrder); err != nil {
			return 0, fmt.Errorf("next audio review sort order: %w", err)
		}
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO audio_review_items (session_id, group_name, entry_no, player_name,
			program_name, original_filename, audio_path, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		sessionID, params.GroupName, params.EntryNo, params.PlayerName,
		params.ProgramName, params.OriginalFilename, params.AudioPath, sortOrder)
	if err != nil {
		return 0, fmt.Errorf("insert audio review item: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("audio review item id: %w", err)
	}
	return id, nil
}

// UpdateItem 覆盖条目字段；不存在返回 ErrNotFound。
func (s *AudioReviewSessionStore) UpdateItem(ctx context.Context, tx *sql.Tx,
	sessionID, itemID int64, params AudioReviewItemParams) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE audio_review_items
		SET group_name = ?, entry_no = ?, player_name = ?, program_name = ?, sort_order = ?
		WHERE id = ? AND session_id = ?`,
		params.GroupName, params.EntryNo, params.PlayerName, params.ProgramName,
		params.SortOrder, itemID, sessionID)
	if err != nil {
		return fmt.Errorf("update audio review item %d: %w", itemID, err)
	}
	return affectedOrNotFound(res, "audio review item", itemID)
}

// DeleteItem 删除条目并返回其音频相对路径（调用方负责删文件）。
func (s *AudioReviewSessionStore) DeleteItem(ctx context.Context, tx *sql.Tx,
	sessionID, itemID int64) (string, error) {
	var audioPath string
	err := tx.QueryRowContext(ctx, `
		SELECT audio_path FROM audio_review_items WHERE id = ? AND session_id = ?`,
		itemID, sessionID).Scan(&audioPath)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("load audio path of item %d: %w", itemID, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM audio_review_items WHERE id = ?`, itemID); err != nil {
		return "", fmt.Errorf("delete audio review item %d: %w", itemID, err)
	}
	return audioPath, nil
}

// DeleteItems 批量删除批次内条目，返回被删除条目的音频相对路径。
// 不存在的 ID 自动忽略，调用方以返回数量为准。
func (s *AudioReviewSessionStore) DeleteItems(ctx context.Context, tx *sql.Tx,
	sessionID int64, ids []int64) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids)+1)
	args = append(args, sessionID)
	for _, id := range ids {
		args = append(args, id)
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT audio_path FROM audio_review_items
		WHERE session_id = ? AND id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("list audio paths of session %d: %w", sessionID, err)
	}
	paths := make([]string, 0, len(ids))
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan audio path: %w", err)
		}
		paths = append(paths, path)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate audio paths: %w", err)
	}
	rows.Close()

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM audio_review_items
		WHERE session_id = ? AND id IN (`+placeholders+`)`, args...); err != nil {
		return nil, fmt.Errorf("delete audio review items: %w", err)
	}
	return paths, nil
}

// TokenTaken 检查 token 是否已被音频核对批次或赛事审核链接占用。
func (s *AudioReviewSessionStore) TokenTaken(ctx context.Context, token string) (bool, error) {
	var taken int
	if err := s.db.sql.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM audio_review_sessions WHERE token = ?
			UNION ALL
			SELECT 1 FROM events WHERE audio_review_token = ?
		)`, token, token).Scan(&taken); err != nil {
		return false, fmt.Errorf("check audio review token: %w", err)
	}
	return taken == 1, nil
}

// scanAudioReviewSession 扫描带条目数的批次行。
func scanAudioReviewSession(row *sql.Row) (*AudioReviewSession, error) {
	var item AudioReviewSession
	err := row.Scan(&item.ID, &item.EventID, &item.Title, &item.Token,
		&item.CoverImagePath, &item.CreatedAt, &item.UpdatedAt, &item.ItemCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan audio review session: %w", err)
	}
	return &item, nil
}

// affectedOrNotFound 把 0 行影响的 UPDATE/DELETE 视为记录不存在。
// SQLite 的 UPDATE 按 WHERE 命中的行数计数，同值更新也会返回 >0。
func affectedOrNotFound(res sql.Result, label string, id int64) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected of %s %d: %w", label, id, err)
	}
	if n > 0 {
		return nil
	}
	return ErrNotFound
}
