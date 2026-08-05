package dingtalk

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/integrations/channel/engine"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

type outboundQueries interface {
	GetAgentTask(context.Context, pgtype.UUID) (db.AgentTaskQueue, error)
	TaskHasChannelIngestedMessages(context.Context, pgtype.UUID) (bool, error)
	GetChannelChatSessionBindingBySession(context.Context, db.GetChannelChatSessionBindingBySessionParams) (db.ChannelChatSessionBinding, error)
}

type Outbound struct {
	q          outboundQueries
	decrypt    Decrypter
	logger     *slog.Logger
	httpClient *http.Client
}

func NewOutbound(q outboundQueries, decrypt Decrypter, logger *slog.Logger) *Outbound {
	if logger == nil {
		logger = slog.Default()
	}
	return &Outbound{q: q, decrypt: decrypt, logger: logger, httpClient: &http.Client{Timeout: 10 * time.Second}}
}

func (o *Outbound) Register(bus *events.Bus) { bus.Subscribe(protocol.EventChatDone, o.handleEvent) }

func (o *Outbound) handleEvent(event events.Event) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := o.process(ctx, event); err != nil {
		o.logger.WarnContext(ctx, "dingtalk outbound: reply failed", "chat_session_id", event.ChatSessionID, "error", err)
	}
}

func (o *Outbound) process(ctx context.Context, event events.Event) error {
	sessionID, err := util.ParseUUID(event.ChatSessionID)
	if err != nil || !sessionID.Valid {
		return nil
	}
	binding, err := o.q.GetChannelChatSessionBindingBySession(ctx, db.GetChannelChatSessionBindingBySessionParams{
		ChatSessionID: sessionID, ChannelType: string(TypeDingTalk),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	taskID, ok := chatDoneTaskID(event)
	if !ok {
		return nil
	}
	task, err := o.q.GetAgentTask(ctx, taskID)
	if err != nil {
		return err
	}
	deliver, err := engine.TaskInputIsChannelIngested(ctx, o.q, task)
	if err != nil || !deliver {
		return err
	}
	content := chatDoneContent(event.Payload)
	if content == "" {
		return nil
	}
	var cfg bindingConfig
	if err := json.Unmarshal(binding.Config, &cfg); err != nil {
		return err
	}
	if cfg.WebhookEncrypted == "" {
		return errors.New("dingtalk: chat binding has no session webhook")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(stripWhitespace(cfg.WebhookEncrypted))
	if err != nil {
		return err
	}
	webhook, err := o.decrypt(ciphertext)
	if err != nil {
		return err
	}
	if err := postWebhook(ctx, o.httpClient, string(webhook), content); err != nil {
		return fmt.Errorf("deliver DingTalk completion: %w", err)
	}
	return nil
}

func chatDoneTaskID(event events.Event) (pgtype.UUID, bool) {
	raw := event.TaskID
	if raw == "" {
		switch payload := event.Payload.(type) {
		case protocol.ChatDonePayload:
			raw = payload.TaskID
		case map[string]any:
			raw, _ = payload["task_id"].(string)
		}
	}
	id, err := util.ParseUUID(raw)
	return id, err == nil && id.Valid
}

func chatDoneContent(payload any) string {
	switch value := payload.(type) {
	case protocol.ChatDonePayload:
		return value.Content
	case map[string]any:
		content, _ := value["content"].(string)
		return content
	default:
		return ""
	}
}
