package model

// AudioReviewTokenResponse 是生成/重新生成音频审核链接的响应（API 文档 10.6）。
type AudioReviewTokenResponse struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

// AudioReviewEntry 是音频审核 H5 列表中的一条音频（API 文档 7.1）。
// 仅含姓名/节目名/音频三类信息，不含任何联系方式。
// OriginalFilename 仅在独立音频核对批次（线下批量上传）时返回。
type AudioReviewEntry struct {
	PlayerName       string `json:"player_name"`
	ProgramName      string `json:"program_name"`
	AudioURL         string `json:"audio_url"`
	UpdatedAt        string `json:"updated_at"`
	OriginalFilename string `json:"original_filename,omitempty"`
}

// AudioReviewData 是音频审核 H5 数据响应（API 文档 7.1）。
// CoverImageURL 为空时 H5 使用内置默认封面。
type AudioReviewData struct {
	EventName     string             `json:"event_name"`
	CoverImageURL string             `json:"cover_image_url,omitempty"`
	Entries       []AudioReviewEntry `json:"entries"`
}

// AdminAudioReviewSession 是后台独立音频核对批次列表项。
type AdminAudioReviewSession struct {
	ID            int64  `json:"id"`
	EventID       *int64 `json:"event_id"`
	Title         string `json:"title"`
	Token         string `json:"token"`
	Link          string `json:"link"`
	CoverImageURL string `json:"cover_image_url"`
	ItemCount     int    `json:"item_count"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

// AdminAudioReviewItem 是后台批次中的一条音频。
type AdminAudioReviewItem struct {
	ID               int64  `json:"id"`
	GroupName        string `json:"group_name"`
	EntryNo          string `json:"entry_no"`
	PlayerName       string `json:"player_name"`
	ProgramName      string `json:"program_name"`
	OriginalFilename string `json:"original_filename"`
	AudioURL         string `json:"audio_url"`
	SortOrder        int    `json:"sort_order"`
	CreatedAt        string `json:"created_at"`
}

// AdminAudioReviewSessionDetail 是后台批次详情（含全部条目）。
type AdminAudioReviewSessionDetail struct {
	AdminAudioReviewSession
	Items []AdminAudioReviewItem `json:"items"`
}

// AdminAudioReviewSessionCreateRequest 是新建批次请求体。
type AdminAudioReviewSessionCreateRequest struct {
	Title   string `json:"title" binding:"required"`
	EventID *int64 `json:"event_id"`
}

// AdminAudioReviewItemUpdateRequest 是修改条目的请求体（nil 表示不修改）。
type AdminAudioReviewItemUpdateRequest struct {
	GroupName   *string `json:"group_name"`
	EntryNo     *string `json:"entry_no"`
	PlayerName  *string `json:"player_name"`
	ProgramName *string `json:"program_name"`
	SortOrder   *int    `json:"sort_order"`
}
