package dingtalk

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/multica-ai/multica/server/internal/integrations/channel"
	"github.com/multica-ai/multica/server/internal/integrations/channel/engine"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

const originDingTalkChat = "dingtalk_chat"

type Sealer func([]byte) ([]byte, error)

func NewResolverSet(q *db.Queries, pool *pgxpool.Pool, sealer Sealer, replier engine.OutboundReplier) engine.ResolverSet {
	return engine.ResolverSet{
		Installation: &installationResolver{q: q},
		Identity:     &identityResolver{q: q},
		Dedup:        &deduper{q: q},
		Session: &sessionBinder{
			session: engine.NewChatSession(q, pool, TypeDingTalk, engine.SessionTitles{
				Group: "DingTalk group chat", Direct: "DingTalk direct message", Fallback: "DingTalk chat",
			}),
			pool: pool,
			seal: sealer,
		},
		Audit:      &auditor{q: q},
		Replier:    replier,
		OriginType: originDingTalkChat,
	}
}

type installationResolver struct{ q *db.Queries }

func (r *installationResolver) ResolveInstallation(ctx context.Context, msg channel.InboundMessage) (engine.ResolvedInstallation, error) {
	raw, err := decodeRaw(msg)
	if err != nil {
		return engine.ResolvedInstallation{}, err
	}
	row, err := r.q.GetChannelInstallationByAppID(ctx, db.GetChannelInstallationByAppIDParams{
		ChannelType: string(TypeDingTalk), AppID: raw.AppID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ResolvedInstallation{}, engine.ErrInstallationNotFound
	}
	if err != nil {
		return engine.ResolvedInstallation{}, err
	}
	public := DecodePublicConfig(row.Config)
	if public.CorpID != "" && raw.CorpID != "" && public.CorpID != raw.CorpID {
		return engine.ResolvedInstallation{}, engine.ErrInstallationNotFound
	}
	return engine.ResolvedInstallation{
		ID: row.ID, WorkspaceID: row.WorkspaceID, AgentID: row.AgentID,
		InstallerUserID: row.InstallerUserID, Active: row.Status == "active", Platform: row,
	}, nil
}

type identityResolver struct{ q *db.Queries }

func (r *identityResolver) ResolveSender(ctx context.Context, inst engine.ResolvedInstallation, msg channel.InboundMessage) (engine.ResolvedIdentity, error) {
	binding, err := r.q.GetChannelUserBindingByUserID(ctx, db.GetChannelUserBindingByUserIDParams{
		InstallationID: inst.ID, ChannelUserID: msg.Source.SenderID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ResolvedIdentity{}, engine.ErrSenderUnbound
	}
	if err != nil {
		return engine.ResolvedIdentity{}, err
	}
	if _, err := r.q.GetMemberByUserAndWorkspace(ctx, db.GetMemberByUserAndWorkspaceParams{
		UserID: binding.MulticaUserID, WorkspaceID: inst.WorkspaceID,
	}); errors.Is(err, pgx.ErrNoRows) {
		return engine.ResolvedIdentity{}, engine.ErrSenderNotMember
	} else if err != nil {
		return engine.ResolvedIdentity{}, err
	}
	return engine.ResolvedIdentity{UserID: binding.MulticaUserID}, nil
}

type deduper struct{ q *db.Queries }

func (r *deduper) Claim(ctx context.Context, installationID pgtype.UUID, messageID string) (pgtype.UUID, error) {
	row, err := r.q.ClaimChannelInboundDedup(ctx, db.ClaimChannelInboundDedupParams{InstallationID: installationID, MessageID: messageID})
	if errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, engine.ErrDuplicate
	}
	if err != nil {
		return pgtype.UUID{}, err
	}
	return row.ClaimToken, nil
}

func (r *deduper) Mark(ctx context.Context, installationID pgtype.UUID, messageID string, claimToken pgtype.UUID) error {
	_, err := r.q.MarkChannelInboundDedupProcessed(ctx, db.MarkChannelInboundDedupProcessedParams{InstallationID: installationID, MessageID: messageID, ClaimToken: claimToken})
	return err
}

func (r *deduper) Release(ctx context.Context, installationID pgtype.UUID, messageID string, claimToken pgtype.UUID) error {
	_, err := r.q.ReleaseChannelInboundDedup(ctx, db.ReleaseChannelInboundDedupParams{InstallationID: installationID, MessageID: messageID, ClaimToken: claimToken})
	return err
}

type bindingConfig struct {
	ConversationID   string `json:"conversation_id"`
	WebhookEncrypted string `json:"webhook_encrypted"`
	WebhookExpiresAt int64  `json:"webhook_expires_at,omitempty"`
}

type sessionBinder struct {
	session *engine.ChatSession
	pool    *pgxpool.Pool
	seal    Sealer
}

func (r *sessionBinder) config(msg channel.InboundMessage) ([]byte, error) {
	raw, err := decodeRaw(msg)
	if err != nil {
		return nil, err
	}
	if raw.SessionWebhook == "" || r.seal == nil {
		return json.Marshal(bindingConfig{ConversationID: msg.Source.ChatID})
	}
	sealed, err := r.seal([]byte(raw.SessionWebhook))
	if err != nil {
		return nil, fmt.Errorf("dingtalk: encrypt session webhook: %w", err)
	}
	return json.Marshal(bindingConfig{
		ConversationID:   msg.Source.ChatID,
		WebhookEncrypted: base64.StdEncoding.EncodeToString(sealed),
		WebhookExpiresAt: raw.SessionWebhookExpiredTime,
	})
}

func (r *sessionBinder) EnsureSession(ctx context.Context, p engine.EnsureSessionParams) (pgtype.UUID, error) {
	config, err := r.config(p.Message)
	if err != nil {
		return pgtype.UUID{}, err
	}
	sessionID, err := r.session.EnsureSession(ctx, engine.EnsureSessionInput{
		WorkspaceID: p.Installation.WorkspaceID, AgentID: p.Installation.AgentID,
		InstallationID: p.Installation.ID, Sender: p.Sender,
		BindingKey: p.Message.Source.ChatID, BindingConfig: config, ChatType: p.Message.Source.ChatType,
	})
	if err != nil {
		return pgtype.UUID{}, err
	}
	// Session webhooks are short-lived and rotate on every inbound callback.
	// Persist the newest encrypted value even when the session already existed.
	if r.pool != nil {
		if _, err := r.pool.Exec(ctx, `UPDATE channel_chat_session_binding SET config = $2 WHERE chat_session_id = $1 AND channel_type = 'dingtalk'`, sessionID, config); err != nil {
			return pgtype.UUID{}, fmt.Errorf("dingtalk: refresh session webhook: %w", err)
		}
	}
	return sessionID, nil
}

func (r *sessionBinder) AppendMessage(ctx context.Context, p engine.AppendParams) (engine.AppendResult, error) {
	commandText := p.Message.CommandText
	if commandText == "" {
		commandText = p.Message.Text
	}
	return r.session.AppendUserMessage(ctx, engine.AppendInput{
		SessionID: p.SessionID, Sender: p.Sender, InstallationID: p.InstallationID,
		Body: p.Message.Text, CommandText: commandText, MessageID: p.Message.MessageID,
		ClaimToken: p.ClaimToken, MediaPendingSeconds: p.MediaPendingSeconds,
	})
}

func (r *sessionBinder) BindMedia(ctx context.Context, p engine.BindMediaParams) error {
	return r.session.BindMediaRefs(ctx, engine.BindMediaInput{
		MessageID: p.MessageID, SessionID: p.SessionID, WorkspaceID: p.WorkspaceID,
		Sender: p.Sender, MediaRefs: p.MediaRefs,
	})
}

type auditor struct{ q *db.Queries }

func (r *auditor) RecordDrop(ctx context.Context, installationID pgtype.UUID, msg channel.InboundMessage, reason engine.DropReason) error {
	err := r.q.RecordChannelInboundDrop(ctx, db.RecordChannelInboundDropParams{
		ChannelType: string(TypeDingTalk), EventType: "bot_message", DropReason: string(reason),
		InstallationID: installationID, ChannelChatID: nullableText(msg.Source.ChatID),
		ChannelEventID: nullableText(msg.EventID), ChannelMessageID: nullableText(msg.MessageID),
	})
	return err
}

func nullableText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}
