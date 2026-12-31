package auth

import (
	"os"
	"path/filepath"
	"testing"

	"classmonitor/internal/config"
)

func TestDeliverEmailLive(t *testing.T) {
	if os.Getenv("SMTP_LIVE") != "1" {
		t.Skip("set SMTP_LIVE=1 to send one real message")
	}
	cfg, err := config.Load(filepath.Join("..", "..", "configs", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{SMTP: cfg.SMTP}
	if !s.smtpReady() {
		t.Fatal("smtp not configured")
	}
	if err := s.deliverEmailCode(s.SMTP.User, "888888"); err != nil {
		t.Fatal(err)
	}
}
