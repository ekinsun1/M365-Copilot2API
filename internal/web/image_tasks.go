package web

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Asynchronous image tasks.
//
// A single Flux generation regularly runs longer than the ~100 s a Cloudflare
// edge will wait, so a synchronous POST /v1/images/generations through the
// public hostname dies with a 504 while the origin is still working. These
// endpoints let a client create a task, get an id back immediately, and poll a
// short request until the image is ready.
//
// The worker re-enters the existing synchronous handler over loopback: that
// keeps one implementation of the generation path (account routing, timeout,
// file storage) and avoids a second, drifting copy.

type imageTaskRecord struct {
	ID      string          `json:"id"`
	Status  string          `json:"status"`
	Created int64           `json:"created"`
	Model   string          `json:"model,omitempty"`
	Prompt  string          `json:"prompt,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	Error   string          `json:"error,omitempty"`
}

var (
	imageTasksMu   sync.Mutex
	imageTasks     = map[string]*imageTaskRecord{}
	imageTaskOrder []string
	imageTaskLimit = 200
)

func newImageTaskID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "task_" + time.Now().Format("20060102150405")
	}
	return "task_" + hex.EncodeToString(b)
}

func imageTaskPruneLocked() {
	for len(imageTaskOrder) > imageTaskLimit {
		oldest := imageTaskOrder[0]
		imageTaskOrder = imageTaskOrder[1:]
		delete(imageTasks, oldest)
	}
}

func loopbackBaseURL() string {
	addr := strings.TrimSpace(os.Getenv("M365_LISTEN"))
	if addr == "" {
		addr = "0.0.0.0:4141"
	}
	_, port, ok := strings.Cut(addr, ":")
	if !ok || port == "" {
		port = "4141"
	}
	return "http://127.0.0.1:" + port
}

func (s *Server) createImageTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeOpenAIError(w, http.StatusMethodNotAllowed, "invalid_request_error", "method not allowed")
		return
	}
	var b imageGenerationRequest
	r.Body = http.MaxBytesReader(w, r.Body, maxImageEditRequestBytes)
	if json.NewDecoder(r.Body).Decode(&b) != nil || strings.TrimSpace(b.Prompt) == "" {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "prompt is required")
		return
	}
	auth := r.Header.Get("Authorization")
	apiKey := r.Header.Get("X-API-Key")
	// The worker re-enters the sync handler over loopback, where r.Host is
	// 127.0.0.1:4141 — image URLs would then point at a host the caller cannot
	// reach. Carry the public host/proto through so the generated links stay
	// externally usable.
	publicHost := firstNonEmpty(r.Header.Get("X-Forwarded-Host"), r.Host)
	publicProto := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")))
	if publicProto == "" {
		if r.TLS != nil {
			publicProto = "https"
		} else {
			publicProto = "http"
		}
	}

	id := newImageTaskID()
	rec := &imageTaskRecord{ID: id, Status: "queued", Created: time.Now().Unix(), Model: b.Model, Prompt: b.Prompt}
	imageTasksMu.Lock()
	imageTasks[id] = rec
	imageTaskOrder = append(imageTaskOrder, id)
	imageTaskPruneLocked()
	imageTasksMu.Unlock()

	// Give the caller the same shape muse and friends use: id + status.
	go s.runImageTask(id, b, auth, apiKey, publicHost, publicProto)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id": id, "task_id": id, "object": "image.task",
		"status": "queued", "created": rec.Created,
	})
}

func (s *Server) runImageTask(id string, b imageGenerationRequest, auth, apiKey, publicHost, publicProto string) {
	setStatus := func(status string, data json.RawMessage, errMsg string) {
		imageTasksMu.Lock()
		if rec, ok := imageTasks[id]; ok {
			rec.Status = status
			rec.Data = data
			rec.Error = errMsg
		}
		imageTasksMu.Unlock()
	}
	setStatus("processing", nil, "")

	timeout := time.Duration(s.settings.get().ImageTimeoutSeconds) * time.Second
	if timeout < 300*time.Second {
		// The synchronous handler caps its own upstream call at
		// ImageTimeoutSeconds; the task wrapper must outlive that cap plus the
		// response transfer, or it would report a timeout it caused itself.
		timeout = 300 * time.Second
	}
	timeout += 60 * time.Second

	body, err := json.Marshal(b)
	if err != nil {
		setStatus("failed", nil, "cannot encode request: "+err.Error())
		return
	}
	url := loopbackBaseURL() + "/v1/images/generations"
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		setStatus("failed", nil, err.Error())
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if publicHost != "" {
		req.Host = publicHost
		req.Header.Set("X-Forwarded-Host", publicHost)
	}
	if publicProto != "" {
		req.Header.Set("X-Forwarded-Proto", publicProto)
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[image-task] id=%s generation failed: %v", id, err)
		setStatus("failed", nil, err.Error())
		return
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if readErr != nil {
		setStatus("failed", nil, "read response: "+readErr.Error())
		return
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 400 {
			msg = msg[:400]
		}
		log.Printf("[image-task] id=%s upstream status=%d", id, resp.StatusCode)
		setStatus("failed", nil, "upstream status "+http.StatusText(resp.StatusCode)+": "+msg)
		return
	}
	log.Printf("[image-task] id=%s completed bytes=%d", id, len(raw))
	setStatus("completed", json.RawMessage(raw), "")
}

func (s *Server) getImageTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeOpenAIError(w, http.StatusMethodNotAllowed, "invalid_request_error", "method not allowed")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/images/tasks/")
	id = strings.Trim(id, "/")
	imageTasksMu.Lock()
	rec, ok := imageTasks[id]
	var snapshot imageTaskRecord
	if ok {
		snapshot = *rec
	}
	imageTasksMu.Unlock()
	if !ok {
		writeOpenAIError(w, http.StatusNotFound, "not_found_error", "image task not found")
		return
	}
	out := map[string]any{
		"id": snapshot.ID, "task_id": snapshot.ID, "object": "image.task",
		"status": snapshot.Status, "created": snapshot.Created,
	}
	if snapshot.Model != "" {
		out["model"] = snapshot.Model
	}
	if snapshot.Error != "" {
		out["error"] = map[string]any{"message": snapshot.Error, "type": "provider_error"}
	}
	if len(snapshot.Data) > 0 {
		var payload map[string]any
		if json.Unmarshal(snapshot.Data, &payload) == nil {
			for k, v := range payload {
				out[k] = v
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
