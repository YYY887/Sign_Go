package checkin

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"

	auth "signweb/internal/domain/auth"
	domain "signweb/internal/domain/checkin"
)

// AdminCredentials returns the configured email and password hash to the login boundary.
func (s *Service) AdminCredentials() (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Settings.AdminEmail, s.state.Settings.AdminPasswordHash
}

// AdminSessionVersion identifies the currently valid generation of login tokens.
func (s *Service) AdminSessionVersion() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Settings.AdminSessionVersion
}

// UpdateAdmin persists an administrator email and optionally rotates the password.
func (s *Service) UpdateAdmin(email, newPassword string) error {
	email = strings.TrimSpace(email)
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || strings.ContainsAny(email, " \t,;") {
		return errors.New("管理员邮箱格式无效")
	}
	if newPassword != "" && (len(newPassword) < 10 || len(newPassword) > 1024) {
		return errors.New("新密码长度须为 10 到 1024 个字符")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	hash := s.state.Settings.AdminPasswordHash
	if newPassword != "" {
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			return err
		}
		hash, err = auth.HashPassword(newPassword, salt)
		if err != nil {
			return err
		}
	}
	next := s.copyState()
	next.Settings.AdminEmail = email
	next.Settings.AdminPasswordHash = hash
	version := make([]byte, 16)
	if _, err := rand.Read(version); err != nil {
		return err
	}
	next.Settings.AdminSessionVersion = hex.EncodeToString(version)
	s.addEvent(&next, domain.Account{ID: "system", Name: "系统"}, "管理员设置", true, "管理员登录信息已更新")
	if err := s.persist(next); err != nil {
		return err
	}
	s.logger.Info("管理员设置已更新", "password_changed", newPassword != "")
	return nil
}
