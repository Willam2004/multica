package dingtalk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/multica-ai/multica/server/internal/integrations/channel"
)

const TypeDingTalk channel.Type = "dingtalk"

type botCallback struct {
	ConversationID            string `json:"conversationId"`
	ChatbotCorpID             string `json:"chatbotCorpId"`
	ChatbotUserID             string `json:"chatbotUserId"`
	MsgID                     string `json:"msgId"`
	SenderStaffID             string `json:"senderStaffId"`
	SenderCorpID              string `json:"senderCorpId"`
	SenderID                  string `json:"senderId"`
	ConversationType          string `json:"conversationType"`
	IsInAtList                bool   `json:"isInAtList"`
	SessionWebhook            string `json:"sessionWebhook"`
	SessionWebhookExpiredTime int64  `json:"sessionWebhookExpiredTime"`
	MsgType                   string `json:"msgtype"`
	Text                      struct {
		Content string `json:"content"`
	} `json:"text"`
}

type rawEvent struct {
	AppID                     string `json:"app_id"`
	CorpID                    string `json:"corp_id,omitempty"`
	SessionWebhook            string `json:"session_webhook,omitempty"`
	SessionWebhookExpiredTime int64  `json:"session_webhook_expired_time,omitempty"`
}

type dingtalkChannel struct {
	creds      credentials
	handler    channel.InboundHandler
	stream     *streamClient
	logger     *slog.Logger
	disconnect context.CancelFunc
	mu         sync.Mutex
}

func (c *dingtalkChannel) Type() channel.Type { return TypeDingTalk }

func (c *dingtalkChannel) Connect(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	c.mu.Lock()
	c.disconnect = cancel
	c.mu.Unlock()
	defer func() {
		cancel()
		c.mu.Lock()
		c.disconnect = nil
		c.mu.Unlock()
	}()
	return c.stream.run(runCtx, c.handleCallback)
}

func (c *dingtalkChannel) Disconnect(context.Context) error {
	c.mu.Lock()
	cancel := c.disconnect
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func (c *dingtalkChannel) Send(context.Context, channel.OutboundMessage) (channel.SendResult, error) {
	return channel.SendResult{}, errors.New("dingtalk: outbound requires the callback session webhook")
}

func (c *dingtalkChannel) Capabilities() channel.Capability { return channel.CapText }

func (c *dingtalkChannel) handleCallback(ctx context.Context, callback botCallback) error {
	msg, ok := inboundFromCallback(c.creds.ClientID, callback)
	if !ok {
		return nil
	}
	if c.handler == nil {
		return errors.New("dingtalk: inbound handler is not configured")
	}
	return c.handler(ctx, msg)
}

func inboundFromCallback(appID string, callback botCallback) (channel.InboundMessage, bool) {
	if strings.TrimSpace(callback.MsgID) == "" || strings.TrimSpace(callback.ConversationID) == "" {
		return channel.InboundMessage{}, false
	}
	senderID := strings.TrimSpace(callback.SenderStaffID)
	if senderID == "" {
		senderID = strings.TrimSpace(callback.SenderID)
	}
	if senderID == "" {
		return channel.InboundMessage{}, false
	}
	chatType := channel.ChatTypeGroup
	if callback.ConversationType == "1" || strings.EqualFold(callback.ConversationType, "p2p") || strings.EqualFold(callback.ConversationType, "single") {
		chatType = channel.ChatTypeP2P
	}
	raw, _ := json.Marshal(rawEvent{
		AppID:                     appID,
		CorpID:                    callback.SenderCorpID,
		SessionWebhook:            callback.SessionWebhook,
		SessionWebhookExpiredTime: callback.SessionWebhookExpiredTime,
	})
	text := strings.TrimSpace(callback.Text.Content)
	return channel.InboundMessage{
		EventID:        callback.MsgID,
		MessageID:      callback.MsgID,
		Type:           channel.MsgTypeText,
		Text:           text,
		CommandText:    text,
		AddressedToBot: callback.IsInAtList,
		Source: channel.Source{
			ChannelType: TypeDingTalk,
			ChatID:      callback.ConversationID,
			ChatType:    chatType,
			SenderID:    senderID,
		},
		Raw: raw,
	}, true
}

type ChannelDeps struct {
	Decrypt Decrypter
	Logger  *slog.Logger
}

func RegisterDingTalk(reg *channel.Registry, deps ChannelDeps) {
	reg.Register(TypeDingTalk, newFactory(deps))
}

func newFactory(deps ChannelDeps) channel.Factory {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return func(cfg channel.Config) (channel.Channel, error) {
		creds, err := decodeCredentials(cfg.Raw, deps.Decrypt)
		if err != nil {
			return nil, err
		}
		return &dingtalkChannel{
			creds:   creds,
			handler: cfg.Handler,
			stream:  newStreamClient(creds.ClientID, creds.ClientSecret),
			logger:  logger,
		}, nil
	}
}

func decodeRaw(msg channel.InboundMessage) (rawEvent, error) {
	var raw rawEvent
	if err := json.Unmarshal(msg.Raw, &raw); err != nil {
		return rawEvent{}, fmt.Errorf("dingtalk: decode inbound raw: %w", err)
	}
	return raw, nil
}
