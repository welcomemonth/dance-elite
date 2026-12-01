package service

import (
	"sort"
	"unicode"

	"github.com/meetmonth/dance-elite/internal/store"
)

// sortAudioReviewItemsByFilename 按原始文件名自然排序（A2 在 A10 之前，
// U11 在 U13 之前）；没有文件名的条目排在最后并保持原有 sort_order。
func sortAudioReviewItemsByFilename(items []store.AudioReviewItem) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i].OriginalFilename, items[j].OriginalFilename
		switch {
		case a == "" && b == "":
			return items[i].SortOrder < items[j].SortOrder
		case a == "":
			return false
		case b == "":
			return true
		default:
			return naturalCompare(a, b) < 0
		}
	})
}

// naturalCompare 按「数字段按数值、其余按字符」比较两个字符串，返回 -1/0/1。
func naturalCompare(a, b string) int {
	ar, br := []rune(a), []rune(b)
	i, j := 0, 0
	for i < len(ar) && j < len(br) {
		if unicode.IsDigit(ar[i]) && unicode.IsDigit(br[j]) {
			si, sj := i, j
			for i < len(ar) && unicode.IsDigit(ar[i]) {
				i++
			}
			for j < len(br) && unicode.IsDigit(br[j]) {
				j++
			}
			if c := compareDigitRuns(ar[si:i], br[sj:j]); c != 0 {
				return c
			}
			continue
		}
		ca, cb := unicode.ToLower(ar[i]), unicode.ToLower(br[j])
		if ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
		i++
		j++
	}
	switch {
	case i < len(ar):
		return 1
	case j < len(br):
		return -1
	default:
		return 0
	}
}

// compareDigitRuns 比较两段连续数字：先按数值（去前导零后长度与字典序），
// 数值相同再按原始位数，保证排序稳定。
func compareDigitRuns(a, b []rune) int {
	ta, tb := trimLeadingZeros(a), trimLeadingZeros(b)
	if len(ta) != len(tb) {
		if len(ta) < len(tb) {
			return -1
		}
		return 1
	}
	for k := range ta {
		if ta[k] != tb[k] {
			if ta[k] < tb[k] {
				return -1
			}
			return 1
		}
	}
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return 0
}

// trimLeadingZeros 去掉数字段的前导零（保留至少一位）。
func trimLeadingZeros(r []rune) []rune {
	i := 0
	for i < len(r)-1 && r[i] == '0' {
		i++
	}
	return r[i:]
}
