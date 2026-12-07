package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/meetmonth/dance-elite/internal/model"
)

// AddOnStore 是增值服务目录（add_on_services 表）的数据访问层。
type AddOnStore struct{ db *DB }

// NewAddOnStore 构造增值服务 store。
func NewAddOnStore(db *DB) *AddOnStore { return &AddOnStore{db: db} }

const addOnColumns = `id, name, price, summary, detail, enabled, created_at, updated_at`

// AddOnParams 是创建/编辑增值服务的字段（编辑为整行覆盖）。
type AddOnParams struct {
	Name    string
	Price   int
	Summary string
	Detail  string
	Enabled bool
}

// List 返回全部增值服务，按 id 升序（目录顺序稳定）。
func (s *AddOnStore) List(ctx context.Context) ([]model.AddOnService, error) {
	return s.query(ctx, `SELECT `+addOnColumns+` FROM add_on_services ORDER BY id`)
}

// ListEnabled 返回启用中的增值服务（小程序端展示）。
func (s *AddOnStore) ListEnabled(ctx context.Context) ([]model.AddOnService, error) {
	return s.query(ctx, `SELECT `+addOnColumns+` FROM add_on_services WHERE enabled = 1 ORDER BY id`)
}

func (s *AddOnStore) query(ctx context.Context, query string) ([]model.AddOnService, error) {
	rows, err := s.db.sql.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query add_on_services: %w", err)
	}
	defer rows.Close()

	list := make([]model.AddOnService, 0, 8)
	for rows.Next() {
		var a model.AddOnService
		if err := rows.Scan(&a.ID, &a.Name, &a.Price, &a.Summary, &a.Detail,
			&a.Enabled, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan add_on_service: %w", err)
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate add_on_services: %w", err)
	}
	return list, nil
}

// Get 按 id 查询增值服务。不存在返回 ErrNotFound。
func (s *AddOnStore) Get(ctx context.Context, id int64) (*model.AddOnService, error) {
	var a model.AddOnService
	err := s.db.sql.QueryRowContext(ctx,
		`SELECT `+addOnColumns+` FROM add_on_services WHERE id = ?`, id).
		Scan(&a.ID, &a.Name, &a.Price, &a.Summary, &a.Detail,
			&a.Enabled, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get add_on_service %d: %w", id, err)
	}
	return &a, nil
}

// Insert 在事务内创建增值服务。
func (s *AddOnStore) Insert(ctx context.Context, tx *sql.Tx, p AddOnParams) (int64, error) {
	res, err := tx.ExecContext(ctx, `
		INSERT INTO add_on_services (name, price, summary, detail, enabled)
		VALUES (?, ?, ?, ?, ?)`,
		p.Name, p.Price, p.Summary, p.Detail, p.Enabled)
	if err != nil {
		return 0, fmt.Errorf("insert add_on_service %q: %w", p.Name, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("last insert id of add_on_service %q: %w", p.Name, err)
	}
	return id, nil
}

// Update 在事务内整行更新增值服务。不存在返回 ErrNotFound。
func (s *AddOnStore) Update(ctx context.Context, tx *sql.Tx, id int64, p AddOnParams) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE add_on_services
		SET name = ?, price = ?, summary = ?, detail = ?, enabled = ?
		WHERE id = ?`,
		p.Name, p.Price, p.Summary, p.Detail, p.Enabled, id)
	if err != nil {
		return fmt.Errorf("update add_on_service %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected of add_on_service %d update: %w", id, err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete 在事务内删除增值服务。不存在返回 ErrNotFound。
func (s *AddOnStore) Delete(ctx context.Context, tx *sql.Tx, id int64) error {
	res, err := tx.ExecContext(ctx, `DELETE FROM add_on_services WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete add_on_service %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected of add_on_service %d delete: %w", id, err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
