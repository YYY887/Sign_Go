// Package school implements the school's check-in HTTP protocol.
package school

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	domain "signweb/internal/domain/checkin"
)

const userAgent = "Mozilla/5.0 (iPhone; CPU iPhone OS 27_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 MicroMessenger/8.0.79 NetType/WIFI Language/zh_CN"

// Client calls the configured school API.
type Client struct {
	base string
	http *http.Client
	now  func() time.Time
}

// NewClient creates a client with request timeout and redirects disabled.
func NewClient(base string) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	return &Client{base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: 15 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, now: time.Now}
}

type response struct {
	Code    json.Number     `json:"code"`
	Message string          `json:"message"`
	Msg     string          `json:"msg"`
	Data    json.RawMessage `json:"data"`
}

func (r response) ok(prepare bool) bool {
	if prepare {
		return r.Code.String() == "200"
	}
	return r.Code == "" || r.Code.String() == "0" || r.Code.String() == "200"
}

func (r response) message() string {
	if r.Message != "" {
		return r.Message
	}
	if r.Msg != "" {
		return r.Msg
	}
	return "学校接口拒绝请求"
}

func (c *Client) request(ctx context.Context, token, path string, query url.Values, body any) (response, error) {
	var result response
	target := c.base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var content io.Reader
	method := http.MethodGet
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return result, err
		}
		content, method = bytes.NewReader(encoded), http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, target, content)
	if err != nil {
		return result, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", c.base+"/")
	req.Header.Set("Origin", c.base)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return result, fmt.Errorf("连接学校接口失败: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return result, fmt.Errorf("学校接口 HTTP %d", res.StatusCode)
	}
	decoder := json.NewDecoder(io.LimitReader(res.Body, 2<<20))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		return result, fmt.Errorf("学校接口响应无法解析: %w", err)
	}
	return result, nil
}

// Refresh obtains a replacement token through /api/auth/refresh.
func (c *Client) Refresh(ctx context.Context, current string) (string, error) {
	res, err := c.request(ctx, current, "/api/auth/refresh", nil, map[string]any{})
	if err != nil {
		return "", err
	}
	var data struct {
		AccessToken string `json:"accessToken"`
	}
	if err := json.Unmarshal(res.Data, &data); err != nil {
		return "", errors.New("续期响应缺少 accessToken")
	}
	updated, err := domain.NormalizeToken(data.AccessToken)
	if err != nil {
		return "", errors.New("续期响应缺少有效 accessToken")
	}
	if expiry := domain.TokenExpiry(updated); expiry != nil && !expiry.After(c.now()) {
		return "", errors.New("学校返回的 Token 已过期")
	}
	return updated, nil
}

type rule struct {
	ID    any    `json:"ruleId"`
	Name  string `json:"ruleName"`
	Start string `json:"startTime"`
	End   string `json:"endTime"`
}
type record struct {
	Date      string `json:"checkinDate"`
	Time      string `json:"checkinTime"`
	RuleID    any    `json:"ruleId"`
	Latitude  any    `json:"latitude"`
	Longitude any    `json:"longitude"`
	Address   string `json:"locationAddress"`
}

// ListRules reads the school's current check-in windows.
func (c *Client) ListRules(ctx context.Context, token string) ([]domain.RuleWindow, error) {
	result, err := c.request(ctx, token, "/api/checkin/available-rules", nil, nil)
	if err != nil {
		return nil, err
	}
	var rules []rule
	if !result.ok(false) || json.Unmarshal(result.Data, &rules) != nil {
		return nil, errors.New("学校接口未返回可用的签到规则")
	}
	windows := make([]domain.RuleWindow, 0, len(rules))
	for _, item := range rules {
		if id := stringify(item.ID); id != "" {
			windows = append(windows, domain.RuleWindow{ID: id, Name: item.Name, Start: item.Start, End: item.End})
		}
	}
	return windows, nil
}

// CanCheckIn checks the school's live status for one rule.
func (c *Client) CanCheckIn(ctx context.Context, token, ruleID string) (bool, error) {
	result, err := c.request(ctx, token, "/api/checkin/status", url.Values{"ruleId": {ruleID}}, nil)
	if err != nil {
		return false, err
	}
	if !result.ok(false) {
		return false, fmt.Errorf("签到状态读取失败: %s", result.message())
	}
	var data struct {
		CanCheckin bool `json:"canCheckin"`
	}
	if err := json.Unmarshal(result.Data, &data); err != nil {
		return false, errors.New("签到状态响应无法识别")
	}
	return data.CanCheckin, nil
}

// CheckIn submits the selected rule using its latest valid recorded position.
func (c *Client) CheckIn(ctx context.Context, token, selectedRuleID string) (string, error) {
	rulesResult, err := c.request(ctx, token, "/api/checkin/available-rules", nil, nil)
	if err != nil {
		return "", err
	}
	var rules []rule
	if !rulesResult.ok(false) || json.Unmarshal(rulesResult.Data, &rules) != nil {
		return "", errors.New("学校接口未返回可用的签到规则")
	}
	var selected *rule
	for i := range rules {
		if id := stringify(rules[i].ID); id != "" && (selectedRuleID == "" || selectedRuleID == id) {
			selected = &rules[i]
			break
		}
	}
	if selected == nil {
		return "", errors.New("当前没有可用的签到规则")
	}
	ruleID := stringify(selected.ID)
	location, err := c.latestRecordedLocation(ctx, token, ruleID)
	if err != nil {
		return "", err
	}
	prep, err := c.request(ctx, token, "/api/checkin/prepare", nil, nil)
	if err != nil {
		return "", err
	}
	if !prep.ok(true) {
		return "", fmt.Errorf("签到准备失败: %s", prep.message())
	}
	var material struct {
		A     string `json:"a"`
		B     string `json:"b"`
		Nonce string `json:"nonce"`
	}
	if json.Unmarshal(prep.Data, &material) != nil || material.Nonce == "" {
		return "", errors.New("签到准备数据不完整")
	}
	signKey, aesKey := unpad(material.A), unpad(material.B)
	if signKey == "" || aesKey == "" {
		return "", errors.New("签到准备数据不完整")
	}
	fields := map[string]string{"ruleId": ruleID, "latitude": location.latitude, "longitude": location.longitude, "deviceModel": "iPhone", "deviceSystem": "iOS", "locationAddress": location.address, "timeMillis": strconv.FormatInt(c.now().UnixMilli(), 10)}
	param, err := encryptParam(fields, signKey, aesKey)
	if err != nil {
		return "", fmt.Errorf("签到参数加密失败: %w", err)
	}
	result, err := c.request(ctx, token, "/api/checkin", nil, map[string]string{"param": param, "nonce": material.Nonce})
	if err != nil {
		return "", err
	}
	if !result.ok(false) {
		return "", fmt.Errorf("签到提交失败: %s", result.message())
	}
	name := selected.Name
	if name == "" {
		name = ruleID
	}
	message := result.Message
	if message == "" {
		message = result.Msg
	}
	if message == "" {
		message = "签到请求已提交"
	}
	return name + "：" + message, nil
}

func stringify(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case json.Number:
		return v.String()
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return ""
	}
}

func unpad(s string) string {
	var result strings.Builder
	for i, r := range s {
		if i != 1 && i != 4 && i != 7 {
			result.WriteRune(r)
		}
	}
	return result.String()
}

func encryptParam(fields map[string]string, signingKey, encryptionKey string) (string, error) {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+fields[key])
	}
	digest := md5.Sum([]byte(strings.Join(parts, "&") + "&key=" + signingKey))
	signed := make(map[string]string, len(fields)+1)
	for key, value := range fields {
		signed[key] = value
	}
	signed["sign"] = strings.ToUpper(hex.EncodeToString(digest[:]))
	plain, err := json.Marshal(signed)
	if err != nil {
		return "", err
	}
	key, err := base64.StdEncoding.Strict().DecodeString(encryptionKey)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	padding := aes.BlockSize - len(plain)%aes.BlockSize
	for i := 0; i < padding; i++ {
		plain = append(plain, byte(padding))
	}
	encrypted := make([]byte, len(plain))
	for offset := 0; offset < len(plain); offset += aes.BlockSize {
		block.Encrypt(encrypted[offset:offset+aes.BlockSize], plain[offset:offset+aes.BlockSize])
	}
	return base64.StdEncoding.EncodeToString(encrypted), nil
}
