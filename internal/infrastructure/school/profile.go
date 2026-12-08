package school

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	domain "signweb/internal/domain/checkin"
)

// Profile reads the identity fields from the same endpoint used by the iPhone app.
func (c *Client) Profile(ctx context.Context, token string) (domain.Profile, error) {
	result, err := c.request(ctx, token, "/api/auth/user", nil, nil)
	if err != nil {
		return domain.Profile{}, err
	}
	if result.Code.String() != "0" && result.Code.String() != "200" {
		return domain.Profile{}, fmt.Errorf("学校资料接口拒绝请求: %s", result.message())
	}
	var data map[string]any
	decoder := json.NewDecoder(bytes.NewReader(result.Data))
	decoder.UseNumber()
	if err := decoder.Decode(&data); err != nil || data == nil {
		return domain.Profile{}, errors.New("学校资料响应无法识别")
	}
	profile := domain.Profile{
		Nickname:  firstText(data, "userName", "nickName", "nickname", "name"),
		Number:    firstText(data, "userNumber", "studentNumber"),
		UserClass: firstText(data, "userClass", "className"),
		AvatarURL: validAvatarURL(firstText(data, "userAvatarUrl", "avatarUrl", "avatar", "headPortrait")),
	}
	if profile.Nickname == "" && profile.Number == "" && profile.AvatarURL == "" {
		return domain.Profile{}, errors.New("学校未返回头像或账号资料")
	}
	return profile, nil
}

func firstText(data map[string]any, keys ...string) string {
	for _, key := range keys {
		switch value := data[key].(type) {
		case string:
			if text := strings.TrimSpace(value); text != "" {
				return text
			}
		case json.Number:
			return value.String()
		}
	}
	return ""
}

func validAvatarURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return ""
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return ""
	}
	return parsed.String()
}
