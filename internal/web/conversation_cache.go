package web

import (
	"crypto/sha256"
	"encoding/hex"
	"m365-copilot2api/internal/chathub"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type cachedConversation struct {
	ConversationID string
	SessionID      string
	Tone           string
	TurnCount      int
	MessageCount   int
	CreatedAt      time.Time
	LastUsedAt     time.Time
	SystemPrompt   string
}

type conversationCache struct {
	mu      sync.Mutex
	entries map[string]*cachedConversation
	maxAge  time.Duration
}

func convCacheDisabledByEnv() bool {
	if v := strings.TrimSpace(os.Getenv("M365_CONV_CACHE")); v != "" {
		if v == "0" || strings.EqualFold(v, "false") {
			return true
		}
	}
	if v := strings.TrimSpace(os.Getenv("M365_SESSION_TTL_MINUTES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n <= 0 {
			return true
		}
		if d, err := time.ParseDuration(v + "m"); err == nil && d <= 0 {
			return true
		}
	}
	if v := strings.TrimSpace(os.Getenv("M365_CONTEXT_TTL_MINUTES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n <= 0 {
			return true
		}
		if d, err := time.ParseDuration(v + "m"); err == nil && d <= 0 {
			return true
		}
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("M365_CLEANUP_MODE")), string(CleanupAfterResponse)) {
		return true
	}
	return false
}

func (s *Server) convCacheEnabled() bool {
	if s == nil || s.convCache == nil || convCacheDisabledByEnv() {
		return false
	}
	if s.sessionResolver != nil && (s.sessionResolver.ttl <= 0 || s.sessionResolver.contextTTL <= 0) {
		return false
	}
	return true
}

func newConversationCache() *conversationCache {
	maxAge := 2 * time.Hour
	if convCacheDisabledByEnv() {
		maxAge = 0
	} else if v := strings.TrimSpace(os.Getenv("M365_SESSION_TTL_MINUTES")); v != "" {
		if d, err := time.ParseDuration(v + "m"); err == nil && d > 0 && d < maxAge {
			maxAge = d
		}
	}
	return &conversationCache{
		entries: make(map[string]*cachedConversation),
		maxAge:  maxAge,
	}
}

func (c *conversationCache) key(accountID, model string) string {
	return accountID + "|" + model
}

func (c *conversationCache) Lookup(accountID, model string) *cachedConversation {
	if c == nil || c.maxAge <= 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry := c.entries[c.key(accountID, model)]
	if entry == nil {
		return nil
	}
	if time.Since(entry.LastUsedAt) > c.maxAge {
		delete(c.entries, c.key(accountID, model))
		return nil
	}
	return entry
}

func (c *conversationCache) Store(accountID, model string, conv *cachedConversation) {
	c.mu.Lock()
	defer c.mu.Unlock()
	conv.LastUsedAt = time.Now()
	c.entries[c.key(accountID, model)] = conv
}

func (c *conversationCache) Invalidate(accountID, model string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, c.key(accountID, model))
}

func (c *conversationCache) GC() {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for k, v := range c.entries {
		if now.Sub(v.LastUsedAt) > c.maxAge {
			delete(c.entries, k)
		}
	}
}

func (c *conversationCache) Stats() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	return map[string]any{"cached_conversations": len(c.entries)}
}

func systemPromptHash(messages []oaiMsg) string {
	for _, m := range messages {
		if m.Role == "system" || m.Role == "developer" {
			text := contentToString(m.Content)
			h := sha256.Sum256([]byte(text))
			return hex.EncodeToString(h[:])
		}
	}
	return ""
}

func extractLastUserMessage(messages []oaiMsg) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			return contentToString(messages[i].Content)
		}
	}
	return ""
}

func (s *Server) storeConvCache(accID, model string, res chathub.Result, tone string, messages []oaiMsg, reused bool) {
	if res.ConversationID == "" || !s.convCacheEnabled() {
		return
	}
	cached := s.convCache.Lookup(accID, model)
	entry := &cachedConversation{
		ConversationID: res.ConversationID,
		SessionID:      res.SessionID,
		Tone:           tone,
		MessageCount:   len(messages),
		SystemPrompt:   systemPromptHash(messages),
	}
	if cached != nil && cached.ConversationID == res.ConversationID {
		entry.TurnCount = cached.TurnCount + 1
	} else {
		entry.TurnCount = 1
	}
	s.convCache.Store(accID, model, entry)
}

func (s *Server) invalidateConvCache(accID, model string) {
	s.convCache.Invalidate(accID, model)
}
