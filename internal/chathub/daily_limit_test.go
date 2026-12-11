package chathub

import (
	"strings"
	"testing"
)

func TestIsDailyChatLimitResultValue(t *testing.T) {
	positives := []string{
		"OutOfCredits",
		" outofcredits ",
		"DailyLimitExceeded",
		"DailyChatLimit",
		"DailyChatLimitExceeded",
		"MaxTurnsPerDay",
		"DailyQuotaExceeded",
		"InsufficientCredits",
	}
	for _, v := range positives {
		if !IsDailyChatLimitResultValue(v) {
			t.Errorf("IsDailyChatLimitResultValue(%q)=false, want true", v)
		}
	}
	negatives := []string{"", "Success", "Throttled", "Apology", "Offense"}
	for _, v := range negatives {
		if IsDailyChatLimitResultValue(v) {
			t.Errorf("IsDailyChatLimitResultValue(%q)=true, want false", v)
		}
	}
}

func TestIsDailyChatLimitNotice(t *testing.T) {
	positives := []string{
		"你已使用每日聊天限制。请明天再试。",
		"您已使用每日聊天限制，請明天再試。",
		"已达到今日聊天限制，请明天再试。",
		"已达到当日聊天上限，请 24 小时后再试。",
		"今日聊天次数已用完。",
		"You've used your daily chat limit. Please try again tomorrow.",
		"You have reached your daily limit for today.",
		"Conversation limit reached, try again tomorrow.",
		"OutOfCredits",
		"Sorry, you are out of credits for today.",
	}
	for _, s := range positives {
		if !IsDailyChatLimitNotice(s) {
			t.Errorf("IsDailyChatLimitNotice(%q)=false, want true", s)
		}
	}

	negatives := []string{
		"",
		"Hello! How can I help you today?",
		"Go 的 limit 和 daily quota 参数设计说明如下：",
		"This model has a daily limit of 100k tokens in documentation examples: " + strings.Repeat("word ", 120),
		"正在为您查询今天的天气情况。",
	}
	for _, s := range negatives {
		if IsDailyChatLimitNotice(s) {
			t.Errorf("IsDailyChatLimitNotice(%q)=true, want false", s)
		}
	}
}

func TestCouldBeDailyLimitPrefix(t *testing.T) {
	if !couldBeDailyLimitPrefix("你已") || !couldBeDailyLimitPrefix("你已使用") || !couldBeDailyLimitPrefix("You've used") {
		t.Fatal("expected partial canonical daily limit prefix to be held")
	}
	if couldBeDailyLimitPrefix("你好，请问有什么可以帮你") || couldBeDailyLimitPrefix("Hello world") {
		t.Fatal("ordinary greeting falsely held as daily limit prefix")
	}
}
