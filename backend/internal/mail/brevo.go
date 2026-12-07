package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

type Brevo struct {
	apiKey string
	from   string
	name   string
	client *http.Client
	log    *slog.Logger
}

func NewBrevo(apiKey, from, name string, log *slog.Logger) *Brevo {
	return &Brevo{apiKey: apiKey, from: from, name: name, log: log, client: &http.Client{Timeout: 15 * time.Second}}
}

type brevoSender struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}
type brevoTo struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}
type brevoRequest struct {
	Sender      brevoSender `json:"sender"`
	To          []brevoTo   `json:"to"`
	Subject     string      `json:"subject"`
	HTMLContent string      `json:"htmlContent"`
	TextContent string      `json:"textContent,omitempty"`
}

func (b *Brevo) Send(ctx context.Context, to, toName, subject, html, text string) error {
	if b.apiKey == "" {
		b.log.Warn("brevo api key is empty, email not sent", "to", to, "subject", subject)
		return nil
	}
	payload := brevoRequest{
		Sender:      brevoSender{Name: b.name, Email: b.from},
		To:          []brevoTo{{Email: to, Name: toName}},
		Subject:     subject,
		HTMLContent: html,
		TextContent: text,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.brevo.com/v3/smtp/email", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("api-key", b.apiKey)
	req.Header.Set("content-type", "application/json")
	req.Header.Set("accept", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("brevo request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("brevo status %d: %s", resp.StatusCode, string(raw))
	}
	io.Copy(io.Discard, resp.Body)
	return nil
}

func CodeEmail(code, purpose string) (subject, html, text string) {
	title := "Код подтверждения"
	action := "подтверждения регистрации"
	switch purpose {
	case "reset_password":
		title = "Восстановление пароля"
		action = "восстановления пароля"
	case "change_email":
		title = "Смена электронной почты"
		action = "подтверждения нового адреса электронной почты"
	}
	subject = "PHYGITAL CORE — " + title
	text = fmt.Sprintf("Ваш код для %s: %s. Код действует 15 минут.", action, code)
	html = fmt.Sprintf(`<!doctype html><html><body style="margin:0;background:#0b0b0f;font-family:Arial,sans-serif;color:#f5f5f7">
<div style="max-width:520px;margin:0 auto;padding:32px 24px">
<div style="font-size:13px;letter-spacing:3px;color:#8b8b95;text-transform:uppercase">PHYGITAL CORE</div>
<h1 style="font-size:22px;margin:16px 0 8px">%s</h1>
<p style="color:#b9b9c3;font-size:15px;line-height:1.6">Ваш код для %s. Введите его на сайте. Код действует 15 минут.</p>
<div style="margin:24px 0;padding:18px 24px;border:1px solid #2a2a35;border-radius:12px;background:#121218;font-size:34px;letter-spacing:10px;font-weight:700;text-align:center">%s</div>
<p style="color:#6f6f7a;font-size:12px">Если вы не запрашивали код, просто проигнорируйте это письмо.</p>
</div></body></html>`, title, action, code)
	return
}

func TempPasswordEmail(password string) (subject, html, text string) {
	subject = "PHYGITAL CORE — пароль сброшен администратором"
	text = fmt.Sprintf("Администратор сбросил ваш пароль. Временный пароль: %s. Смените его после входа.", password)
	html = fmt.Sprintf(`<!doctype html><html><body style="margin:0;background:#0b0b0f;font-family:Arial,sans-serif;color:#f5f5f7">
<div style="max-width:520px;margin:0 auto;padding:32px 24px">
<div style="font-size:13px;letter-spacing:3px;color:#8b8b95;text-transform:uppercase">PHYGITAL CORE</div>
<h1 style="font-size:22px;margin:16px 0 8px">Пароль сброшен</h1>
<p style="color:#b9b9c3;font-size:15px;line-height:1.6">Администратор сбросил ваш пароль. Временный пароль:</p>
<div style="margin:20px 0;padding:16px 20px;border:1px solid #2a2a35;border-radius:12px;background:#121218;font-size:22px;font-weight:700;text-align:center">%s</div>
<p style="color:#b9b9c3;font-size:15px;line-height:1.6">Смените пароль сразу после входа в личный кабинет.</p>
</div></body></html>`, password)
	return
}
