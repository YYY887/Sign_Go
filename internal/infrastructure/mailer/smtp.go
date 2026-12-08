// Package mailer sends account event notifications over encrypted SMTP.
package mailer

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"signweb/internal/domain/checkin"
)

// Sender delivers an email using the saved SMTP settings.
type Sender struct{}

// Send notifies configured recipients about an account event.
func (Sender) Send(ctx context.Context, cfg checkin.SMTPSettings, event checkin.Event) (*checkin.MailContent, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	if strings.TrimSpace(cfg.To) == "" {
		return nil, errors.New("未配置收件邮箱")
	}
	if err := checkin.ValidateSMTP(cfg); err != nil {
		return nil, err
	}
	sender, _ := mail.ParseAddress(cfg.From)
	recipients := make([]string, 0)
	for _, item := range strings.Split(cfg.To, ",") {
		parsed, _ := mail.ParseAddress(strings.TrimSpace(item))
		recipients = append(recipients, parsed.Address)
	}
	message, content := composeMessage(sender.Address, recipients, event)
	address := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("连接 SMTP 失败: %w", err)
	}
	defer conn.Close()
	deadline := time.Now().Add(15 * time.Second)
	if limit, ok := ctx.Deadline(); ok && limit.Before(deadline) {
		deadline = limit
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, fmt.Errorf("设置 SMTP 超时失败: %w", err)
	}
	socket := conn
	stopCancel := context.AfterFunc(ctx, func() { _ = socket.Close() })
	defer stopCancel()
	if cfg.TLSMode == "tls" {
		secure := tls.Client(conn, &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12})
		if err := secure.HandshakeContext(ctx); err != nil {
			return nil, fmt.Errorf("SMTP TLS 握手失败: %w", err)
		}
		conn = secure
	}
	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return nil, fmt.Errorf("SMTP 会话失败: %w", err)
	}
	defer client.Close()
	if cfg.TLSMode == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return nil, errors.New("SMTP 服务器不支持 STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return nil, err
		}
	}
	if cfg.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)); err != nil {
			return nil, fmt.Errorf("SMTP 认证失败: %w", err)
		}
	}
	if err := client.Mail(sender.Address); err != nil {
		return nil, err
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return nil, err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(writer, message); err != nil {
		writer.Close()
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	// A successful DATA reply confirms delivery acceptance. QUIT only closes the session.
	_ = client.Quit()
	return &content, nil
}
