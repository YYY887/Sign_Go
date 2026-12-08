package checkin

import (
	"errors"
	"net/mail"
	"strings"
)

// ValidateSMTP checks an enabled mail configuration before it is persisted or used.
func ValidateSMTP(cfg SMTPSettings) error {
	if !cfg.Enabled {
		return nil
	}
	if cfg.Host == "" || strings.ContainsAny(cfg.Host, "\r\n ") || cfg.Port < 1 || cfg.Port > 65535 {
		return errors.New("SMTP 主机或端口无效")
	}
	if cfg.TLSMode != "tls" && cfg.TLSMode != "starttls" {
		return errors.New("SMTP TLS 模式无效")
	}
	if _, err := mail.ParseAddress(cfg.From); err != nil {
		return errors.New("发件地址无效")
	}
	return ValidateRecipients(cfg.To)
}

// ValidateRecipients checks an optional comma-separated recipient list.
func ValidateRecipients(addresses string) error {
	if strings.TrimSpace(addresses) == "" {
		return nil
	}
	for _, item := range strings.Split(addresses, ",") {
		if _, err := mail.ParseAddress(strings.TrimSpace(item)); err != nil {
			return errors.New("收件地址无效")
		}
	}
	return nil
}
