package stores

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	telegramAPI   = "https://api.telegram.org"
	telegramToken = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)
	telegramChat  = regexp.MustCompile(`^-?[0-9]+$`)
	lineAPI       = "https://api.line.me"
	lineApp       = regexp.MustCompile(`^[0-9]+-[A-Za-z0-9]+$`)
)

// LinkResult is the new address of a game that a platform opens from its own server.
type LinkResult struct {
	Store  string `json:"store"`
	App    string `json:"app,omitempty"`
	URL    string `json:"url"`
	Text   string `json:"text,omitempty"`
	Chat   string `json:"chat,omitempty"`
	Live   bool   `json:"live"`
	Next   string `json:"next,omitempty"`
	DryRun bool   `json:"dry_run"`
}

func gameAddress(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || strings.Contains(address, "#") {
		return fmt.Errorf("validation: the address must start with https:// and have no # in it")
	}
	return nil
}

// TelegramInput sets the button beside the text field of a bot.
type TelegramInput struct {
	URL    string
	Text   string
	Chat   string // One private chat. Empty: every chat, which needs Live.
	Token  string // Token of the bot from BotFather. Secret.
	Live   bool
	DryRun bool
}

// Telegram points the menu button of a bot at a game. It uploads nothing.
func Telegram(ctx context.Context, in TelegramInput) (*LinkResult, error) {
	if err := gameAddress(in.URL); err != nil {
		return nil, err
	}
	if in.Text = strings.TrimSpace(in.Text); in.Text == "" {
		return nil, fmt.Errorf("validation: --text must be the words on the button, such as Play")
	}
	if in.Chat != "" && !telegramChat.MatchString(in.Chat) {
		return nil, fmt.Errorf("validation: --chat-id must be the number of a private chat")
	}
	if (in.Chat != "") == in.Live && !(in.DryRun && in.Chat == "") {
		return nil, fmt.Errorf("validation: test the button in one chat with --chat-id, or change it for every player with --production")
	}
	res := &LinkResult{Store: "telegram", URL: in.URL, Text: in.Text, Chat: in.Chat, Live: in.Chat == "", DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	token := strings.TrimSpace(in.Token)
	if !telegramToken.MatchString(token) {
		return nil, fmt.Errorf("validation: set BLAZIUM_TELEGRAM_BOT_TOKEN to the token from BotFather")
	}
	body := map[string]any{"menu_button": map[string]any{"type": "web_app", "text": in.Text, "web_app": map[string]string{"url": in.URL}}}
	if in.Chat != "" {
		body["chat_id"] = json.Number(in.Chat)
	}
	var answer struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	api := &storeAPI{telegramAPI + "/bot" + token, func() (http.Header, error) { return http.Header{}, nil }}
	if _, err := api.call(ctx, http.MethodPost, "/setChatMenuButton", body, &answer); err != nil {
		return nil, fmt.Errorf("Telegram did not set the button: %w", hideIn(err, token))
	}
	if !answer.OK {
		return nil, fmt.Errorf("Telegram did not set the button: %s", hideAll(answer.Description, []string{token}))
	}
	return res, nil
}

// LineInput sets the address that a LIFF app opens.
type LineInput struct {
	URL           string
	App           string // LIFF ID, such as 1234567890-AbcdEfgh.
	ChannelID     string
	ChannelSecret string // Secret.
	Live          bool
	DryRun        bool
}

// Line changes the endpoint address of a LIFF app. It uploads nothing.
func Line(ctx context.Context, in LineInput) (*LinkResult, error) {
	if err := gameAddress(in.URL); err != nil {
		return nil, err
	}
	if !lineApp.MatchString(in.App) {
		return nil, fmt.Errorf("validation: --liff-id must look like 1234567890-AbcdEfgh")
	}
	res := &LinkResult{Store: "line", App: in.App, URL: in.URL, Live: true, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	if !in.Live {
		return nil, fmt.Errorf("validation: the address changes at once for everyone who opens this LIFF app. Add --production if you mean it, or name the LIFF app of a test channel")
	}
	if !digits.MatchString(in.ChannelID) || strings.TrimSpace(in.ChannelSecret) == "" {
		return nil, fmt.Errorf("validation: set BLAZIUM_LINE_CHANNEL_ID and BLAZIUM_LINE_CHANNEL_SECRET to the values of the channel in the LINE Developers Console")
	}
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {in.ChannelID}, "client_secret": {in.ChannelSecret}}
	var token struct {
		Text string `json:"access_token"`
	}
	start, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if _, err := send(start, http.MethodPost, lineAPI+"/oauth2/v3/token", strings.NewReader(form.Encode()), -1,
		http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, &token); err != nil {
		return nil, fmt.Errorf("LINE did not accept the channel: %w", hideIn(err, in.ChannelSecret))
	}
	if token.Text == "" {
		return nil, fmt.Errorf("LINE sent no access token")
	}
	api := &storeAPI{lineAPI, bearer(token.Text)}
	if _, err := api.call(ctx, http.MethodPut, "/liff/v1/apps/"+in.App, map[string]any{"view": map[string]string{"url": in.URL}}, nil); err != nil {
		return nil, fmt.Errorf("LINE did not change the address: %w", hideIn(err, token.Text, in.ChannelSecret))
	}
	return res, nil
}
