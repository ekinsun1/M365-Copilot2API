package chathub

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestUploadAttachmentsDedupsAndCachesImageSanitizationError(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusExpectationFailed)
		_, _ = w.Write([]byte(`{"fileSanitizer":"None","result":{"value":"ImageSanitizationError","message":"Sorry, I wasn't able to respond to that."}}`))
	}))
	defer srv.Close()

	c := &Client{
		HTTPClient: srv.Client(),
		uploadURL:  srv.URL,
	}
	dataURL := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString([]byte("fake-jpeg-bytes"))
	atts := []Attachment{
		{Type: "image", URL: dataURL, MimeType: "image/*"},
		{Type: "image", URL: dataURL, MimeType: "image/*"},
		{Type: "image", URL: dataURL, MimeType: "image/*"},
	}

	if err := c.uploadAttachments(context.Background(), Account{AccessToken: "tok"}, "conv-1", atts); err != nil {
		t.Fatalf("uploadAttachments returned unexpected error: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 UploadFile call for duplicate URLs, got %d", hits.Load())
	}
	for i, a := range atts {
		if a.UploadStatus != http.StatusExpectationFailed || !strings.Contains(a.UploadError, "ImageSanitizationError") {
			t.Fatalf("att[%d] unexpected status/error: %+v", i, a)
		}
	}

	// Subsequent turn (e.g. answer phase or resume turn) hits the blocked-image cache.
	atts2 := []Attachment{{Type: "image", URL: dataURL, MimeType: "image/*"}}
	if err := c.uploadAttachments(context.Background(), Account{AccessToken: "tok"}, "conv-2", atts2); err != nil {
		t.Fatalf("second uploadAttachments returned unexpected error: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected blocked-image cache hit (still 1 HTTP request), got %d", hits.Load())
	}
	if !strings.Contains(atts2[0].UploadError, "ImageSanitizationError") {
		t.Fatalf("expected cached sanitization error on second call, got %+v", atts2[0])
	}

	arg := extractChatArg(t, chatPayload(Request{
		Text:        "解读这张图片",
		Attachments: atts2,
	}, "req-san", true))
	msg, _ := arg["message"].(map[string]any)
	if _, hasImg := msg["imageBase64"]; hasImg {
		t.Fatalf("rejected image unexpectedly embedded in imageBase64")
	}
	if rawAtts, ok := msg["attachments"].([]any); !ok || len(rawAtts) != 0 {
		t.Fatalf("expected empty active attachments when blocked, got %#v", msg["attachments"])
	}
	txt, _ := msg["text"].(string)
	if !strings.Contains(txt, "GATEWAY ATTACHMENT NOTICE") || !strings.Contains(txt, "ImageSanitizationError") || !strings.Contains(txt, "DO NOT call exec/view_image") {
		t.Fatalf("missing sanitization notice in payload text: %q", txt)
	}
}

func TestChatPayloadDeduplicatesUploadedAnnotations(t *testing.T) {
	dataURL := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString([]byte("ok-jpeg"))
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"docId":"doc-123","fileName":"photo.jpeg","fileType":".jpeg","result":{"value":"Success"}}`))
	}))
	defer srv.Close()

	c := &Client{
		HTTPClient: srv.Client(),
		uploadURL:  srv.URL,
	}
	atts := []Attachment{
		{Type: "image", URL: dataURL, MimeType: "image/*"},
		{Type: "image", URL: dataURL, MimeType: "image/*"},
	}
	if err := c.uploadAttachments(context.Background(), Account{AccessToken: "tok"}, "conv-ok", atts); err != nil {
		t.Fatalf("uploadAttachments failed: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 upload hit, got %d", hits.Load())
	}
	arg := extractChatArg(t, chatPayload(Request{
		Text:        "describe",
		Attachments: atts,
	}, "req-ok", true))
	msg, _ := arg["message"].(map[string]any)
	anns, _ := msg["messageAnnotations"].([]any)
	if len(anns) != 1 {
		t.Fatalf("expected 1 deduplicated annotation, got %d", len(anns))
	}
	txt, _ := msg["text"].(string)
	if strings.Contains(txt, "GATEWAY ATTACHMENT NOTICE") {
		t.Fatalf("unexpected attachment error notice on successful upload: %q", txt)
	}
}
