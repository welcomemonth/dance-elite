package service

import "testing"

func TestParseAudioReviewFilename(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want AudioReviewNameParts
	}{
		{
			name: "standard",
			in:   "U11-A5-刘子涵-《卜卦》.mp3",
			want: AudioReviewNameParts{
				GroupName: "U11", EntryNo: "A5", PlayerName: "刘子涵",
				ProgramName: "卜卦", OriginalFilename: "U11-A5-刘子涵-《卜卦》.mp3",
			},
		},
		{
			name: "program contains dash",
			in:   "U13-B2-张三-《春-晓》.mp3",
			want: AudioReviewNameParts{
				GroupName: "U13", EntryNo: "B2", PlayerName: "张三",
				ProgramName: "春-晓", OriginalFilename: "U13-B2-张三-《春-晓》.mp3",
			},
		},
		{
			name: "full width dash",
			in:   "U15－C1－李四－茉莉花.mp3",
			want: AudioReviewNameParts{
				GroupName: "U15", EntryNo: "C1", PlayerName: "李四",
				ProgramName: "茉莉花", OriginalFilename: "U15－C1－李四－茉莉花.mp3",
			},
		},
		{
			name: "fallback whole name",
			in:   "随手录的音频.mp3",
			want: AudioReviewNameParts{PlayerName: "随手录的音频", OriginalFilename: "随手录的音频.mp3"},
		},
		{
			name: "path stripped",
			in:   "C:\\users\\a\\U11-A5-刘子涵-《卜卦》.mp3",
			want: AudioReviewNameParts{
				GroupName: "U11", EntryNo: "A5", PlayerName: "刘子涵",
				ProgramName: "卜卦", OriginalFilename: "U11-A5-刘子涵-《卜卦》.mp3",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseAudioReviewFilename(tc.in)
			if got != tc.want {
				t.Fatalf("ParseAudioReviewFilename(%q) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}
