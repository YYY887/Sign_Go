package mailer

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/textproto"
	"strings"
	"time"

	"signweb/internal/domain/checkin"
)

func composeMessage(sender string, recipients []string, event checkin.Event) (string, checkin.MailContent) {
	status, statusColor, statusBackground := mailStatus(event)
	subject := "SignHelpYou · " + event.Action + " · " + status
	when := event.At.In(time.FixedZone("北京时间", 8*3600)).Format("2006-01-02 15:04:05 北京时间")
	detail := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(event.Message)
	plain := fmt.Sprintf("账号：%s\r\n时间：%s\r\n事件：%s\r\n状态：%s\r\n详情：%s\r\n", event.AccountName, when, event.Action, status, strings.ReplaceAll(detail, "\n", "\r\n"))
	rich := composeHTML(event, status, statusColor, statusBackground, when, detail)
	rich = strings.ReplaceAll(rich, "\n", "\r\n")

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	writeMailPart(writer, "text/plain; charset=UTF-8", plain)
	writeMailPart(writer, "text/html; charset=UTF-8", rich)
	_ = writer.Close()
	message := "From: " + sender + "\r\nTo: " + strings.Join(recipients, ", ") + "\r\nSubject: " + mime.BEncoding.Encode("UTF-8", subject) + "\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=" + writer.Boundary() + "\r\n\r\n" + body.String()
	return message, checkin.MailContent{From: sender, Subject: subject, Text: plain, HTML: rich}
}

func writeMailPart(writer *multipart.Writer, contentType, content string) {
	header := textproto.MIMEHeader{}
	header.Set("Content-Type", contentType)
	header.Set("Content-Transfer-Encoding", "quoted-printable")
	part, _ := writer.CreatePart(header)
	encoded := quotedprintable.NewWriter(part)
	_, _ = io.WriteString(encoded, content)
	_ = encoded.Close()
}

func mailStatus(event checkin.Event) (label, color, background string) {
	if event.Success {
		return "成功", "#148a5b", "#e9f8f0"
	}
	if strings.HasPrefix(event.Action, "Token ") {
		return "需处理", "#a96b12", "#fff5df"
	}
	return "失败", "#cb4349", "#fff0f0"
}

func composeHTML(event checkin.Event, status, statusColor, statusBackground, when, detail string) string {
	name := html.EscapeString(event.AccountName)
	action := html.EscapeString(event.Action)
	status = html.EscapeString(status)
	when = html.EscapeString(when)
	detail = html.EscapeString(detail)
	detail = strings.ReplaceAll(detail, "\n", "<br>")
	return fmt.Sprintf(`<!doctype html><html lang="zh-CN"><head><meta charset="UTF-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;padding:0;background:#f4f7fb;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC','Microsoft YaHei',sans-serif;color:#1f2f47;">
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="background:#f4f7fb;"><tr><td align="center" style="padding:28px 14px;">
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="max-width:600px;background:#ffffff;border:1px solid #e5ebf3;border-radius:12px;overflow:hidden;">
<tr><td style="padding:20px 28px;border-bottom:1px solid #edf1f6;font-size:16px;font-weight:700;letter-spacing:.2px;"><span style="display:inline-block;background:#3478e8;color:#ffffff;border-radius:7px;padding:5px 9px;margin-right:9px;font-size:13px;">S</span>SignHelpYou</td></tr>
<tr><td style="padding:28px 28px 22px;"><div style="font-size:12px;color:#8292a7;margin-bottom:8px;">通知详情</div><h1 style="font-size:23px;line-height:1.35;margin:0 0 16px;font-weight:700;color:#1f2f47;">%s</h1><span style="display:inline-block;padding:6px 12px;border-radius:999px;background:%s;color:%s;font-size:12px;font-weight:700;">%s</span></td></tr>
<tr><td style="padding:0 28px;"><table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="border-top:1px solid #edf1f6;border-bottom:1px solid #edf1f6;font-size:13px;"><tr><td style="padding:13px 0;color:#8292a7;width:80px;vertical-align:top;">账号</td><td style="padding:13px 0;color:#33445d;word-break:break-word;">%s</td></tr><tr><td style="padding:0 0 13px;color:#8292a7;vertical-align:top;">时间</td><td style="padding:0 0 13px;color:#33445d;">%s</td></tr></table></td></tr>
<tr><td style="padding:22px 28px 28px;"><div style="font-size:12px;color:#8292a7;margin-bottom:9px;">详细信息</div><div style="padding:15px 17px;border-radius:8px;background:#f6f8fc;color:#45566f;font-size:13px;line-height:1.7;word-break:break-word;">%s</div></td></tr>
<tr><td style="padding:15px 28px;border-top:1px solid #edf1f6;color:#9aa8b9;font-size:11px;">SignHelpYou · 自动通知</td></tr></table></td></tr></table></body></html>`, action, statusBackground, statusColor, status, name, when, detail)
}
