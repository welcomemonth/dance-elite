package service

import (
	"path"
	"strings"
)

// AudioReviewNameParts 是从音频文件名解析出的条目字段。
type AudioReviewNameParts struct {
	GroupName        string
	EntryNo          string
	PlayerName       string
	ProgramName      string
	OriginalFilename string
}

// dashReplacer 把各种连字符统一成 ASCII '-'，兼容 Excel/网盘导出的全角写法。
var dashReplacer = strings.NewReplacer(
	"－", "-", // 全角连字符
	"—", "-", // 破折号
	"–", "-", // en dash
	"‐", "-", // hyphen
	"‑", "-", // non-breaking hyphen
	"−", "-", // 减号
)

// ParseAudioReviewFilename 解析「组别-编号-姓名-节目名.mp3」。
//
// 节目名取第 4 段之后的全部内容，因此节目名本身含 '-' 也不会截断；
// 段数不足 4 时整段文件名作为姓名兜底，组别/编号/节目名留空，
// 由后台表格人工修正，避免一个异常文件名让整批上传失败。
func ParseAudioReviewFilename(filename string) AudioReviewNameParts {
	name := path.Base(strings.ReplaceAll(filename, "\\", "/"))
	name = strings.TrimSpace(name)
	parts := AudioReviewNameParts{OriginalFilename: name}

	base := strings.TrimSuffix(name, path.Ext(name))
	base = strings.TrimSpace(dashReplacer.Replace(base))
	segments := strings.SplitN(base, "-", 4)
	if len(segments) != 4 {
		parts.PlayerName = base
		return parts
	}

	parts.GroupName = strings.TrimSpace(segments[0])
	parts.EntryNo = strings.TrimSpace(segments[1])
	parts.PlayerName = strings.TrimSpace(segments[2])
	parts.ProgramName = trimProgramName(segments[3])
	return parts
}

// trimProgramName 去掉节目名首尾空白与书名号。
func trimProgramName(raw string) string {
	out := strings.TrimSpace(raw)
	out = strings.TrimPrefix(out, "《")
	out = strings.TrimSuffix(out, "》")
	return strings.TrimSpace(out)
}
