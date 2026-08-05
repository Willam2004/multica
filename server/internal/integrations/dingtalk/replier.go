package dingtalk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/integrations/channel"
	"github.com/multica-ai/multica/server/internal/integrations/channel/engine"
	"github.com/multica-ai/multica/server/internal/util"
)

type bindingMinter interface {
	Mint(context.Context, pgtype.UUID, pgtype.UUID, string) (BindingToken, error)
}

type Replier struct {
	binding    bindingMinter
	appURL     string
	logger     *slog.Logger
	httpClient *http.Client
}

func NewReplier(binding bindingMinter, appURL string, logger *slog.Logger) *Replier {
	if logger == nil {
		logger = slog.Default()
	}
	return &Replier{
		binding:    binding,
		appURL:     strings.TrimRight(strings.TrimSpace(appURL), "/"),
		logger:     logger,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (r *Replier) Reply(ctx context.Context, inst engine.ResolvedInstallation, msg channel.InboundMessage, result engine.Result) {
	var text string
	switch result.Outcome {
	case engine.OutcomeNeedsBinding:
		if r.binding == nil || r.appURL == "" {
			return
		}
		token, err := r.binding.Mint(ctx, inst.WorkspaceID, inst.ID, msg.Source.SenderID)
		if err != nil {
			r.logger.WarnContext(ctx, "dingtalk: mint binding token failed", "error", err)
			return
		}
		text = "请先将钉钉账号绑定到 Multica：" + r.appURL + "/dingtalk/bind?token=" + url.QueryEscape(token.Raw) + "\n链接 15 分钟内有效。"
	case engine.OutcomeAgentOffline:
		text = "路由智能体当前离线，消息已收到，请稍后重试。"
	case engine.OutcomeAgentArchived:
		text = "路由智能体已归档，请联系 Multica 工作区管理员。"
	case engine.OutcomeIngested:
		if result.IssueID.Valid {
			identifier := result.IssueIdentifier
			if identifier == "" {
				identifier = fmt.Sprintf("#%d", result.IssueNumber)
			}
			text = "已创建 " + identifier
			if strings.TrimSpace(result.IssueTitle) != "" {
				text += "：" + strings.TrimSpace(result.IssueTitle)
			}
		}
	}
	if text == "" {
		return
	}
	raw, err := decodeRaw(msg)
	if err != nil || raw.SessionWebhook == "" {
		return
	}
	if err := postWebhook(ctx, r.httpClient, raw.SessionWebhook, text); err != nil {
		r.logger.WarnContext(ctx, "dingtalk: outcome reply failed", "installation_id", util.UUIDToString(inst.ID), "error", err)
	}
}

func postWebhook(ctx context.Context, client *http.Client, webhook, text string) error {
	parsed, err := url.Parse(webhook)
	if err != nil || parsed.Scheme != "https" || !(parsed.Hostname() == "dingtalk.com" || strings.HasSuffix(parsed.Hostname(), ".dingtalk.com")) {
		return errors.New("dingtalk: rejected invalid session webhook host")
	}
	body, err := json.Marshal(map[string]any{"msgtype": "text", "text": map[string]string{"content": text}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhook, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("dingtalk: session webhook returned %s: %s", resp.Status, string(responseBody))
	}
	var result struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if json.Unmarshal(responseBody, &result) == nil && result.ErrCode != 0 {
		return fmt.Errorf("dingtalk: session webhook error %d: %s", result.ErrCode, result.ErrMsg)
	}
	return nil
}
