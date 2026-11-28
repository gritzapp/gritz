package model

import (
	"testing"

	"gotest.tools/v3/assert"
)

func TestAgentValidateMonogram(t *testing.T) {
	tests := []struct {
		name  string
		hue   *int32
		emoji string
		want  string
	}{
		{name: "unset"},
		{name: "hue 0", hue: new(int32(0))},
		{name: "hue 359", hue: new(int32(359))},
		{name: "hue 360", hue: new(int32(360)), want: "monogram hue 360 is not between 0 and 359"},
		{name: "negative hue", hue: new(int32(-1)), want: "monogram hue -1 is not between 0 and 359"},
		{name: "emoji", emoji: "🦊"},
		{name: "text-default emoji with selector", emoji: "❤️"},
		{name: "skin tone", emoji: "👍🏾"},
		{name: "ZWJ sequence", emoji: "👩🏽‍💻"},
		{name: "flag", emoji: "🇫🇷"},
		{name: "subdivision flag", emoji: "🏴󠁧󠁢󠁳󠁣󠁴󠁿"},
		{name: "keycap", emoji: "#️⃣"},
		{name: "letter", emoji: "A", want: `monogram emoji "A" is not a single emoji`},
		{name: "digit", emoji: "7", want: `monogram emoji "7" is not a single emoji`},
		{name: "CJK", emoji: "字", want: `monogram emoji "字" is not a single emoji`},
		{name: "letter keycap", emoji: "A⃣", want: `monogram emoji "A⃣" is not a single emoji`},
		{name: "lone regional indicator", emoji: "🇫", want: `monogram emoji "🇫" is not a single emoji`},
		{name: "two emoji", emoji: "🦊🐻", want: `monogram emoji "🦊🐻" is not a single emoji`},
		{name: "emoji and text", emoji: "🦊 fox", want: `monogram emoji "🦊 fox" is not a single emoji`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &Agent{MonogramHue: tt.hue, MonogramEmoji: tt.emoji}
			err := a.ValidateMonogram()
			if tt.want == "" {
				assert.NilError(t, err)
			} else {
				assert.Error(t, err, tt.want)
			}
		})
	}
}
