package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestAudioReviewSessionStoreLifecycle(t *testing.T) {
	s := newLotteryTestStore(t)
	ctx := context.Background()

	var sessionID, itemID int64
	err := s.WithTx(ctx, func(tx *sql.Tx) error {
		id, err := s.AudioReview.CreateSession(ctx, tx, AudioReviewSessionParams{
			Title: "秋季赛音频核对", Token: "tok-Ab12Cd",
		})
		if err != nil {
			return err
		}
		sessionID = id
		itemID, err = s.AudioReview.AddItem(ctx, tx, sessionID, AudioReviewItemParams{
			GroupName: "U11", EntryNo: "A5", PlayerName: "刘子涵", ProgramName: "卜卦",
			OriginalFilename: "U11-A5-刘子涵-《卜卦》.mp3", AudioPath: "uploads/audio-review/1/a.mp3",
		})
		return err
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	session, err := s.AudioReview.GetSessionByToken(ctx, "tok-Ab12Cd")
	if err != nil {
		t.Fatalf("get by token: %v", err)
	}
	if session.ID != sessionID || session.ItemCount != 1 {
		t.Fatalf("session = %+v", session)
	}

	// 封面路径可写入并按 COALESCE 读回（未设置时为空串）。
	if err := s.WithTx(ctx, func(tx *sql.Tx) error {
		return s.AudioReview.UpdateCoverImage(ctx, tx, sessionID, "uploads/audio-review/1/cover_ab12.png")
	}); err != nil {
		t.Fatalf("update cover: %v", err)
	}
	if got, err := s.AudioReview.GetSession(ctx, sessionID); err != nil ||
		got.CoverImagePath != "uploads/audio-review/1/cover_ab12.png" {
		t.Fatalf("cover path = %q, err=%v", got.CoverImagePath, err)
	}

	// 关键词可匹配姓名/节目名/原文件名。
	for _, kw := range []string{"刘子涵", "卜卦", "U11-A5"} {
		items, err := s.AudioReview.ListItems(ctx, sessionID, kw)
		if err != nil || len(items) != 1 {
			t.Fatalf("keyword %q: items=%d err=%v", kw, len(items), err)
		}
	}

	// 相同值更新不应被误判为不存在。
	same := AudioReviewItemParams{
		GroupName: "U11", EntryNo: "A5", PlayerName: "刘子涵", ProgramName: "卜卦",
		OriginalFilename: "U11-A5-刘子涵-《卜卦》.mp3", AudioPath: "uploads/audio-review/1/a.mp3", SortOrder: 1,
	}
	if err := s.WithTx(ctx, func(tx *sql.Tx) error {
		return s.AudioReview.UpdateItem(ctx, tx, sessionID, itemID, same)
	}); err != nil {
		t.Fatalf("no-op update: %v", err)
	}

	taken, err := s.AudioReview.TokenTaken(ctx, "tok-Ab12Cd")
	if err != nil || !taken {
		t.Fatalf("token taken = %v, err=%v", taken, err)
	}
	if taken, _ := s.AudioReview.TokenTaken(ctx, "tok-NotUsed"); taken {
		t.Fatalf("unused token reported taken")
	}

	var path string
	if err := s.WithTx(ctx, func(tx *sql.Tx) error {
		p, err := s.AudioReview.DeleteItem(ctx, tx, sessionID, itemID)
		path = p
		return err
	}); err != nil {
		t.Fatalf("delete item: %v", err)
	}
	if path != "uploads/audio-review/1/a.mp3" {
		t.Fatalf("deleted path = %q", path)
	}

	if err := s.WithTx(ctx, func(tx *sql.Tx) error {
		return s.AudioReview.DeleteSession(ctx, tx, sessionID)
	}); err != nil {
		t.Fatalf("delete session: %v", err)
	}
	if _, err := s.AudioReview.GetSession(ctx, sessionID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get deleted session err = %v", err)
	}
}
