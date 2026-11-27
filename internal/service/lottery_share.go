package service

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

// lotteryShareDescMaxRunes 是微信分享描述的最大字符数，避免卡片被截断。
const lotteryShareDescMaxRunes = 100

// lotteryShareSettings 校验并规范化后台配置的分享描述与缩略图。
func lotteryShareSettings(desc, image string) (*string, *string, error) {
	desc = strings.TrimSpace(desc)
	if utf8.RuneCountInString(desc) > lotteryShareDescMaxRunes {
		return nil, nil, fmt.Errorf("分享描述不能超过 %d 个字", lotteryShareDescMaxRunes)
	}
	image, err := parseLotteryShareImage(image)
	if err != nil {
		return nil, nil, err
	}
	return trimmedPtr(desc), trimmedPtr(image), nil
}

// parseLotteryShareImage 接受 http(s) 绝对地址或以 / 开头的站内路径。
func parseLotteryShareImage(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("分享图片地址不合法")
	}
	if u.IsAbs() {
		if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "", fmt.Errorf("分享图片需为 http(s) 地址或以 / 开头的站内路径")
		}
		return raw, nil
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return raw, nil
	}
	return "", fmt.Errorf("分享图片需为 http(s) 地址或以 / 开头的站内路径")
}
