package main

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestDingTalkEncryptionKeyPrefersExplicitKey(t *testing.T) {
	explicit := bytes.Repeat([]byte{0x2a}, 32)
	t.Setenv("MULTICA_DINGTALK_SECRET_KEY", base64.StdEncoding.EncodeToString(explicit))
	t.Setenv("JWT_SECRET", "jwt-secret")

	got, err := dingtalkEncryptionKey()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, explicit) {
		t.Fatalf("unexpected explicit key: %x", got)
	}
}

func TestDingTalkEncryptionKeyDerivesStableDomainKey(t *testing.T) {
	t.Setenv("MULTICA_DINGTALK_SECRET_KEY", "")
	t.Setenv("JWT_SECRET", "jwt-secret")

	first, err := dingtalkEncryptionKey()
	if err != nil {
		t.Fatal(err)
	}
	second, err := dingtalkEncryptionKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 32 || !bytes.Equal(first, second) {
		t.Fatalf("expected a stable 32-byte derived key, got %x and %x", first, second)
	}
	if bytes.Equal(first, []byte("jwt-secret")) {
		t.Fatal("derived DingTalk key must not equal the JWT secret")
	}
}

func TestDingTalkEncryptionKeyRejectsInvalidExplicitKey(t *testing.T) {
	t.Setenv("MULTICA_DINGTALK_SECRET_KEY", "not-base64")
	t.Setenv("JWT_SECRET", "jwt-secret")

	if _, err := dingtalkEncryptionKey(); err == nil {
		t.Fatal("expected invalid explicit key to fail instead of falling back")
	}
}

func TestDingTalkEncryptionKeyUnavailable(t *testing.T) {
	t.Setenv("MULTICA_DINGTALK_SECRET_KEY", "")
	t.Setenv("JWT_SECRET", "")

	got, err := dingtalkEncryptionKey()
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("expected no key, got %x", got)
	}
}
