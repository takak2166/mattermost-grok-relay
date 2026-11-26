package relay

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/takak2166/mattermost-grok-relay/internal/config"
	"github.com/takak2166/mattermost-grok-relay/internal/webhook"
)

func testForwarderConfig(t *testing.T) config.Config {
	t.Helper()
	cfg, err := config.Load(config.LoadOptions{
		ConfigJSON: `{"bots":[{"id":"orimar","url_env":"MM_URL_ORIMAR","token_env":"MM_TOKEN_ORIMAR","key_env":"MM_KEY_ORIMAR"}]}`,
		LookupEnv: func(name string) (string, bool) {
			switch name {
			case "MM_URL_ORIMAR":
				return "https://grok.example.invalid/routines/orimar/inbound", true
			case "MM_TOKEN_ORIMAR":
				return "mattermost-bot-token-value", true
			case "MM_KEY_ORIMAR":
				return "inbound-webhook-key-value", true
			default:
				return "", false
			}
		},
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return cfg
}

func TestForwarderUnknownBotLogsFailClass(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	f := NewForwarder(config.Config{}, &webhook.Client{Logger: logger})

	result := f.HandlePost(context.Background(), "missing-bot", &model.Post{Id: "p1"}, "@alice")
	if result.FailClass != webhook.FailClassUnknownBot {
		t.Fatalf("FailClass = %q", result.FailClass)
	}
	out := buf.String()
	if !strings.Contains(out, webhook.FailClassUnknownBot) {
		t.Fatalf("log = %s", out)
	}
}

func TestForwarderUsesWebhookKeyNotToken(t *testing.T) {
	t.Parallel()
	var gotAuth string
	client := &webhook.Client{
		DoPost: func(_ context.Context, _ *http.Client, req *http.Request) (*http.Response, error) {
			gotAuth = req.Header.Get("Authorization")
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		},
	}
	f := NewForwarder(testForwarderConfig(t), client)
	post := &model.Post{Id: "p1", ChannelId: "c1", UserId: "u1", Message: "hi"}
	result := f.HandlePost(context.Background(), "orimar", post, "@alice")
	if !result.Success {
		t.Fatalf("result = %+v", result)
	}
	if gotAuth != "Bearer inbound-webhook-key-value" {
		t.Fatalf("auth = %q, want webhook key as Bearer", gotAuth)
	}
	if strings.Contains(gotAuth, "mattermost-bot-token") {
		t.Fatal("mattermost token leaked into outbound auth")
	}
}
