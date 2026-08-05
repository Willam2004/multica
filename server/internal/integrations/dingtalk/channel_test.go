package dingtalk

import (
	"testing"

	"github.com/multica-ai/multica/server/internal/integrations/channel"
)

func TestInboundFromCallbackRoutesDirectMessage(t *testing.T) {
	callback := botCallback{
		ConversationID:   "cid-1",
		MsgID:            "msg-1",
		SenderStaffID:    "staff-1",
		SenderCorpID:     "corp-1",
		ConversationType: "1",
		SessionWebhook:   "https://oapi.dingtalk.com/robot/sendBySession?session=redacted",
	}
	callback.Text.Content = "  ADA 的 Credits 查询失败  "

	got, ok := inboundFromCallback("app-1", callback)
	if !ok {
		t.Fatal("expected callback to be accepted")
	}
	if got.Source.ChannelType != TypeDingTalk || got.Source.ChatType != channel.ChatTypeP2P {
		t.Fatalf("unexpected source: %+v", got.Source)
	}
	if got.Source.SenderID != "staff-1" || got.Text != "ADA 的 Credits 查询失败" {
		t.Fatalf("unexpected translation: %+v", got)
	}
	var raw rawEvent
	decoded, err := decodeRaw(got)
	if err != nil {
		t.Fatal(err)
	}
	raw = decoded
	if raw.AppID != "app-1" || raw.CorpID != "corp-1" || raw.SessionWebhook == "" {
		t.Fatalf("unexpected raw routing: %+v", raw)
	}
}

func TestInboundFromCallbackRequiresBotAddressInGroup(t *testing.T) {
	callback := botCallback{ConversationID: "cid", MsgID: "msg", SenderStaffID: "staff", ConversationType: "2", IsInAtList: false}
	callback.Text.Content = "plain group chatter"
	got, ok := inboundFromCallback("app", callback)
	if !ok {
		t.Fatal("expected callback to be translated for the shared group filter")
	}
	if got.Source.ChatType != channel.ChatTypeGroup || got.AddressedToBot {
		t.Fatalf("unexpected group translation: %+v", got)
	}
}

func TestInboundFromCallbackRejectsMissingIdentity(t *testing.T) {
	if _, ok := inboundFromCallback("app", botCallback{ConversationID: "cid", MsgID: "msg"}); ok {
		t.Fatal("expected missing sender identity to be rejected")
	}
}
