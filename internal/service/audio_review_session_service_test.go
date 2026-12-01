package service

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
	"github.com/meetmonth/dance-elite/internal/pkg/storage"
)

type audioReviewFixture struct {
	*regFixture
	files   *storage.Store
	svc     *AudioReviewSessionService
	h5      *AudioReviewService
	adminID int64
}

func newAudioReviewFixture(t *testing.T) *audioReviewFixture {
	t.Helper()
	f := newRegFixture(t)
	files, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatalf("storage.New: %v", err)
	}
	return &audioReviewFixture{
		regFixture: f,
		files:      files,
		svc:        NewAudioReviewSessionService(f.stores, files, "https://example.com"),
		h5:         NewAudioReviewService(f.stores, "https://example.com"),
		adminID:    mustAdminID(t, f, "admin"),
	}
}

func audioFile(filename string) *MaterialFile {
	data := testMP3(10)
	return &MaterialFile{Filename: filename, Size: int64(len(data)), Content: readSeekCloser{bytes.NewReader(data)}}
}

func TestAudioReviewSessionFlow(t *testing.T) {
	f := newAudioReviewFixture(t)
	ctx := context.Background()

	created, err := f.svc.Create(ctx, f.adminID, model.AdminAudioReviewSessionCreateRequest{Title: "秋季赛音频核对"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if created.ID <= 0 || created.Token == "" {
		t.Fatalf("created session = %+v", created)
	}
	if got, want := created.Link, "https://example.com/audio-review/"+created.Token; got != want {
		t.Fatalf("link = %q, want %q", got, want)
	}

	item, err := f.svc.UploadItem(ctx, f.adminID, created.ID,
		audioFile("U11-A5-刘子涵-《卜卦》.mp3"))
	if err != nil {
		t.Fatalf("upload item: %v", err)
	}
	if item.GroupName != "U11" || item.EntryNo != "A5" || item.PlayerName != "刘子涵" || item.ProgramName != "卜卦" {
		t.Fatalf("parsed item = %+v", item)
	}
	if item.OriginalFilename != "U11-A5-刘子涵-《卜卦》.mp3" {
		t.Fatalf("original filename = %q", item.OriginalFilename)
	}

	// 文件名不符合约定时整段兜底为姓名，不影响上传。
	fallback, err := f.svc.UploadItem(ctx, f.adminID, created.ID, audioFile("随手录.mp3"))
	if err != nil {
		t.Fatalf("upload fallback item: %v", err)
	}
	if fallback.PlayerName != "随手录" {
		t.Fatalf("fallback player = %q", fallback.PlayerName)
	}

	detail, err := f.svc.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if detail.ItemCount != 2 || len(detail.Items) != 2 {
		t.Fatalf("detail = %+v", detail)
	}

	// H5 免登录读取：按批次 token 解析标题与条目。
	h5, err := f.h5.Get(ctx, created.Token, "")
	if err != nil {
		t.Fatalf("h5 get: %v", err)
	}
	if h5.EventName != "秋季赛音频核对" || len(h5.Entries) != 2 {
		t.Fatalf("h5 data = %+v", h5)
	}
	if h5.Entries[0].OriginalFilename == "" {
		t.Fatalf("h5 entry missing original filename: %+v", h5.Entries[0])
	}

	// 关键词过滤同时匹配姓名与原文件名。
	if got, err := f.h5.Get(ctx, created.Token, "卜卦"); err != nil || len(got.Entries) != 1 {
		t.Fatalf("h5 keyword filter = %+v, err=%v", got, err)
	}

	// 修改条目字段。
	newName := "刘子涵（改）"
	updated, err := f.svc.UpdateItem(ctx, f.adminID, created.ID, item.ID,
		model.AdminAudioReviewItemUpdateRequest{PlayerName: &newName})
	if err != nil {
		t.Fatalf("update item: %v", err)
	}
	if updated.PlayerName != newName {
		t.Fatalf("updated player = %q", updated.PlayerName)
	}

	// 重新生成 token：旧链接失效，新链接可用。
	oldToken := created.Token
	regen, err := f.svc.RegenerateToken(ctx, f.adminID, created.ID)
	if err != nil {
		t.Fatalf("regenerate token: %v", err)
	}
	if regen.Token == oldToken {
		t.Fatalf("token not regenerated")
	}
	_, err = f.h5.Get(ctx, oldToken, "")
	requireBizCode(t, err, httpx.CodeNotFound)
	if _, err := f.h5.Get(ctx, regen.Token, ""); err != nil {
		t.Fatalf("h5 new token: %v", err)
	}

	// 删除条目后清理文件。
	if err := f.svc.DeleteItem(ctx, f.adminID, created.ID, item.ID); err != nil {
		t.Fatalf("delete item: %v", err)
	}
	if _, err := f.svc.Get(ctx, created.ID); err != nil {
		t.Fatalf("get after delete item: %v", err)
	}

	// 删除批次后目录清空、链接失效。
	dir := filepath.Join(f.files.Root(), "audio-review", strconv.FormatInt(created.ID, 10))
	if err := f.svc.Delete(ctx, f.adminID, created.ID); err != nil {
		t.Fatalf("delete session: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("audio review dir still exists: %v", err)
	}
	_, err = f.h5.Get(ctx, regen.Token, "")
	requireBizCode(t, err, httpx.CodeNotFound)
}

func TestAudioReviewSessionBatchDelete(t *testing.T) {
	f := newAudioReviewFixture(t)
	ctx := context.Background()
	created, err := f.svc.Create(ctx, f.adminID, model.AdminAudioReviewSessionCreateRequest{Title: "批量删除"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	first, err := f.svc.UploadItem(ctx, f.adminID, created.ID, audioFile("U11-A1-张三-节目一.mp3"))
	if err != nil {
		t.Fatalf("upload first: %v", err)
	}
	second, err := f.svc.UploadItem(ctx, f.adminID, created.ID, audioFile("U11-A2-李四-节目二.mp3"))
	if err != nil {
		t.Fatalf("upload second: %v", err)
	}
	if _, err := f.svc.UploadItem(ctx, f.adminID, created.ID, audioFile("U11-A3-王五-节目三.mp3")); err != nil {
		t.Fatalf("upload third: %v", err)
	}

	deleted, err := f.svc.DeleteItems(ctx, f.adminID, created.ID, []int64{first.ID, second.ID, first.ID, 0})
	if err != nil {
		t.Fatalf("batch delete: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("deleted = %d, want 2", deleted)
	}
	detail, err := f.svc.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(detail.Items) != 1 {
		t.Fatalf("remaining items = %d, want 1", len(detail.Items))
	}

	_, err = f.svc.DeleteItems(ctx, f.adminID, created.ID, nil)
	requireBizCode(t, err, httpx.CodeBadRequest)
}

func TestAudioReviewSessionRejectsInvalidInput(t *testing.T) {
	f := newAudioReviewFixture(t)
	ctx := context.Background()

	if _, err := f.svc.Create(ctx, f.adminID, model.AdminAudioReviewSessionCreateRequest{Title: "  "}); err == nil {
		t.Fatalf("empty title accepted")
	}
	missingEvent := int64(99999)
	_, err := f.svc.Create(ctx, f.adminID, model.AdminAudioReviewSessionCreateRequest{
		Title: "关联赛事", EventID: &missingEvent,
	})
	requireBizCode(t, err, httpx.CodeNotFound)

	created, err := f.svc.Create(ctx, f.adminID, model.AdminAudioReviewSessionCreateRequest{Title: "非法音频"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	_, err = f.svc.UploadItem(ctx, f.adminID, created.ID, audioFile("U11-A5-张三-节目.wav"))
	requireBizCode(t, err, httpx.CodeBadRequest)
	_, err = f.svc.UploadItem(ctx, f.adminID, created.ID, nil)
	requireBizCode(t, err, httpx.CodeBadRequest)

	// 条目不属于该批次时按不存在处理。
	other, err := f.svc.Create(ctx, f.adminID, model.AdminAudioReviewSessionCreateRequest{Title: "另一批次"})
	if err != nil {
		t.Fatalf("create other session: %v", err)
	}
	item, err := f.svc.UploadItem(ctx, f.adminID, created.ID, audioFile("U11-A5-张三-节目.mp3"))
	if err != nil {
		t.Fatalf("upload item: %v", err)
	}
	_, err = f.svc.UpdateItem(ctx, f.adminID, other.ID, item.ID,
		model.AdminAudioReviewItemUpdateRequest{})
	requireBizCode(t, err, httpx.CodeNotFound)
}
