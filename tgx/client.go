package tgx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/amarnathdbg101-coder/gox/httpx"
)

const defaultAPIBase = "https://api.telegram.org"

type apiResponse struct {
	OK          bool            `json:"ok"`
	Description string          `json:"description"`
	ErrorCode   int             `json:"error_code"`
	Result      json.RawMessage `json:"result"`
	Parameters  *struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

// Client Telegram Bot API ke liye fast, rate-paced, zero-dependency HTTP client hai.
type Client struct {
	token   string
	baseURL string
	http    *httpx.Client
	pacer   *ratePacer
}

// Option Client configuration customize karta hai.
type Option func(*Client)

// WithBaseURL custom API base URL set karta hai (local Telegram Bot API server ya testing ke liye).
func WithBaseURL(base string) Option {
	return func(c *Client) {
		if base != "" {
			c.baseURL = base
		}
	}
}

// WithHTTPClient custom httpx.Client set karta hai.
func WithHTTPClient(hc *httpx.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.http = hc
		}
	}
}

// WithRatePacer global RPS aur per-chat interval customize karta hai (0/negative = disable pacing).
func WithRatePacer(globalRPS int, perChatInterval time.Duration) Option {
	return func(c *Client) {
		if globalRPS <= 0 && perChatInterval <= 0 {
			c.pacer = nil
			return
		}
		c.pacer = newRatePacer(globalRPS, perChatInterval)
	}
}

// New ek naya Telegram Bot Client banata hai.
func New(token string, opts ...Option) (*Client, error) {
	if token == "" {
		return nil, errors.New("tgx: bot token cannot be empty")
	}
	c := &Client{
		token:   token,
		baseURL: defaultAPIBase,
		http: httpx.NewClient(
			httpx.WithTimeout(35*time.Second),
			httpx.WithResponseHeaderTimeout(35*time.Second),
		),
		pacer: newRatePacer(25, time.Second),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c, nil
}

// SendOption SendMessage / EditMessage / SendDocument options hold karta hai.
type SendOption func(map[string]any)

// WithHTML parse_mode ko "HTML" set karta hai.
func WithHTML() SendOption {
	return func(m map[string]any) { m["parse_mode"] = "HTML" }
}

// WithMarkdown parse_mode ko "MarkdownV2" set karta hai.
func WithMarkdown() SendOption {
	return func(m map[string]any) { m["parse_mode"] = "MarkdownV2" }
}

// WithKeyboard message ke saath InlineKeyboard attach karta hai.
func WithKeyboard(kb *InlineKeyboard) SendOption {
	return func(m map[string]any) {
		if kb != nil {
			m["reply_markup"] = kb
		}
	}
}

// WithReplyTo kisi specific message ID par reply karta hai.
func WithReplyTo(messageID int64) SendOption {
	return func(m map[string]any) {
		if messageID > 0 {
			m["reply_to_message_id"] = messageID
		}
	}
}

// WithProtectContent Telegram forwarding aur saving ko block karta hai (anti-piracy).
func WithProtectContent() SendOption {
	return func(m map[string]any) {
		m["protect_content"] = true
	}
}

// WithCaption document ya video ke saath caption text attach karta hai.
func WithCaption(caption string) SendOption {
	return func(m map[string]any) {
		if caption != "" {
			m["caption"] = caption
		}
	}
}

// SendMessage kisi chat me text message bhejta hai aur sent message ID return karta hai.
func (c *Client) SendMessage(ctx context.Context, chatID int64, text string, opts ...SendOption) (int64, error) {
	payload := map[string]any{
		"chat_id": chatID,
		"text":    text,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(payload)
		}
	}

	var res struct {
		MessageID int64 `json:"message_id"`
	}
	if err := c.callJSON(ctx, chatID, "sendMessage", payload, &res); err != nil {
		return 0, err
	}
	return res.MessageID, nil
}

// EditMessage kisi existing bot message ka text ya keyboard update karta hai.
func (c *Client) EditMessage(ctx context.Context, chatID, messageID int64, text string, opts ...SendOption) error {
	payload := map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
		"text":       text,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(payload)
		}
	}
	return c.callJSON(ctx, chatID, "editMessageText", payload, nil)
}

// AnswerCallback inline button click ka spinner band karta hai (optional alert/toast ke saath).
func (c *Client) AnswerCallback(ctx context.Context, callbackQueryID, text string, showAlert bool) error {
	payload := map[string]any{
		"callback_query_id": callbackQueryID,
		"show_alert":        showAlert,
	}
	if text != "" {
		payload["text"] = text
	}
	return c.callJSON(ctx, 0, "answerCallbackQuery", payload, nil)
}

// SendDocument in-memory file/PDF bytes (e.g. autox.HTMLToPDF output) ko bina temp file banaye upload karta hai.
func (c *Client) SendDocument(ctx context.Context, chatID int64, filename string, data []byte, caption string) error {
	return c.sendMultipart(ctx, chatID, "sendDocument", "document", filename, data, caption)
}

// SendPhoto in-memory PNG/JPG bytes (e.g. autox.Screenshot output) ko upload karta hai.
func (c *Client) SendPhoto(ctx context.Context, chatID int64, filename string, data []byte, caption string) error {
	return c.sendMultipart(ctx, chatID, "sendPhoto", "photo", filename, data, caption)
}

// SendDocumentID pehle se Telegram par uploaded PDF/file ko uske file_id se instant bhejta hai (0 server bandwidth!).
func (c *Client) SendDocumentID(ctx context.Context, chatID int64, fileID string, opts ...SendOption) (int64, error) {
	return c.sendByFileID(ctx, chatID, "sendDocument", "document", fileID, opts...)
}

// SendVideoID pehle se Telegram par uploaded video ko uske file_id se instant bhejta hai (0 server bandwidth!).
func (c *Client) SendVideoID(ctx context.Context, chatID int64, fileID string, opts ...SendOption) (int64, error) {
	return c.sendByFileID(ctx, chatID, "sendVideo", "video", fileID, opts...)
}

// SendPhotoID pehle se Telegram par uploaded photo/screenshot ko uske file_id se instant bhejta hai.
func (c *Client) SendPhotoID(ctx context.Context, chatID int64, fileID string, opts ...SendOption) (int64, error) {
	return c.sendByFileID(ctx, chatID, "sendPhoto", "photo", fileID, opts...)
}

func (c *Client) sendByFileID(ctx context.Context, chatID int64, method, field, fileID string, opts ...SendOption) (int64, error) {
	if fileID == "" {
		return 0, errors.New("tgx: fileID cannot be empty")
	}
	payload := map[string]any{
		"chat_id": chatID,
		field:     fileID,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(payload)
		}
	}
	var res struct {
		MessageID int64 `json:"message_id"`
	}
	if err := c.callJSON(ctx, chatID, method, payload, &res); err != nil {
		return 0, err
	}
	return res.MessageID, nil
}

// CreateInviteLink kisi private channel/group ke liye single-use ya expiring invite link banata hai.
func (c *Client) CreateInviteLink(ctx context.Context, chatID int64, expireAt time.Time, memberLimit int) (string, error) {
	payload := map[string]any{
		"chat_id": chatID,
	}
	if !expireAt.IsZero() {
		payload["expire_date"] = expireAt.Unix()
	}
	if memberLimit > 0 {
		payload["member_limit"] = memberLimit
	}
	var res struct {
		InviteLink string `json:"invite_link"`
	}
	if err := c.callJSON(ctx, 0, "createChatInviteLink", payload, &res); err != nil {
		return "", err
	}
	return res.InviteLink, nil
}

// CreateJoinRequestLink aisa invite link banata hai jisme user ko enter karne se pehle
// bot ki approval (OnJoinRequest) chahiye hoti hai — link share karne par bhi doosra user join nahi kar sakta!
func (c *Client) CreateJoinRequestLink(ctx context.Context, chatID int64, expireAt time.Time, name string) (string, error) {
	payload := map[string]any{
		"chat_id":              chatID,
		"creates_join_request": true,
	}
	if !expireAt.IsZero() {
		payload["expire_date"] = expireAt.Unix()
	}
	if name != "" {
		payload["name"] = name
	}
	var res struct {
		InviteLink string `json:"invite_link"`
	}
	if err := c.callJSON(ctx, 0, "createChatInviteLink", payload, &res); err != nil {
		return "", err
	}
	return res.InviteLink, nil
}

// ApproveJoinRequest verified user ki channel join request ko approve karta hai.
func (c *Client) ApproveJoinRequest(ctx context.Context, chatID, userID int64) error {
	return c.callJSON(ctx, 0, "approveChatJoinRequest", map[string]any{
		"chat_id": chatID,
		"user_id": userID,
	}, nil)
}

// DeclineJoinRequest unauthorized user ki channel join request ko reject karta hai.
func (c *Client) DeclineJoinRequest(ctx context.Context, chatID, userID int64) error {
	return c.callJSON(ctx, 0, "declineChatJoinRequest", map[string]any{
		"chat_id": chatID,
		"user_id": userID,
	}, nil)
}

func (c *Client) sendMultipart(ctx context.Context, chatID int64, method, fieldName, filename string, data []byte, caption string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if filename == "" {
		filename = "file"
	}
	if c.pacer != nil {
		if err := c.pacer.Wait(ctx, chatID); err != nil {
			return err
		}
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("chat_id", strconv.FormatInt(chatID, 10))
	if caption != "" {
		_ = mw.WriteField("caption", caption)
	}
	fw, err := mw.CreateFormFile(fieldName, filename)
	if err != nil {
		return fmt.Errorf("tgx: create form file: %w", err)
	}
	if _, err := fw.Write(data); err != nil {
		return fmt.Errorf("tgx: write form file: %w", err)
	}
	_ = mw.Close()

	rawBody := body.Bytes()
	contentType := mw.FormDataContentType()
	endpoint := fmt.Sprintf("%s/bot%s/%s", c.baseURL, c.token, method)

	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
		if err != nil {
			return fmt.Errorf("tgx: build multipart request: %w", c.sanitizeErr(err))
		}
		req.Header.Set("Content-Type", contentType)

		retryAfter, err := c.execAndDecodeRetry(req, nil)
		if err == nil {
			return nil
		}
		if retryAfter > 0 && attempt == 0 {
			timer := time.NewTimer(retryAfter)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
				continue
			}
		}
		return err
	}
	return nil
}

func (c *Client) callJSON(ctx context.Context, chatID int64, method string, payload any, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if c.pacer != nil {
		if err := c.pacer.Wait(ctx, chatID); err != nil {
			return err
		}
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("tgx: encode %s: %w", method, err)
	}

	endpoint := fmt.Sprintf("%s/bot%s/%s", c.baseURL, c.token, method)
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
		if err != nil {
			return fmt.Errorf("tgx: build %s request: %w", method, err)
		}
		req.Header.Set("Content-Type", "application/json")

		retryAfter, err := c.execAndDecodeRetry(req, out)
		if err == nil {
			return nil
		}
		if retryAfter > 0 && attempt == 0 {
			timer := time.NewTimer(retryAfter)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
				continue
			}
		}
		return err
	}
	return nil
}

func (c *Client) execAndDecodeRetry(req *http.Request, out any) (time.Duration, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("tgx: %w", c.sanitizeErr(err))
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	var apiRes apiResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 10<<20)).Decode(&apiRes); err != nil {
		return 0, fmt.Errorf("tgx: decode response (status %d): %w", resp.StatusCode, err)
	}

	if !apiRes.OK {
		if apiRes.ErrorCode == http.StatusTooManyRequests && apiRes.Parameters != nil && apiRes.Parameters.RetryAfter > 0 {
			wait := time.Duration(apiRes.Parameters.RetryAfter) * time.Second
			if wait > 30*time.Second {
				wait = 30 * time.Second
			}
			return wait, fmt.Errorf("tgx: rate limited (%d): %s", apiRes.ErrorCode, apiRes.Description)
		}
		return 0, fmt.Errorf("tgx: telegram error %d: %s", apiRes.ErrorCode, apiRes.Description)
	}

	if out != nil && len(apiRes.Result) > 0 {
		if err := json.Unmarshal(apiRes.Result, out); err != nil {
			return 0, fmt.Errorf("tgx: unmarshal result: %w", err)
		}
	}
	return 0, nil
}

// sanitizeErr network/URL errors me se bot token ko redact karta hai taaki logs me token kabhi leak na ho.
func (c *Client) sanitizeErr(err error) error {
	if err == nil || c.token == "" {
		return err
	}
	msg := err.Error()
	if !strings.Contains(msg, c.token) {
		return err
	}
	return errors.New(strings.ReplaceAll(msg, c.token, "[REDACTED]"))
}
