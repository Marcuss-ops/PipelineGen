package config

import "testing"

func TestResolvedFFprobePath(t *testing.T) {
	cases := []struct {
		name string
		cfg  ExternalConfig
		want string
	}{
		{
			name: "explicit wins",
			cfg:  ExternalConfig{FfmpegPath: "/usr/local/bin/ffmpeg", FFprobePath: "/opt/probe/ffprobe"},
			want: "/opt/probe/ffprobe",
		},
		{
			name: "derives sibling",
			cfg:  ExternalConfig{FfmpegPath: "/usr/local/bin/ffmpeg"},
			want: "/usr/local/bin/ffprobe",
		},
		{
			name: "bare ffmpeg falls back to PATH probe",
			cfg:  ExternalConfig{FfmpegPath: "ffmpeg"},
			want: "ffprobe",
		},
		{
			name: "empty config falls back to PATH probe",
			cfg:  ExternalConfig{},
			want: "ffprobe",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.ResolvedFFprobePath(); got != tc.want {
				t.Fatalf("ResolvedFFprobePath() = %q, want %q", got, tc.want)
			}
		})
	}
}
