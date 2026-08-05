package dingtalk

import (
	"context"
	"net/http"
	"testing"
)

func TestPostWebhookRejectsNonDingTalkHost(t *testing.T) {
	err := postWebhook(context.Background(), http.DefaultClient, "https://example.com/steal", "secret")
	if err == nil {
		t.Fatal("expected non-DingTalk webhook host to be rejected")
	}
}
