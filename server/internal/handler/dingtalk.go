package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/multica-ai/multica/server/internal/integrations/dingtalk"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

type DingTalkInstallationResponse struct {
	ID              string `json:"id"`
	WorkspaceID     string `json:"workspace_id"`
	AgentID         string `json:"agent_id"`
	ClientID        string `json:"client_id"`
	RobotCode       string `json:"robot_code"`
	CorpID          string `json:"corp_id"`
	DingTalkAgentID string `json:"dingtalk_agent_id"`
	InstallerUserID string `json:"installer_user_id"`
	Status          string `json:"status"`
	InstalledAt     string `json:"installed_at"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}

func dingtalkInstallationResponse(row db.ChannelInstallation) DingTalkInstallationResponse {
	public := dingtalk.DecodePublicConfig(row.Config)
	return DingTalkInstallationResponse{
		ID: uuidToString(row.ID), WorkspaceID: uuidToString(row.WorkspaceID), AgentID: uuidToString(row.AgentID),
		ClientID: public.ClientID, RobotCode: public.RobotCode, CorpID: public.CorpID, DingTalkAgentID: public.AgentID,
		InstallerUserID: uuidToString(row.InstallerUserID), Status: row.Status,
		InstalledAt: row.InstalledAt.Time.UTC().Format(time.RFC3339),
		CreatedAt:   row.CreatedAt.Time.UTC().Format(time.RFC3339), UpdatedAt: row.UpdatedAt.Time.UTC().Format(time.RFC3339),
	}
}

func (h *Handler) ListDingTalkInstallations(w http.ResponseWriter, r *http.Request) {
	if h.DingTalkInstall == nil {
		writeJSON(w, http.StatusOK, map[string]any{"installations": []DingTalkInstallationResponse{}, "configured": false})
		return
	}
	workspaceID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "workspace id")
	if !ok {
		return
	}
	rows, err := h.DingTalkInstall.ListByWorkspace(r.Context(), workspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list DingTalk installations")
		return
	}
	result := make([]DingTalkInstallationResponse, 0, len(rows))
	for _, row := range rows {
		result = append(result, dingtalkInstallationResponse(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"installations": result, "configured": true})
}

type RegisterDingTalkRequest struct {
	ClientID        string `json:"client_id"`
	ClientSecret    string `json:"client_secret"`
	RobotCode       string `json:"robot_code"`
	CorpID          string `json:"corp_id"`
	DingTalkAgentID string `json:"dingtalk_agent_id"`
}

func (h *Handler) RegisterDingTalk(w http.ResponseWriter, r *http.Request) {
	if h.DingTalkInstall == nil {
		writeError(w, http.StatusServiceUnavailable, "DingTalk integration not enabled")
		return
	}
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "workspace id")
	if !ok {
		return
	}
	agentID, ok := parseUUIDOrBadRequest(w, strings.TrimSpace(r.URL.Query().Get("agent_id")), "agent_id")
	if !ok {
		return
	}
	if _, err := h.Queries.GetAgentInWorkspace(r.Context(), db.GetAgentInWorkspaceParams{ID: agentID, WorkspaceID: workspaceID}); err != nil {
		writeError(w, http.StatusNotFound, "agent not found in this workspace")
		return
	}
	initiatorID, ok := parseUUIDOrBadRequest(w, userID, "user id")
	if !ok {
		return
	}
	var body RegisterDingTalkRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	row, err := h.DingTalkInstall.Register(r.Context(), dingtalk.RegisterParams{
		WorkspaceID: workspaceID, AgentID: agentID, InitiatorID: initiatorID,
		ClientID: body.ClientID, ClientSecret: body.ClientSecret, RobotCode: body.RobotCode,
		CorpID: body.CorpID, AgentIDCode: body.DingTalkAgentID,
	})
	if err != nil {
		switch {
		case errors.Is(err, dingtalk.ErrInvalidCredentials):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, dingtalk.ErrAppAlreadyConnected):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusBadRequest, "could not verify DingTalk Stream credentials")
		}
		return
	}
	writeJSON(w, http.StatusOK, dingtalkInstallationResponse(row))
}

func (h *Handler) RevokeDingTalkInstallation(w http.ResponseWriter, r *http.Request) {
	if h.DingTalkInstall == nil {
		writeError(w, http.StatusServiceUnavailable, "DingTalk integration not enabled")
		return
	}
	workspaceID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "workspace id")
	if !ok {
		return
	}
	installationID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "installationId"), "installation id")
	if !ok {
		return
	}
	if _, err := h.DingTalkInstall.GetInWorkspace(r.Context(), installationID, workspaceID); err != nil {
		if errors.Is(err, dingtalk.ErrInstallationNotFound) {
			writeError(w, http.StatusNotFound, "DingTalk installation not found")
		} else {
			writeError(w, http.StatusInternalServerError, "failed to load DingTalk installation")
		}
		return
	}
	if err := h.DingTalkInstall.Revoke(r.Context(), installationID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to revoke DingTalk installation")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) RedeemDingTalkBindingToken(w http.ResponseWriter, r *http.Request) {
	if h.DingTalkBindingTokens == nil {
		writeError(w, http.StatusServiceUnavailable, "DingTalk integration not enabled")
		return
	}
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	userUUID, ok := parseUUIDOrBadRequest(w, userID, "user id")
	if !ok {
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || strings.TrimSpace(body.Token) == "" {
		writeError(w, http.StatusBadRequest, "token is required")
		return
	}
	redeemed, err := h.DingTalkBindingTokens.RedeemAndBind(r.Context(), strings.TrimSpace(body.Token), userUUID)
	if err != nil {
		switch {
		case errors.Is(err, dingtalk.ErrBindingTokenInvalid):
			writeError(w, http.StatusGone, "binding token invalid or expired")
		case errors.Is(err, dingtalk.ErrBindingAlreadyAssigned):
			writeError(w, http.StatusConflict, "DingTalk user is already bound to another user")
		case errors.Is(err, dingtalk.ErrBindingNotWorkspaceMember):
			writeError(w, http.StatusForbidden, "user is not a workspace member")
		default:
			writeError(w, http.StatusInternalServerError, "failed to bind DingTalk account")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"workspace_id": uuidToString(redeemed.WorkspaceID), "installation_id": uuidToString(redeemed.InstallationID), "dingtalk_user_id": redeemed.DingTalkUserID,
	})
}
