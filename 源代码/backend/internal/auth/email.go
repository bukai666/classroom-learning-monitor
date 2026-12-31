package auth

import (
	"crypto/rand"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"regexp"
	"strings"
	"time"
)

var emailOK = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)

func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if !emailOK.MatchString(email) || len(email) > 128 {
		return "", ErrBadEmail
	}
	return email, nil
}

func (s *Service) smtpReady() bool {
	return s.SMTP.Host != "" && s.SMTP.User != "" && s.SMTP.Password != ""
}

func randomDigits(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "123456"
	}
	out := make([]byte, n)
	for i, b := range buf {
		out[i] = '0' + b%10
	}
	return string(out)
}

// smtpLoginAuth 用于 QQ 等 465 隐式 TLS。Go 自带 PlainAuth 会把已加密连接当成未加密而拒绝。
type smtpLoginAuth struct {
	username, password string
}

func (a smtpLoginAuth) Start(_ *smtp.ServerInfo) (string, []byte, error) {
	return "LOGIN", nil, nil
}

func (a smtpLoginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch {
	case strings.Contains(strings.ToLower(string(fromServer)), "username"):
		return []byte(a.username), nil
	case strings.Contains(strings.ToLower(string(fromServer)), "password"):
		return []byte(a.password), nil
	default:
		return nil, fmt.Errorf("unexpected AUTH LOGIN challenge")
	}
}

func (s *Service) deliverEmailCode(to, code string) error {
	if !s.smtpReady() {
		return nil
	}
	from := s.SMTP.From
	if from == "" {
		from = s.SMTP.User
	}
	port := s.SMTP.Port
	if port == 0 {
		port = 465
	}
	body := strings.Join([]string{
		"From: " + from,
		"To: " + to,
		"Subject: =?UTF-8?B?6K+V6K+B56CB77ya6K++5aCC5a2m5oOF55uR5o6n?=",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		"你的验证码是 " + code + "，5 分钟内有效。若非本人操作请忽略。",
		"",
	}, "\r\n")
	addr := net.JoinHostPort(s.SMTP.Host, fmt.Sprintf("%d", port))
	auth := smtpLoginAuth{username: s.SMTP.User, password: s.SMTP.Password}
	if port == 465 {
		tlsCfg := &tls.Config{ServerName: s.SMTP.Host, MinVersion: tls.VersionTLS12}
		d := &net.Dialer{Timeout: 12 * time.Second}
		conn, err := tls.DialWithDialer(d, "tcp", addr, tlsCfg)
		if err != nil {
			return err
		}
		defer conn.Close()
		c, err := smtp.NewClient(conn, s.SMTP.Host)
		if err != nil {
			return err
		}
		defer c.Close()
		if err := c.Hello("localhost"); err != nil {
			return err
		}
		if err := c.Auth(auth); err != nil {
			return err
		}
		if err := c.Mail(from); err != nil {
			return err
		}
		if err := c.Rcpt(to); err != nil {
			return err
		}
		w, err := c.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(body)); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		return c.Quit()
	}
	return smtp.SendMail(addr, smtp.PlainAuth("", s.SMTP.User, s.SMTP.Password, s.SMTP.Host), from, []string{to}, []byte(body))
}
