// Package dingtalk implements the DingTalk application-bot Stream adapter for
// the channel-agnostic integration engine.
package dingtalk

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type installConfig struct {
	AppID                 string `json:"app_id"`
	RobotCode             string `json:"robot_code,omitempty"`
	CorpID                string `json:"corp_id,omitempty"`
	AgentID               string `json:"agent_id,omitempty"`
	ClientSecretEncrypted string `json:"client_secret_encrypted"`
}

type credentials struct {
	ClientID     string
	ClientSecret string
	RobotCode    string
	CorpID       string
	AgentID      string
}

type Decrypter func(ciphertext []byte) ([]byte, error)

func decodeCredentials(raw json.RawMessage, decrypt Decrypter) (credentials, error) {
	var cfg installConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return credentials{}, fmt.Errorf("dingtalk: decode installation config: %w", err)
	}
	if strings.TrimSpace(cfg.AppID) == "" {
		return credentials{}, errors.New("dingtalk: installation has no client id")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(stripWhitespace(cfg.ClientSecretEncrypted))
	if err != nil {
		return credentials{}, fmt.Errorf("dingtalk: decode client secret: %w", err)
	}
	if decrypt == nil {
		return credentials{}, errors.New("dingtalk: client secret decrypter is not configured")
	}
	plaintext, err := decrypt(ciphertext)
	if err != nil {
		return credentials{}, fmt.Errorf("dingtalk: decrypt client secret: %w", err)
	}
	return credentials{
		ClientID:     cfg.AppID,
		ClientSecret: string(plaintext),
		RobotCode:    cfg.RobotCode,
		CorpID:       cfg.CorpID,
		AgentID:      cfg.AgentID,
	}, nil
}

type PublicConfig struct {
	ClientID  string
	RobotCode string
	CorpID    string
	AgentID   string
}

func DecodePublicConfig(raw json.RawMessage) PublicConfig {
	var cfg installConfig
	_ = json.Unmarshal(raw, &cfg)
	return PublicConfig{ClientID: cfg.AppID, RobotCode: cfg.RobotCode, CorpID: cfg.CorpID, AgentID: cfg.AgentID}
}

func stripWhitespace(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r':
			return -1
		default:
			return r
		}
	}, s)
}
