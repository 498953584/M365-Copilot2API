package chathub

import "testing"

func TestDailyChatLimitNoticeDetection(t *testing.T) {
	cases := []struct {
		name string
		text string
		want bool
	}{
		{"daily chat limit", "You've used your daily chat limit. Please try again tomorrow.", true},
		{"case insensitive", "YOU'VE USED YOUR DAILY CHAT LIMIT. PLEASE TRY AGAIN TOMORROW.", true},
		{"ordinary answer", "I can help you plan what to do tomorrow.", false},
		{"partial daily limit notice", "You've used your daily chat limit.", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isDailyChatLimitNotice(tc.text); got != tc.want {
				t.Fatalf("isDailyChatLimitNotice(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}
