package dingtalk

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/integrations/channel/engine"
	"github.com/multica-ai/multica/server/internal/util/secretbox"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

var (
	ErrInvalidCredentials   = errors.New("dingtalk: client id and client secret are required")
	ErrInstallationNotFound = errors.New("dingtalk installation not found")
	ErrAppAlreadyConnected  = errors.New("dingtalk: this application robot is already connected to another agent or workspace")
)

type InstallService struct {
	q   *db.Queries
	tx  engine.TxStarter
	box *secretbox.Box
}

func NewInstallService(q *db.Queries, tx engine.TxStarter, box *secretbox.Box) (*InstallService, error) {
	if q == nil || tx == nil || box == nil {
		return nil, errors.New("dingtalk: install service requires queries, transaction starter, and secret box")
	}
	return &InstallService{q: q, tx: tx, box: box}, nil
}

type RegisterParams struct {
	WorkspaceID  pgtype.UUID
	AgentID      pgtype.UUID
	InitiatorID  pgtype.UUID
	ClientID     string
	ClientSecret string
	RobotCode    string
	CorpID       string
	AgentIDCode  string
}

func (s *InstallService) Register(ctx context.Context, p RegisterParams) (db.ChannelInstallation, error) {
	clientID := strings.TrimSpace(p.ClientID)
	clientSecret := strings.TrimSpace(p.ClientSecret)
	if clientID == "" || clientSecret == "" {
		return db.ChannelInstallation{}, ErrInvalidCredentials
	}
	// Opening a Stream endpoint validates the credential pair without starting a
	// long-lived connection. The supervisor obtains a fresh ticket after commit.
	if _, err := newStreamClient(clientID, clientSecret).endpoint(ctx); err != nil {
		return db.ChannelInstallation{}, fmt.Errorf("verify DingTalk Stream credentials: %w", err)
	}
	sealed, err := s.box.Seal([]byte(clientSecret))
	if err != nil {
		return db.ChannelInstallation{}, fmt.Errorf("encrypt DingTalk client secret: %w", err)
	}
	configJSON, err := json.Marshal(installConfig{
		AppID:                 clientID,
		RobotCode:             strings.TrimSpace(p.RobotCode),
		CorpID:                strings.TrimSpace(p.CorpID),
		AgentID:               strings.TrimSpace(p.AgentIDCode),
		ClientSecretEncrypted: base64.StdEncoding.EncodeToString(sealed),
	})
	if err != nil {
		return db.ChannelInstallation{}, err
	}
	tx, err := s.tx.Begin(ctx)
	if err != nil {
		return db.ChannelInstallation{}, fmt.Errorf("begin DingTalk install: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)
	_, err = qtx.ReclaimDeadChannelInstallationByAppID(ctx, db.ReclaimDeadChannelInstallationByAppIDParams{
		ChannelType: string(TypeDingTalk), AppID: clientID, WorkspaceID: p.WorkspaceID, AgentID: p.AgentID,
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return db.ChannelInstallation{}, fmt.Errorf("reclaim DingTalk installation: %w", err)
	}
	row, err := qtx.UpsertChannelInstallation(ctx, db.UpsertChannelInstallationParams{
		WorkspaceID:     p.WorkspaceID,
		AgentID:         p.AgentID,
		ChannelType:     string(TypeDingTalk),
		Config:          configJSON,
		InstallerUserID: p.InitiatorID,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return db.ChannelInstallation{}, ErrAppAlreadyConnected
		}
		return db.ChannelInstallation{}, fmt.Errorf("upsert DingTalk installation: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return db.ChannelInstallation{}, fmt.Errorf("commit DingTalk installation: %w", err)
	}
	return row, nil
}

func (s *InstallService) ListByWorkspace(ctx context.Context, workspaceID pgtype.UUID) ([]db.ChannelInstallation, error) {
	return s.q.ListChannelInstallationsByWorkspace(ctx, db.ListChannelInstallationsByWorkspaceParams{
		WorkspaceID: workspaceID, ChannelType: string(TypeDingTalk),
	})
}

func (s *InstallService) GetInWorkspace(ctx context.Context, id, workspaceID pgtype.UUID) (db.ChannelInstallation, error) {
	row, err := s.q.GetChannelInstallationInWorkspace(ctx, db.GetChannelInstallationInWorkspaceParams{
		ID: id, WorkspaceID: workspaceID, ChannelType: string(TypeDingTalk),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.ChannelInstallation{}, ErrInstallationNotFound
	}
	return row, err
}

func (s *InstallService) Revoke(ctx context.Context, id pgtype.UUID) error {
	return s.q.SetChannelInstallationStatus(ctx, db.SetChannelInstallationStatusParams{ID: id, Status: "revoked"})
}
