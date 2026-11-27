package model

// WechatJSSDKConfig 是公众号 wx.config 所需的 JS-SDK 签名参数。
type WechatJSSDKConfig struct {
	AppID     string `json:"app_id"`
	Timestamp int64  `json:"timestamp"`
	NonceStr  string `json:"nonce_str"`
	Signature string `json:"signature"`
}
