package service

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/meetmonth/dance-elite/internal/model"
	"github.com/meetmonth/dance-elite/internal/pkg/httpx"
)

// audioReviewCoverPNG 生成一张合法的 1x1 png 上传文件。
func audioReviewCoverPNG(t *testing.T, filename string) *AudioReviewCoverFile {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	data := buf.Bytes()
	return &AudioReviewCoverFile{
		Filename: filename,
		Size:     int64(len(data)),
		Content:  bytes.NewReader(data),
	}
}

func TestAudioReviewSessionCoverUpload(t *testing.T) {
	f := newAudioReviewFixture(t)
	ctx := context.Background()

	created, err := f.svc.Create(ctx, f.adminID, model.AdminAudioReviewSessionCreateRequest{Title: "封面批次"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if created.CoverImageURL != "" {
		t.Fatalf("new session cover = %q, want empty", created.CoverImageURL)
	}

	first, err := f.svc.UploadCover(ctx, f.adminID, created.ID, audioReviewCoverPNG(t, "封面.png"))
	if err != nil {
		t.Fatalf("upload cover: %v", err)
	}
	prefix := "/static/materials/audio-review/" + strconv.FormatInt(created.ID, 10) + "/cover_"
	if !strings.HasPrefix(first.CoverImageURL, prefix) || !strings.HasSuffix(first.CoverImageURL, ".png") {
		t.Fatalf("cover url = %q, want prefix %q", first.CoverImageURL, prefix)
	}
	firstAbs := filepath.Join(f.files.Root(), "audio-review", strconv.FormatInt(created.ID, 10),
		path.Base(first.CoverImageURL))
	if _, err := os.Stat(firstAbs); err != nil {
		t.Fatalf("cover file not persisted: %v", err)
	}

	// H5 返回同一封面地址。
	h5, err := f.h5.Get(ctx, created.Token, "")
	if err != nil {
		t.Fatalf("h5 get: %v", err)
	}
	if h5.CoverImageURL != first.CoverImageURL {
		t.Fatalf("h5 cover = %q, want %q", h5.CoverImageURL, first.CoverImageURL)
	}

	// 再次上传替换旧封面，旧文件被清理。
	second, err := f.svc.UploadCover(ctx, f.adminID, created.ID, audioReviewCoverPNG(t, "封面2.png"))
	if err != nil {
		t.Fatalf("replace cover: %v", err)
	}
	if second.CoverImageURL == first.CoverImageURL {
		t.Fatalf("cover not replaced")
	}
	if _, err := os.Stat(firstAbs); !os.IsNotExist(err) {
		t.Fatalf("old cover still exists: %v", err)
	}

	// 非法格式与不存在的批次。
	_, err = f.svc.UploadCover(ctx, f.adminID, created.ID,
		&AudioReviewCoverFile{Filename: "cover.gif", Size: 10, Content: bytes.NewReader([]byte("x"))})
	requireBizCode(t, err, httpx.CodeBadRequest)
	_, err = f.svc.UploadCover(ctx, f.adminID, 99999, audioReviewCoverPNG(t, "封面.png"))
	requireBizCode(t, err, httpx.CodeNotFound)
}
