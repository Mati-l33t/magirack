package alerts

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// Target is a place that messages go to.
type Target struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Address is where the service is. It can contain a secret.
	Address string `json:"address"`
	// Secret is a token, or what webhooks are signed with.
	Secret string `json:"secret"`
	// Chat is only used by Telegram.
	Chat string `json:"chat"`
	// User, From and To are only used by email: the name that belongs to the
	// secret, and the addresses of the sender and of the owner.
	User string `json:"user,omitempty"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// Serious leaves out warnings.
	Serious bool `json:"serious"`
}

// service is a way to send messages.
type service struct {
	// name is what the service is called in explanations.
	name string
	// check completes a new target or explains what is wrong with it.
	check func(ctx context.Context, sender *Sender, target *Target) error
	// address and body make up a request with JSON.
	request func(target Target, message Message) (address string, body any)
	// send takes the place of the request for services that are not on the web.
	send func(ctx context.Context, sender *Sender, target Target, message Message) error
	// place tells where messages go when that is not the server in the address.
	place func(target Target) string
	// sign adds what proves where the request comes from.
	sign func(target Target, header http.Header, body []byte, at time.Time)
	// refusals explain answers that have a special meaning.
	refusals map[int]string
}

const telegram = "https://api.telegram.org"

var (
	errAddress = errors.New("this is not a complete address. It has to start with https:// or http://")

	services = map[string]service{
		"webhook":  webhook,
		"ntfy":     ntfy,
		"discord":  discord,
		"telegram": telegramBot,
		"gotify":   gotify,
		"email":    email,
	}
)

// parse accepts addresses of web servers.
func parse(address string) (*url.URL, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errAddress
	}
	return parsed, nil
}

func checkAddress(_ context.Context, _ *Sender, target *Target) error {
	_, err := parse(target.Address)
	return err
}

// webhookAlert is one alert in the body of a webhook.
type webhookAlert struct {
	Key    string `json:"key"`
	Device string `json:"device"`
	Level  string `json:"level"`
	Title  string `json:"title"`
	Since  int64  `json:"since"`
	Until  *int64 `json:"until"`
	Link   string `json:"link"`
}

// webhookUpdate is an app with a newer version in the body of a webhook.
type webhookUpdate struct {
	App  string `json:"app"`
	From string `json:"from"`
	To   string `json:"to"`
	Link string `json:"link"`
}

var webhook = service{
	name:  "The webhook",
	check: checkAddress,
	request: func(target Target, message Message) (string, any) {
		alerts := make([]webhookAlert, len(message.Alerts))
		for index, alert := range message.Alerts {
			alerts[index] = webhookAlert{
				alert.Key, alert.Device, alert.Level, alert.Title, alert.StartedAt, alert.EndedAt, message.linkTo(alert.Page),
			}
		}
		updates := make([]webhookUpdate, len(message.Updates))
		for index, update := range message.Updates {
			updates[index] = webhookUpdate{update.App, update.From, update.To, message.linkTo(update.Page)}
		}
		return target.Address, map[string]any{
			"event_type": message.Event, "title": message.title(), "message": message.text(), "level": message.level(),
			"time": message.At.Unix(), "link": message.address(), "alerts": alerts, "updates": updates,
		}
	},
	// The signature proves who sent the message, and its time that it is not an old one.
	sign: func(target Target, header http.Header, body []byte, at time.Time) {
		if target.Secret == "" {
			return
		}
		timestamp := strconv.FormatInt(at.Unix(), 10)
		code := hmac.New(sha256.New, []byte(target.Secret))
		code.Write([]byte(timestamp + "."))
		code.Write(body)
		header.Set("X-Webhook-Timestamp", timestamp)
		header.Set("X-Webhook-Signature-V2", hex.EncodeToString(code.Sum(nil)))
	},
}

var ntfy = service{
	name: "ntfy",
	check: func(_ context.Context, _ *Sender, target *Target) error {
		parsed, err := parse(target.Address)
		if err != nil {
			return err
		}
		if topic := path.Base(parsed.Path); topic == "." || topic == "/" {
			return errors.New("the name of the topic is missing at the end of the address")
		}
		return nil
	},
	request: func(target Target, message Message) (string, any) {
		// JSON goes to the address of the server, with the topic in the text.
		parsed, _ := url.Parse(target.Address)
		topic := path.Base(parsed.Path)
		parsed.Path = strings.TrimSuffix(strings.TrimRight(parsed.Path, "/"), topic)
		priority := map[string]int{"failed": 5, "warning": 3}[message.level()]
		tag := map[string]string{"failed": "red_circle", "warning": "yellow_circle"}[message.level()]
		body := map[string]any{"topic": topic, "title": message.title(), "message": message.text(), "priority": max(priority, 2), "tags": []string{tag}}
		if tag == "" {
			body["tags"] = []string{"green_circle"}
		}
		if link := message.address(); link != "" {
			body["click"] = link
		}
		return parsed.String(), body
	},
	sign: func(target Target, header http.Header, _ []byte, _ time.Time) {
		if target.Secret != "" {
			header.Set("Authorization", "Bearer "+target.Secret)
		}
	},
	refusals: map[int]string{
		http.StatusUnauthorized: "ntfy does not accept the access token",
		http.StatusForbidden:    "ntfy needs an access token for this topic",
	},
}

var discord = service{
	name: "Discord",
	check: func(_ context.Context, _ *Sender, target *Target) error {
		parsed, err := parse(target.Address)
		if err == nil && !strings.Contains(parsed.Path, "/api/webhooks/") {
			err = errors.New("this is not the address of a Discord webhook. Copy it in Discord with \"Copy Webhook URL\"")
		}
		return err
	},
	request: func(target Target, message Message) (string, any) {
		embed := map[string]any{
			"title": message.title(), "description": message.text(), "color": message.color(), "timestamp": message.At.UTC().Format(time.RFC3339),
		}
		if link := message.address(); link != "" {
			embed["url"] = link
		}
		return target.Address, map[string]any{
			"username": "MagiRack", "embeds": []any{embed}, "allowed_mentions": map[string]any{"parse": []string{}},
		}
	},
	refusals: map[int]string{
		http.StatusUnauthorized: "Discord does not know this webhook",
		http.StatusNotFound:     "Discord does not know this webhook",
	},
}

var telegramBot = service{
	name: "Telegram",
	check: func(ctx context.Context, sender *Sender, target *Target) error {
		if target.Address == "" {
			target.Address = telegram
		}
		if target.Secret == "" {
			return errors.New("the token of your bot is missing")
		}
		if target.Chat != "" {
			return nil
		}
		var err error
		target.Chat, err = sender.findChat(ctx, *target)
		return err
	},
	request: func(target Target, message Message) (string, any) {
		sign := map[string]string{"failed": "🔴", "warning": "🟡"}[message.level()]
		if sign == "" {
			sign = "🟢"
		}
		text := sign + " " + message.title() + "\n" + message.text()
		if link := message.address(); link != "" {
			text += "\n" + link
		}
		return telegramCall(target, "sendMessage"), map[string]any{
			"chat_id": target.Chat, "text": text, "link_preview_options": map[string]bool{"is_disabled": true},
		}
	},
	refusals: telegramRefusals,
}

var telegramRefusals = map[int]string{
	http.StatusUnauthorized: "Telegram does not know this token",
	http.StatusNotFound:     "Telegram does not know this token",
	http.StatusBadRequest:   "Telegram cannot find the chat. Send your bot a message and try again",
	http.StatusForbidden:    "the bot may not write to this chat. Send it a message and try again",
}

func telegramCall(target Target, method string) string {
	return target.Address + "/bot" + url.PathEscape(target.Secret) + "/" + method
}

// findChat returns the chat of the last message that the bot got.
func (s *Sender) findChat(ctx context.Context, target Target) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, telegramCall(target, "getUpdates"), nil)
	if err != nil {
		return "", errors.New("this is not the token of a bot")
	}
	content, err := s.answer(request, service{name: "Telegram", refusals: telegramRefusals})
	if err != nil {
		return "", err
	}
	type message struct {
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
	}
	var updates struct {
		Result []struct {
			Message     *message `json:"message"`
			ChannelPost *message `json:"channel_post"`
			Member      *message `json:"my_chat_member"`
		} `json:"result"`
	}
	if err := json.Unmarshal(content, &updates); err != nil {
		return "", errors.New("Telegram gives an unexpected answer")
	}
	var chat int64
	for _, update := range updates.Result {
		for _, found := range []*message{update.Message, update.ChannelPost, update.Member} {
			if found != nil && found.Chat.ID != 0 {
				chat = found.Chat.ID
			}
		}
	}
	if chat == 0 {
		return "", errors.New("your bot has no message yet. Write something to it in Telegram and try again")
	}
	return strconv.FormatInt(chat, 10), nil
}

var gotify = service{
	name: "Gotify",
	check: func(ctx context.Context, sender *Sender, target *Target) error {
		if target.Secret == "" {
			return errors.New("the token of the application is missing")
		}
		return checkAddress(ctx, sender, target)
	},
	request: func(target Target, message Message) (string, any) {
		priority := map[string]int{"failed": 8, "warning": 5}[message.level()]
		body := map[string]any{"title": message.title(), "message": message.text(), "priority": max(priority, 2)}
		if link := message.address(); link != "" {
			body["extras"] = map[string]any{"client::notification": map[string]any{"click": map[string]string{"url": link}}}
		}
		return strings.TrimRight(target.Address, "/") + "/message", body
	},
	sign: func(target Target, header http.Header, _ []byte, _ time.Time) {
		header.Set("X-Gotify-Key", target.Secret)
	},
	refusals: map[int]string{
		http.StatusUnauthorized: "Gotify does not accept the token",
		http.StatusForbidden:    "Gotify does not accept the token",
	},
}
