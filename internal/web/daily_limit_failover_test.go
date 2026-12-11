package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"m365-copilot2api/internal/chathub"
)

func TestDailyChatLimitErrorClassification(t *testing.T) {
	err := chathub.ErrDailyChatLimit
	if got := ClassifyError(err); got != CategoryDailyChatLimit {
		t.Fatalf("ClassifyError=%q, want %q", got, CategoryDailyChatLimit)
	}
	if !IsRateLimited(err) {
		t.Fatal("IsRateLimited must report true for ErrDailyChatLimit")
	}
	if !isThrottledForFailover(err) {
		t.Fatal("isThrottledForFailover must report true for ErrDailyChatLimit")
	}
	if got := upstreamStatus(err); got != http.StatusTooManyRequests {
		t.Fatalf("upstreamStatus=%d, want 429", got)
	}
	if got := streamErrorCode(err); got != "rate_limit_exceeded" {
		t.Fatalf("streamErrorCode=%q, want rate_limit_exceeded", got)
	}
}

func TestAccountHealthDailyCooldownPersistenceAndAutoRelease(t *testing.T) {
	dir := t.TempDir()
	persistFile := filepath.Join(dir, "account-cooldowns.json")

	hours := 6
	h := newAccountHealthWithConfig(persistFile, func() time.Duration {
		return time.Duration(hours) * time.Hour
	})

	h.MarkFailure("acc-1", chathub.ErrDailyChatLimit, 30*time.Second)
	if h.Available("acc-1") {
		t.Fatal("daily-limited account must not be available")
	}
	if !h.DailyLimited("acc-1") || !h.RateLimited("acc-1") {
		t.Fatalf("expected DailyLimited & RateLimited to be true: daily=%t rate=%t", h.DailyLimited("acc-1"), h.RateLimited("acc-1"))
	}
	until, ok := h.CooldownUntil("acc-1")
	if !ok {
		t.Fatal("expected cooldownUntil to be recorded")
	}
	if rem := time.Until(until); rem < 5*time.Hour+55*time.Minute || rem > 6*time.Hour+time.Minute {
		t.Fatalf("cooldown duration=%v, want ~6h", rem)
	}

	// Simulate restart: load from the same persisted file.
	h2 := newAccountHealthWithConfig(persistFile, func() time.Duration { return 12 * time.Hour })
	if h2.Available("acc-1") {
		t.Fatal("reloaded server must preserve active daily cooldown")
	}
	if !h2.DailyLimited("acc-1") {
		t.Fatal("reloaded server must preserve DailyLimited flag")
	}

	// Single-account manual clear must release acc-1 while preserving acc-2.
	h2.MarkFailure("acc-2", chathub.ErrDailyChatLimit, 30*time.Second)
	h2.ClearCooldown("acc-1")
	if !h2.Available("acc-1") || h2.DailyLimited("acc-1") {
		t.Fatal("ClearCooldown must release acc-1")
	}
	if h2.Available("acc-2") || !h2.DailyLimited("acc-2") {
		t.Fatal("ClearCooldown(acc-1) must not disturb acc-2")
	}

	// Simulate an already-expired persisted entry -> auto-released on check.
	h2.mu.Lock()
	h2.cooldown["acc-2"] = time.Now().Add(-time.Minute)
	h2.mu.Unlock()
	if !h2.Available("acc-2") {
		t.Fatal("expired daily cooldown must auto-release on check")
	}
	if h2.DailyLimited("acc-2") {
		t.Fatal("expired daily cooldown must clear DailyLimited flag")
	}

	// Snapshot must report dailyLimited for active entries.
	h2.MarkFailure("acc-3", chathub.ErrDailyChatLimit, 30*time.Second)
	snap := h2.Snapshot()
	if snap["acc-3"] == nil || snap["acc-3"]["dailyLimited"] != true {
		t.Fatalf("snapshot missing dailyLimited=true: %#v", snap["acc-3"])
	}
	h2.ClearAllCooldowns()
	if !h2.Available("acc-3") {
		t.Fatal("ClearAllCooldowns must release acc-3")
	}
}

func TestDailyLimitCooldownHoursValidation(t *testing.T) {
	cfg := defaultRuntimeSettings()
	if cfg.DailyLimitCooldownHours != 12 {
		t.Fatalf("default DailyLimitCooldownHours=%d, want 12", cfg.DailyLimitCooldownHours)
	}
	cfg.DailyLimitCooldownHours = 0
	if err := validateSettings(cfg); err == nil {
		t.Fatal("accepted DailyLimitCooldownHours=0")
	}
	cfg.DailyLimitCooldownHours = 49
	if err := validateSettings(cfg); err == nil {
		t.Fatal("accepted DailyLimitCooldownHours=49")
	}
	cfg.DailyLimitCooldownHours = 24
	if err := validateSettings(cfg); err != nil {
		t.Fatalf("rejected valid DailyLimitCooldownHours=24: %v", err)
	}
	if d := dailyLimitCooldownFromSettings(cfg); d != 24*time.Hour {
		t.Fatalf("dailyLimitCooldownFromSettings=%v, want 24h", d)
	}
	var nilServer *Server
	if d := nilServer.getDailyLimitCooldown(); d != 12*time.Hour {
		t.Fatalf("nil Server.getDailyLimitCooldown=%v, want 12h", d)
	}
}

func TestClearCooldownEndpointSingleAndAll(t *testing.T) {
	pool := newAccountHealth()
	pool.MarkFailure("acc-1", chathub.ErrDailyChatLimit, 30*time.Second)
	pool.MarkFailure("acc-2", chathub.ErrDailyChatLimit, 30*time.Second)
	s := &Server{accountPool: pool}

	// Single account clear
	req1 := httptest.NewRequest(http.MethodPost, "/api/accounts/clear-cooldown", strings.NewReader(`{"id":"acc-1"}`))
	w1 := httptest.NewRecorder()
	s.clearCooldown(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w1.Code, w1.Body.String())
	}
	var resp1 map[string]any
	if err := json.Unmarshal(w1.Body.Bytes(), &resp1); err != nil || resp1["id"] != "acc-1" {
		t.Fatalf("unexpected response: %s err=%v", w1.Body.String(), err)
	}
	if !pool.Available("acc-1") {
		t.Fatal("acc-1 should be cleared")
	}
	if pool.Available("acc-2") {
		t.Fatal("acc-2 should remain in cooldown")
	}

	// Clear all when no ID passed
	req2 := httptest.NewRequest(http.MethodPost, "/api/accounts/clear-cooldown", nil)
	w2 := httptest.NewRecorder()
	s.clearCooldown(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w2.Code, w2.Body.String())
	}
	if !pool.Available("acc-2") {
		t.Fatal("acc-2 should be cleared after global clearCooldown")
	}
}
