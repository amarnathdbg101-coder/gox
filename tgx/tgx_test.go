package tgx

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/amarnathdbg101-coder/gox/botx"
)

func TestSendMessageKeyboardEscapeHTMLAnd429Retry(t *testing.T) {
	if got := EscapeHTML("<b>Aman & Co</b>"); got != "&lt;b&gt;Aman &amp; Co&lt;/b&gt;" {
		t.Fatalf("EscapeHTML unexpected: %q", got)
	}

	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			// Simulate Telegram 429 retry_after=1s
			_, _ = w.Write([]byte(`{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":1}}`))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), `"inline_keyboard"`) || !strings.Contains(string(raw), `"HTML"`) {
			t.Errorf("expected inline_keyboard & HTML in payload: %s", raw)
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":77}}`))
	}))
	defer srv.Close()

	client, err := New("123:ABC", WithBaseURL(srv.URL), WithRatePacer(0, 0))
	if err != nil {
		t.Fatal(err)
	}

	kb := Keyboard(Row(Btn("Buy", "buy:1"), URLBtn("Site", "https://example.com")))
	msgID, err := client.SendMessage(context.Background(), 99, "<b>Hi</b>", WithHTML(), WithKeyboard(kb))
	if err != nil {
		t.Fatalf("SendMessage failed: %v", err)
	}
	if msgID != 77 || attempts.Load() != 2 {
		t.Fatalf("expected msgID=77 & 2 attempts, got msgID=%d attempts=%d", msgID, attempts.Load())
	}
}

func TestSendDocumentMultipart(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("ParseMultipartForm failed: %v", err)
		}
		f, hdr, err := r.FormFile("document")
		if err != nil {
			t.Fatalf("FormFile document missing: %v", err)
		}
		_ = f.Close()
		if hdr.Filename != "invoice.pdf" {
			t.Errorf("expected filename invoice.pdf, got %q", hdr.Filename)
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer srv.Close()

	client, _ := New("123:ABC", WithBaseURL(srv.URL), WithRatePacer(0, 0))
	if err := client.SendDocument(context.Background(), 10, "invoice.pdf", []byte("%PDF-1.4"), "Your invoice"); err != nil {
		t.Fatalf("SendDocument failed: %v", err)
	}
}

func TestSendDocumentFileStreamsWithoutLoadingMemory(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "large.bin")
	file, err := os.Create(filePath)
	if err != nil {
		t.Fatal(err)
	}
	const size = 8 << 20
	if _, err := file.Seek(size-1, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("\x00")); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	var received int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("ParseMultipartForm failed: %v", err)
		}
		uploaded, _, err := r.FormFile("document")
		if err != nil {
			t.Errorf("FormFile document missing: %v", err)
		} else {
			n, copyErr := io.Copy(io.Discard, uploaded)
			received = n
			_ = uploaded.Close()
			if copyErr != nil {
				t.Errorf("copy uploaded file failed: %v", copyErr)
			}
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":91}}`))
	}))
	defer srv.Close()

	client, err := New("123:ABC", WithBaseURL(srv.URL), WithRatePacer(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	msgID, err := client.SendDocumentFile(context.Background(), 10, filePath, "Large upload")
	if err != nil {
		t.Fatalf("SendDocumentFile failed: %v", err)
	}
	if msgID != 91 {
		t.Fatalf("expected msgID 91, got %d", msgID)
	}
	if received != size {
		t.Fatalf("expected %d streamed bytes, got %d", size, received)
	}
}

func TestWebhookHandlerSecretAndBotxDispatch(t *testing.T) {
	var sentText string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		sentText = body.Text
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}))
	defer srv.Close()

	client, _ := New("123:ABC", WithBaseURL(srv.URL), WithRatePacer(100, time.Millisecond))
	bot := botx.New()
	bot.Command("start", func(ctx context.Context, c *botx.Ctx) error {
		return c.Reply(ctx, "Welcome "+c.Update.Username)
	})

	wh := client.WebhookHandler(bot, "my-secret-token")

	// 1. Wrong secret -> 401
	badReq := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(`{}`))
	badReq.Header.Set("X-Telegram-Bot-Api-Secret-Token", "wrong")
	badRec := httptest.NewRecorder()
	wh.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong secret, got %d", badRec.Code)
	}

	// 2. Valid secret -> dispatches into botx and replies
	payload := `{"update_id":101,"message":{"message_id":5,"from":{"id":42,"username":"aman"},"chat":{"id":42},"text":"/start"}}`
	okReq := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(payload))
	okReq.Header.Set("X-Telegram-Bot-Api-Secret-Token", "my-secret-token")
	okRec := httptest.NewRecorder()
	wh.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK || sentText != "Welcome aman" {
		t.Fatalf("webhook dispatch failed: code=%d sentText=%q", okRec.Code, sentText)
	}
}

func TestAuditTokenRedactionInErrors(t *testing.T) {
	secretToken := "999999:SUPER-SECRET-BOT-TOKEN"
	client, err := New(secretToken, WithBaseURL("http://127.0.0.1:1"), WithRatePacer(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	_, sendErr := client.SendMessage(ctx, 1, "hi")
	if sendErr == nil {
		t.Fatal("expected network error")
	}
	if strings.Contains(sendErr.Error(), secretToken) {
		t.Fatalf("bot token leaked in error message: %v", sendErr)
	}
}

func TestCreateInviteLinkAndSendDocumentID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/createChatInviteLink") {
			_, _ = w.Write([]byte(`{"ok":true,"result":{"invite_link":"https://t.me/+AbCdEf123"}}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/sendDocument") {
			raw, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(raw), `"protect_content":true`) || !strings.Contains(string(raw), `"BQAC123"`) {
				t.Errorf("unexpected sendDocument payload: %s", raw)
			}
			_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":88}}`))
			return
		}
	}))
	defer srv.Close()

	client, _ := New("123:ABC", WithBaseURL(srv.URL), WithRatePacer(0, 0))
	link, err := client.CreateInviteLink(context.Background(), -100123, time.Now().Add(time.Hour), 1)
	if err != nil || link != "https://t.me/+AbCdEf123" {
		t.Fatalf("CreateInviteLink failed: link=%q err=%v", link, err)
	}
	msgID, err := client.SendDocumentID(context.Background(), 10, "BQAC123", WithProtectContent(), WithCaption("Demo"))
	if err != nil || msgID != 88 {
		t.Fatalf("SendDocumentID failed: msgID=%d err=%v", msgID, err)
	}
}

func TestJoinRequestAntiPiracyFlow(t *testing.T) {
	var approved, declined bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/createChatInviteLink"):
			_, _ = w.Write([]byte(`{"ok":true,"result":{"invite_link":"https://t.me/+JoinReq123"}}`))
		case strings.HasSuffix(r.URL.Path, "/approveChatJoinRequest"):
			approved = true
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
		case strings.HasSuffix(r.URL.Path, "/declineChatJoinRequest"):
			declined = true
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
		}
	}))
	defer srv.Close()

	client, _ := New("123:ABC", WithBaseURL(srv.URL), WithRatePacer(0, 0))
	link, err := client.CreateJoinRequestLink(context.Background(), -100999, time.Now().Add(time.Hour), "User-42")
	if err != nil || link != "https://t.me/+JoinReq123" {
		t.Fatalf("CreateJoinRequestLink failed: %q %v", link, err)
	}

	bot := botx.New()
	bot.OnJoinRequest(func(ctx context.Context, c *botx.Ctx) error {
		if c.Update.UserID == 42 {
			return client.ApproveJoinRequest(ctx, c.Update.ChatID, c.Update.UserID)
		}
		return client.DeclineJoinRequest(ctx, c.Update.ChatID, c.Update.UserID)
	})

	if upd, ok := client.toBotxUpdate(tgUpdate{UpdateID: 1, ChatJoinRequest: &tgChatJoinRequest{
		Chat: tgChat{ID: -100999}, From: tgUser{ID: 42},
	}}); ok {
		_ = bot.Handle(context.Background(), upd)
	}
	if upd, ok := client.toBotxUpdate(tgUpdate{UpdateID: 2, ChatJoinRequest: &tgChatJoinRequest{
		Chat: tgChat{ID: -100999}, From: tgUser{ID: 777},
	}}); ok {
		_ = bot.Handle(context.Background(), upd)
	}

	if !approved || !declined {
		t.Fatalf("expected approved=true and declined=true, got %v / %v", approved, declined)
	}
}
