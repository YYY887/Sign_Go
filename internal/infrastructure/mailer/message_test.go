package mailer

import (
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
	"time"

	"signweb/internal/domain/checkin"
)

func TestComposeMessageHasPlainAndEscapedHTML(t *testing.T) {
	event := checkin.Event{AccountName: "测试<script>账号", Action: "自动续期", Success: false, Message: "学校拒绝续期\n请稍后重试 <b>警告</b>", At: time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)}
	message, archived := composeMessage("sender@example.com", []string{"owner@example.com"}, event)
	parsed, err := mail.ReadMessage(strings.NewReader(message))
	if err != nil {
		t.Fatal(err)
	}
	mediaType, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/alternative" {
		t.Fatalf("not multipart email: %q %v", mediaType, err)
	}
	reader := multipart.NewReader(parsed.Body, params["boundary"])
	parts := map[string]string{}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(part)
		if err != nil {
			t.Fatal(err)
		}
		kind, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
		parts[kind] = string(content)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil || subject != archived.Subject || parsed.Header.Get("From") != archived.From || parts["text/plain"] != archived.Text || parts["text/html"] != archived.HTML {
		t.Fatal("archived message differs from the MIME content")
	}
	for _, want := range []string{"账号：测试<script>账号", "事件：自动续期", "状态：失败", "详情：学校拒绝续期", "2026-12-01 10:00:00 北京时间"} {
		if !strings.Contains(parts["text/plain"], want) {
			t.Fatalf("plain email missing %q: %s", want, parts["text/plain"])
		}
	}
	html := parts["text/html"]
	for _, want := range []string{"SignHelpYou", "通知详情", "#cb4349", "测试&lt;script&gt;账号", "请稍后重试 &lt;b&gt;警告&lt;/b&gt;", "<br>"} {
		if !strings.Contains(html, want) {
			t.Fatalf("HTML email missing %q: %s", want, html)
		}
	}
	if strings.Contains(html, "<script>") || strings.Contains(html, "<b>警告</b>") {
		t.Fatal("unescaped user content in HTML email")
	}
}
