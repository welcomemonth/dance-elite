package service

import (
	"testing"

	"github.com/meetmonth/dance-elite/internal/store"
)

func TestSortAudioReviewItemsByFilename(t *testing.T) {
	items := []store.AudioReviewItem{
		{OriginalFilename: "U11-A10-张三-节目.mp3", SortOrder: 3},
		{OriginalFilename: "U11-A2-李四-节目.mp3", SortOrder: 1},
		{OriginalFilename: "U13-B1-王五-节目.mp3", SortOrder: 4},
		{OriginalFilename: "U11-A1-赵六-节目.mp3", SortOrder: 2},
	}
	sortAudioReviewItemsByFilename(items)

	want := []string{
		"U11-A1-赵六-节目.mp3",
		"U11-A2-李四-节目.mp3",
		"U11-A10-张三-节目.mp3",
		"U13-B1-王五-节目.mp3",
	}
	for i, item := range items {
		if item.OriginalFilename != want[i] {
			t.Fatalf("order[%d] = %q, want %q", i, item.OriginalFilename, want[i])
		}
	}
}

func TestNaturalCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"U11-A1", "U11-A2", -1},
		{"U11-A2", "U11-A10", -1},
		{"U11-A10", "U11-A2", 1},
		{"U11-A1", "U11-A1", 0},
		{"U11-B1", "U13-A1", -1},
		{"U11-A02", "U11-A2", 1},
	}
	for _, tc := range cases {
		if got := naturalCompare(tc.a, tc.b); got != tc.want {
			t.Fatalf("naturalCompare(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
