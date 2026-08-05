package dingtalk

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/integrations/channel/engine"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

const BindingTokenTTL = 15 * time.Minute

var (
	ErrBindingTokenInvalid       = errors.New("dingtalk: binding token invalid or expired")
	ErrBindingAlreadyAssigned    = errors.New("dingtalk: user id is already bound to a different user")
	ErrBindingNotWorkspaceMember = errors.New("dingtalk: redeemer is not a workspace member")
)

type BindingToken struct {
	Raw       string
	ExpiresAt time.Time
}
type RedeemedBindingToken struct {
	WorkspaceID, InstallationID pgtype.UUID
	DingTalkUserID              string
}

type BindingTokenService struct {
	q   *db.Queries
	tx  engine.TxStarter
	now func() time.Time
}

func NewBindingTokenService(q *db.Queries, tx engine.TxStarter) *BindingTokenService {
	return &BindingTokenService{q: q, tx: tx, now: time.Now}
}

func (s *BindingTokenService) Mint(ctx context.Context, workspaceID, installationID pgtype.UUID, userID string) (BindingToken, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return BindingToken{}, err
	}
	raw := base64.RawURLEncoding.EncodeToString(bytes)
	expiresAt := s.now().Add(BindingTokenTTL)
	if _, err := s.q.CreateChannelBindingToken(ctx, db.CreateChannelBindingTokenParams{
		TokenHash: hashToken(raw), WorkspaceID: workspaceID, InstallationID: installationID,
		ChannelType: string(TypeDingTalk), ChannelUserID: userID,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	}); err != nil {
		return BindingToken{}, fmt.Errorf("persist DingTalk binding token: %w", err)
	}
	return BindingToken{Raw: raw, ExpiresAt: expiresAt}, nil
}

func (s *BindingTokenService) RedeemAndBind(ctx context.Context, raw string, userID pgtype.UUID) (RedeemedBindingToken, error) {
	tx, err := s.tx.Begin(ctx)
	if err != nil {
		return RedeemedBindingToken{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)
	row, err := qtx.ConsumeChannelBindingToken(ctx, hashToken(raw))
	if errors.Is(err, pgx.ErrNoRows) {
		return RedeemedBindingToken{}, ErrBindingTokenInvalid
	}
	if err != nil {
		return RedeemedBindingToken{}, err
	}
	if _, err := qtx.GetMemberByUserAndWorkspace(ctx, db.GetMemberByUserAndWorkspaceParams{UserID: userID, WorkspaceID: row.WorkspaceID}); errors.Is(err, pgx.ErrNoRows) {
		return RedeemedBindingToken{}, ErrBindingNotWorkspaceMember
	} else if err != nil {
		return RedeemedBindingToken{}, err
	}
	_, err = qtx.CreateChannelUserBinding(ctx, db.CreateChannelUserBindingParams{
		WorkspaceID: row.WorkspaceID, MulticaUserID: userID, InstallationID: row.InstallationID,
		ChannelType: string(TypeDingTalk), ChannelUserID: row.ChannelUserID, Config: []byte(`{}`),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return RedeemedBindingToken{}, ErrBindingAlreadyAssigned
	}
	if err != nil {
		return RedeemedBindingToken{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RedeemedBindingToken{}, err
	}
	return RedeemedBindingToken{WorkspaceID: row.WorkspaceID, InstallationID: row.InstallationID, DingTalkUserID: row.ChannelUserID}, nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
