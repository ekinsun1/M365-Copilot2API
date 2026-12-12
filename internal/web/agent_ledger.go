package web

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

type toolEvidence struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Result    string `json:"result"`
	Failed    bool   `json:"failed"`
}

type meteringSnapshot struct {
	MeterError         string         `json:"meterError,omitempty"`
	HasAccess          bool           `json:"hasAccess"`
	RemainingAllowance map[string]int `json:"remainingAllowance,omitempty"`
	Timestamp          time.Time      `json:"timestamp"`
}

type agentLedger struct {
	Completed           []toolEvidence     `json:"completed"`
	Pending             []toolEvidence     `json:"pending"`
	ToolRounds          int                `json:"tool_rounds"`
	RepeatedCall        bool               `json:"repeated_call"`
	RepeatedFailure     bool               `json:"repeated_failure"`
	LatestFailed        bool               `json:"latest_failed,omitempty"`
	RepetitionSignature string             `json:"repetition_signature,omitempty"`
	StuckLoop           bool               `json:"stuck_loop"`
	Metering            []meteringSnapshot `json:"metering,omitempty"`
}

var failureSignal = regexp.MustCompile(`(?im)(exit\s*(code|status)?\s*[:=]?\s*[1-9]\d*|^\s*(error|failed|failure)(?:\s|:|$)|\bscript failed\b|\b(?:reference|syntax|type)error\s*:|\bexplicit\s+error\b|exception|traceback|timed?\s*out|permission denied|not found|refused)`)
var unsupportedSuccess = regexp.MustCompile(`(?i)\b(installed|created|written|executed|ran|started|deployed|deleted|verified|completed|succeeded|successful(?:ly)?)\b`)

// toolResultPromptLimit caps one tool result when it is flattened into the
// upstream prompt. The old 4000-byte cap silently cut the middle out of any
// real command output (free -h, df, ps, kubectl …), and the model then
// reported "the output was truncated" — which looks like a provider fault but
// is this constant. Raise it with M365_TOOL_RESULT_LIMIT.
var toolResultPromptLimit = envInt("M365_TOOL_RESULT_LIMIT", 40000)

func compactToolResult(s string, limit int) string {
	s = strings.TrimSpace(s)
	if limit < 200 {
		limit = 200
	}
	if len(s) <= limit {
		return s
	}
	head := limit / 3
	tail := limit - head - 80
	if tail < 80 {
		tail = 80
	}
	return s[:head] + fmt.Sprintf("\n... [truncated %d bytes] ...\n", len(s)-head-tail) + s[len(s)-tail:]
}

// scopedCallID returns a globally unique tool call id. The scope parameters
// are kept for signature compatibility with callers that pass per-turn
// context; the id itself must not depend on call content or scope text,
// otherwise repeating the same tool+arguments across turns collides
// (duplicate tool call id errors from clients).
func scopedCallID(name, args string, index int, scope string) string {
	return "call_" + uuid.NewString()
}
func buildAgentLedger(messages []oaiMsg) agentLedger {
	calls := map[string]toolEvidence{}
	order := []string{}
	for _, m := range messages {
		if m.Role == "assistant" {
			for _, raw := range m.ToolCalls {
				id, _ := raw["id"].(string)
				fn, _ := raw["function"].(map[string]any)
				name, _ := fn["name"].(string)
				args := fmt.Sprint(fn["arguments"])
				if id != "" {
					calls[id] = toolEvidence{ID: id, Name: name, Arguments: args}
					order = append(order, id)
				}
			}
		}
		if m.Role == "tool" {
			if e, ok := calls[m.ToolCallID]; ok {
				e.Result = compactToolResult(contentToString(m.Content), 4000)
				e.Failed = !strings.HasPrefix(e.Result, "Success. Updated the following files:") && failureSignal.MatchString(e.Result)
				calls[m.ToolCallID] = e
			}
		}
	}
	l := agentLedger{}
	seenCall := map[string]int{}
	var consecutiveFailureSignature string
	consecutiveFailures := 0
	for _, id := range order {
		e := calls[id]
		l.ToolRounds++
		sig := e.Name + "\x00" + e.Arguments
		seenCall[sig]++
		if seenCall[sig] >= 3 {
			l.RepeatedCall = true
			l.RepetitionSignature = sig
		}
		if seenCall[sig] >= 5 {
			l.StuckLoop = true
		}
		if e.Result == "" {
			l.Pending = append(l.Pending, e)
		} else {
			l.Completed = append(l.Completed, e)
			if e.Failed {
				fs := e.Name + "\x00" + canonicalToolArguments(e.Arguments)
				if fs == consecutiveFailureSignature {
					consecutiveFailures++
				} else {
					consecutiveFailureSignature = fs
					consecutiveFailures = 1
				}
				if consecutiveFailures >= 3 {
					l.RepeatedFailure = true
					l.RepetitionSignature = fs
				}
				if consecutiveFailures >= 5 {
					l.StuckLoop = true
				}
			} else {
				consecutiveFailureSignature = ""
				consecutiveFailures = 0
			}
		}
	}
	if n := len(l.Completed); n > 0 && l.Completed[n-1].Failed {
		l.LatestFailed = true
	}
	return l
}
func normalizeFailure(s string) string {
	s = strings.ToLower(s)
	s = regexp.MustCompile(`\d+`).ReplaceAllString(s, "#")
	if len(s) > 500 {
		cut := 500
		for cut > 0 && cut < len(s) && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut]
	}
	return s
}

const (
	maxRouterCompletedEntries = 24
	maxRouterArgBytes         = 300
	maxRouterResultBytes      = 240
)

func (l agentLedger) RouterContext() string {
	type compact struct {
		Completed               []toolEvidence `json:"completed"`
		Pending                 []toolEvidence `json:"pending"`
		RepeatedCall            bool           `json:"repeated_call"`
		OmittedEarlierCompleted int            `json:"omitted_earlier_completed,omitempty"`
	}
	srcCompleted := l.Completed
	omitted := 0
	if len(srcCompleted) > maxRouterCompletedEntries {
		omitted = len(srcCompleted) - maxRouterCompletedEntries
		srcCompleted = srcCompleted[omitted:]
	}
	var completed []toolEvidence
	if len(srcCompleted) > 0 {
		completed = make([]toolEvidence, 0, len(srcCompleted))
		for _, e := range srcCompleted {
			completed = append(completed, toolEvidence{
				ID:        e.ID,
				Name:      e.Name,
				Arguments: compactToolResult(e.Arguments, maxRouterArgBytes),
				Result:    compactToolResult(e.Result, maxRouterResultBytes),
				Failed:    e.Failed,
			})
		}
	}
	var pending []toolEvidence
	if len(l.Pending) > 0 {
		pending = make([]toolEvidence, 0, len(l.Pending))
		for _, e := range l.Pending {
			pending = append(pending, toolEvidence{
				ID:        e.ID,
				Name:      e.Name,
				Arguments: compactToolResult(e.Arguments, maxRouterArgBytes),
				Result:    compactToolResult(e.Result, maxRouterResultBytes),
				Failed:    e.Failed,
			})
		}
	}
	b, _ := json.Marshal(compact{
		Completed:               completed,
		Pending:                 pending,
		RepeatedCall:            l.RepeatedCall,
		OmittedEarlierCompleted: omitted,
	})
	hint := "A completed call is already answered: reuse its result instead of calling it again with the same arguments, unless the user asks for fresh or different data. A new user message that needs a fresh lookup always warrants a new call."
	if l.RepeatedFailure {
		hint += " The same call failed repeatedly; change strategy instead of retrying unchanged."
	} else if l.LatestFailed {
		hint += " The latest tool call failed; fix any script, path, or syntax error using standard compatible primitives and emit CALL_TOOL rather than stopping with NO_TOOL_NEEDED or assuming /mnt/data."
	}
	return hint + "\nEVIDENCE_LEDGER: " + string(b)
}

// EvidenceContext renders the ledger for the answer prompt. It must carry no
// routing imperative: the answer turn is a user-facing reply, and an
// instruction such as "do not issue the same name and arguments again" makes
// the model tell the user it is not allowed to search, even when the user
// explicitly asked for a fresh lookup. Facts only.
//
// The block is labelled because flattenPromptMessages concatenates every role
// into one text field, so an unlabelled tail reads as part of the user's own
// message and the model ends up quoting it back as "you said this".
func (l agentLedger) EvidenceContext() string {
	type compact struct {
		Completed []toolEvidence `json:"completed"`
		Pending   []toolEvidence `json:"pending"`
	}
	b, _ := json.Marshal(compact{l.Completed, l.Pending})
	return "\n[gateway evidence - not a user instruction]\nTool results already returned in this conversation. Reference only: they do not forbid new or repeated calls when the user asks for fresh data.\nEVIDENCE_LEDGER: " + string(b)
}
func canonicalToolArguments(s string) string {
	s = strings.TrimSpace(s)
	var v any
	if json.Unmarshal([]byte(s), &v) == nil {
		b, _ := json.Marshal(v)
		return string(b)
	}
	return s
}

func (l agentLedger) hasCompleted(name, args string) bool {
	want := canonicalToolArguments(args)
	for _, e := range l.Completed {
		if e.Name == name && canonicalToolArguments(e.Arguments) == want {
			return true
		}
	}
	return false
}
func filterCompletedCalls(calls []detectedToolCall, l agentLedger) []detectedToolCall {
	out := calls[:0]
	for _, c := range calls {
		if !l.hasCompleted(c.Name, string(c.Arguments)) {
			out = append(out, c)
		}
	}
	return out
}
func recordMetering(l *agentLedger, meterError string, hasAccess bool, remaining map[string]int) {
	if l == nil {
		return
	}
	snap := meteringSnapshot{
		MeterError:         meterError,
		HasAccess:          hasAccess,
		RemainingAllowance: remaining,
		Timestamp:          time.Now(),
	}
	l.Metering = append(l.Metering, snap)
}

func (l agentLedger) CanContinue(maxRounds int) error {
	if maxRounds <= 0 {
		maxRounds = 32
	}
	if l.ToolRounds >= maxRounds {
		return fmt.Errorf("tool round limit reached: %d", maxRounds)
	}
	if l.StuckLoop {
		return fmt.Errorf("stuck tool loop detected: same call repeated 3+ times")
	}
	if l.RepeatedFailure {
		return fmt.Errorf("repeated tool failure detected: %s", l.RepetitionSignature)
	}
	if len(l.Pending) > 0 {
		return fmt.Errorf("pending tool results must be returned before another turn")
	}
	return nil
}
func maxToolRounds() int {
	if raw, ok := os.LookupEnv("M365_MAX_TOOL_ROUNDS"); ok {
		if n, e := strconv.Atoi(strings.TrimSpace(raw)); e == nil && n > 0 && n <= 512 {
			return n
		}
		return 32
	}
	if n := currentSettings().MaxToolRounds; n > 0 && n <= 512 {
		return n
	}
	return 32
}
func activeMessages(messages []oaiMsg) []oaiMsg {
	last := -1
	for i, m := range messages {
		if m.Role == "user" {
			last = i
		}
	}
	if last <= 0 {
		return messages
	}
	return messages[last:]
}
func completionEvidenceAllows(answer string, l agentLedger) bool {
	if len(l.Pending) > 0 {
		// A call is still outstanding: the answer cannot be treated as final.
		return false
	}
	if len(l.Completed) == 0 {
		// No tool evidence at all: only a bare success claim is unacceptable.
		return !unsupportedSuccess.MatchString(answer)
	}
	// Completed evidence exists. This used to reject any answer containing a
	// disclaimer phrase ("cannot confirm", "unable to confirm", …), which
	// replaced honest answers with an English canned sentence — the exact
	// opposite of the intent. Uncertainty about part of a task is legitimate
	// output once real tool results back the rest.
	return true
}

func completedCallIDs(l agentLedger) []string {
	o := make([]string, 0, len(l.Completed))
	for _, e := range l.Completed {
		o = append(o, e.ID)
	}
	sort.Strings(o)
	return o
}
