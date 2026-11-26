package config

import (
	_ "embed"
	"errors"
	"io/fs"
	"strings"
	"testing"
)

//go:embed testdata/example.json
var exampleConfigJSON []byte

func testLookup(env map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := env[key]
		return v, ok
	}
}

func defaultBotEnv() map[string]string {
	return map[string]string{
		"MM_URL_ORIMAR":   testWebhook,
		"MM_TOKEN_ORIMAR": testToken,
		"MM_KEY_ORIMAR":   testWebhookKey,
	}
}

func TestLoadExampleFixture(t *testing.T) {
	t.Parallel()

	cfg, err := Load(LoadOptions{
		ConfigJSON: string(exampleConfigJSON),
		LookupEnv: testLookup(map[string]string{
			"RELAY_BOT_WEBHOOK_URL_ORIMAR": testWebhook,
			"RELAY_BOT_TOKEN_ORIMAR":       testToken,
			"RELAY_BOT_WEBHOOK_KEY_ORIMAR": testWebhookKey,
		}),
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Bots[0].ID != "orimar-bot-user-id" {
		t.Fatalf("id = %q", cfg.Bots[0].ID)
	}
}

func TestApplySourcesPrecedence(t *testing.T) {
	t.Parallel()

	env := map[string]string{
		"RELAY_CONFIG":      "/env/config.json",
		"RELAY_CONFIG_JSON": `{"bots":[]}`,
	}
	lookup := testLookup(env)

	opts := LoadOptions{LookupEnv: lookup}
	opts.ApplySources("/flag/config.json")
	if opts.ConfigPath != "/flag/config.json" || opts.ConfigJSON != "" {
		t.Fatalf("flag path: %+v", opts)
	}

	opts = LoadOptions{LookupEnv: lookup}
	opts.ApplySources("")
	if opts.ConfigPath != "/env/config.json" || opts.ConfigJSON != "" {
		t.Fatalf("RELAY_CONFIG: %+v", opts)
	}

	delete(env, "RELAY_CONFIG")
	opts = LoadOptions{LookupEnv: lookup}
	opts.ApplySources("")
	if opts.ConfigJSON == "" || opts.ConfigPath != "" {
		t.Fatalf("RELAY_CONFIG_JSON: %+v", opts)
	}
}

func TestLoadSuccessFromJSON(t *testing.T) {
	t.Parallel()

	cfg, err := Load(LoadOptions{
		ConfigJSON: `{"bots":[{"id":"orimar","url_env":"MM_URL_ORIMAR","token_env":"MM_TOKEN_ORIMAR","key_env":"MM_KEY_ORIMAR"}]}`,
		LookupEnv:  testLookup(defaultBotEnv()),
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Bots) != 1 {
		t.Fatalf("bots len = %d, want 1", len(cfg.Bots))
	}
	if cfg.Bots[0].ID != "orimar" {
		t.Fatalf("id = %q", cfg.Bots[0].ID)
	}
	if cfg.Bots[0].Token.Value() != testToken {
		t.Fatalf("token mismatch")
	}
	if cfg.Bots[0].WebhookURL.Value() != testWebhook {
		t.Fatalf("webhook mismatch")
	}
	if cfg.Bots[0].WebhookKey.Value() != testWebhookKey {
		t.Fatalf("webhook key mismatch")
	}
}

func TestLoadSuccessFromURLAndTokenFiles(t *testing.T) {
	t.Parallel()

	files := map[string][]byte{
		"/etc/relay/config.json":  []byte(`{"bots":[{"id":"beta","url_file":"/run/secrets/beta/url","token_file":"/run/secrets/beta/token","key_file":"/run/secrets/beta/key"}]}`),
		"/run/secrets/beta/url":   []byte("  https://grok.example.invalid/hook/beta  \n"),
		"/run/secrets/beta/token": []byte("  file-token-value  \n"),
		"/run/secrets/beta/key":   []byte("  file-webhook-key-value  \n"),
	}

	cfg, err := Load(LoadOptions{
		ConfigPath: "/etc/relay/config.json",
		ReadFile: func(path string) ([]byte, error) {
			data, ok := files[path]
			if !ok {
				return nil, errors.New("not found")
			}
			return data, nil
		},
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Bots[0].Token.Value() != "file-token-value" {
		t.Fatalf("token = %q", cfg.Bots[0].Token.Value())
	}
	if cfg.Bots[0].WebhookURL.Value() != "https://grok.example.invalid/hook/beta" {
		t.Fatalf("webhook = %q", cfg.Bots[0].WebhookURL.Value())
	}
	if cfg.Bots[0].WebhookKey.Value() != "file-webhook-key-value" {
		t.Fatalf("webhook key = %q", cfg.Bots[0].WebhookKey.Value())
	}
}

func TestLoadAddsBotWithoutCodeChange(t *testing.T) {
	t.Parallel()

	const twoBots = `{
	  "bots": [
	    {"id":"orimar","url_env":"U_ORIMAR","token_env":"T_ORIMAR","key_env":"K_ORIMAR"},
	    {"id":"helper","url_env":"U_HELPER","token_env":"T_HELPER","key_env":"K_HELPER"}
	  ]
	}`

	env := map[string]string{
		"U_ORIMAR": "https://grok.example.invalid/hook/orimar",
		"T_ORIMAR": "tok-a",
		"K_ORIMAR": "key-a",
		"U_HELPER": "https://grok.example.invalid/hook/helper",
		"T_HELPER": "tok-b",
		"K_HELPER": "key-b",
	}
	cfg, err := Load(LoadOptions{
		ConfigJSON: twoBots,
		LookupEnv:  testLookup(env),
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Bots) != 2 {
		t.Fatalf("bots len = %d, want 2", len(cfg.Bots))
	}
	if cfg.Bots[0].ID != "orimar" || cfg.Bots[1].ID != "helper" {
		t.Fatalf("ids = %q, %q", cfg.Bots[0].ID, cfg.Bots[1].ID)
	}
	if cfg.Bots[0].WebhookURL.Value() != env["U_ORIMAR"] || cfg.Bots[1].WebhookURL.Value() != env["U_HELPER"] {
		t.Fatalf("webhook mismatch")
	}
	if cfg.Bots[0].Token.Value() != "tok-a" || cfg.Bots[1].Token.Value() != "tok-b" {
		t.Fatalf("token mismatch")
	}
}

func TestApplySourcesNilLookupEnvDoesNotPanic(t *testing.T) {
	t.Parallel()
	opts := LoadOptions{}
	opts.ApplySources("")
}

func TestApplySourcesUsesRelayConfigJSONEnv(t *testing.T) {
	t.Parallel()
	opts := LoadOptions{LookupEnv: testLookup(map[string]string{
		"RELAY_CONFIG_JSON": `{"bots":[]}`,
	})}
	opts.ApplySources("")
	if opts.ConfigJSON == "" {
		t.Fatal("expected RELAY_CONFIG_JSON to be applied")
	}
}

func TestLoadRejectsLegacyWebhookURLField(t *testing.T) {
	t.Parallel()

	_, err := Load(LoadOptions{
		ConfigJSON: `{"bots":[{"id":"a","webhook_url":"https://grok.example.invalid/h","token_env":"T","key_env":"K"}]}`,
		LookupEnv:  testLookup(map[string]string{"T": testToken, "K": testWebhookKey}),
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("error = %q", err.Error())
	}
}

func TestLoadErrorsDoNotLeakWebhookURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		url  string
	}{
		{
			name: "invalid scheme",
			url:  "http://grok.example.invalid/secret-path?key=must-not-leak",
		},
		{
			name: "unparseable url value",
			url:  "not-a-url-secret-value-must-not-leak",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := Load(LoadOptions{
				ConfigJSON: `{"bots":[{"id":"x","url_env":"SECRET_URL","token_env":"T","key_env":"K"}]}`,
				LookupEnv: testLookup(map[string]string{
					"SECRET_URL": tt.url,
					"T":          testToken,
					"K":          testWebhookKey,
				}),
			})
			if err == nil {
				t.Fatal("expected error")
			}
			msg := err.Error()
			if strings.Contains(msg, tt.url) {
				t.Fatalf("error leaked webhook URL: %q", msg)
			}
			if !strings.Contains(msg, `id "x"`) {
				t.Fatalf("error should mention bot id: %q", msg)
			}
		})
	}
}

func TestLoadFailClosed(t *testing.T) {
	t.Parallel()

	baseEnv := map[string]string{
		"U": testWebhook,
		"T": testToken,
		"K": testWebhookKey,
	}

	tests := []struct {
		name string
		opts LoadOptions
		want string
	}{
		{
			name: "no source",
			opts: LoadOptions{},
			want: "set RELAY_CONFIG",
		},
		{
			name: "missing file",
			opts: LoadOptions{
				ConfigPath: "/missing/config.json",
				ReadFile:   func(string) ([]byte, error) { return nil, fs.ErrNotExist },
			},
			want: "read \"/missing/config.json\"",
		},
		{
			name: "mutually exclusive sources",
			opts: LoadOptions{
				ConfigPath: "/a.json",
				ConfigJSON: `{"bots":[]}`,
			},
			want: "mutually exclusive",
		},
		{
			name: "unknown json field",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","token_envv":"T"}]}`,
			},
			want: "invalid JSON",
		},
		{
			name: "legacy webhook_url field",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","webhook_url":"https://grok.example.invalid/h","token_env":"T","key_env":"K"}]}`,
			},
			want: "invalid JSON",
		},
		{
			name: "invalid webhook scheme",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","token_env":"T","key_env":"K"}]}`,
				LookupEnv: testLookup(map[string]string{
					"U": "http://grok.example.invalid/h",
					"T": testToken,
					"K": testWebhookKey,
				}),
			},
			want: "valid https URL",
		},
		{
			name: "invalid webhook value",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","token_env":"T","key_env":"K"}]}`,
				LookupEnv: testLookup(map[string]string{
					"U": "not-a-url",
					"T": testToken,
					"K": testWebhookKey,
				}),
			},
			want: "valid https URL",
		},
		{
			name: "webhook missing hostname",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","token_env":"T","key_env":"K"}]}`,
				LookupEnv: testLookup(map[string]string{
					"U": "https://:443/hook",
					"T": testToken,
					"K": testWebhookKey,
				}),
			},
			want: "valid https URL",
		},
		{
			name: "trailing json after config",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","token_env":"T","key_env":"K"}]} {"bots":[]}`,
				LookupEnv:  testLookup(baseEnv),
			},
			want: "trailing data",
		},
		{
			name: "second bot validation index",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"ok","url_env":"U1","token_env":"T1","key_env":"K1"},{"id":"","url_env":"U2","token_env":"T2","key_env":"K2"}]}`,
				LookupEnv: testLookup(map[string]string{
					"U1": testWebhook, "T1": testToken, "K1": testWebhookKey,
					"U2": testWebhook, "T2": testToken, "K2": testWebhookKey,
				}),
			},
			want: "bots[1]",
		},
		{
			name: "url file missing",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_file":"/missing/url","token_env":"T","key_env":"K"}]}`,
				LookupEnv:  testLookup(map[string]string{"T": testToken, "K": testWebhookKey}),
				ReadFile: func(path string) ([]byte, error) {
					return nil, fs.ErrNotExist
				},
			},
			want: "read url file",
		},
		{
			name: "token file missing",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","token_file":"/missing/token","key_env":"K"}]}`,
				LookupEnv:  testLookup(map[string]string{"U": testWebhook, "K": testWebhookKey}),
				ReadFile: func(path string) ([]byte, error) {
					return nil, fs.ErrNotExist
				},
			},
			want: "read token file",
		},
		{
			name: "invalid json",
			opts: LoadOptions{ConfigJSON: `{`},
			want: "invalid JSON",
		},
		{
			name: "empty bots",
			opts: LoadOptions{ConfigJSON: `{"bots":[]}`},
			want: "at least one bot",
		},
		{
			name: "missing id",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"url_env":"U","token_env":"T","key_env":"K"}]}`,
				LookupEnv:  testLookup(baseEnv),
			},
			want: "id is required",
		},
		{
			name: "missing url source",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","token_env":"T","key_env":"K"}]}`,
				LookupEnv:  testLookup(map[string]string{"T": testToken, "K": testWebhookKey}),
			},
			want: "url_env or url_file is required",
		},
		{
			name: "both url sources",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","url_file":"/x","token_env":"T","key_env":"K"}]}`,
			},
			want: "only one of url_env or url_file",
		},
		{
			name: "empty url env",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"EMPTY_URL","token_env":"T","key_env":"K"}]}`,
				LookupEnv: testLookup(map[string]string{
					"EMPTY_URL": "",
					"T":         testToken,
					"K":         testWebhookKey,
				}),
			},
			want: "missing or empty",
		},
		{
			name: "missing token source",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U"}]}`,
				LookupEnv:  testLookup(map[string]string{"U": testWebhook}),
			},
			want: "token_env or token_file is required",
		},
		{
			name: "both token sources",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","token_env":"T","key_env":"K","token_file":"/x"}]}`,
				LookupEnv:  testLookup(map[string]string{"U": testWebhook, "K": testWebhookKey}),
			},
			want: "only one of token_env or token_file",
		},
		{
			name: "duplicate id",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"dup","url_env":"U1","token_env":"T1","key_env":"K1"},{"id":"dup","url_env":"U2","token_env":"T2","key_env":"K2"}]}`,
				LookupEnv: testLookup(map[string]string{
					"U1": testWebhook, "T1": testToken, "K1": testWebhookKey,
					"U2": testWebhook, "T2": testToken, "K2": testWebhookKey,
				}),
			},
			want: `duplicate bot id "dup"`,
		},
		{
			name: "empty token env",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","token_env":"EMPTY"}]}`,
				LookupEnv: testLookup(map[string]string{
					"U": testWebhook,
				}),
			},
			want: "missing or empty",
		},
		{
			name: "whitespace only token file",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","token_file":"/secrets/token","key_env":"K"}]}`,
				LookupEnv:  testLookup(map[string]string{"U": testWebhook, "K": testWebhookKey}),
				ReadFile: func(string) ([]byte, error) {
					return []byte("   \n"), nil
				},
			},
			want: "token is empty",
		},
		{
			name: "whitespace only url file",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_file":"/secrets/url","token_env":"T","key_env":"K"}]}`,
				LookupEnv:  testLookup(map[string]string{"T": testToken, "K": testWebhookKey}),
				ReadFile: func(string) ([]byte, error) {
					return []byte("   \n"), nil
				},
			},
			want: "url value is empty",
		},
		{
			name: "webhook with userinfo",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","token_env":"T","key_env":"K"}]}`,
				LookupEnv: testLookup(map[string]string{
					"U": "https://user:pass@grok.example.invalid/h",
					"T": testToken,
					"K": testWebhookKey,
				}),
			},
			want: "valid https URL",
		},
		{
			name: "missing key source",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","token_env":"T"}]}`,
				LookupEnv:  testLookup(map[string]string{"U": testWebhook, "T": testToken}),
			},
			want: "key_env or key_file is required",
		},
		{
			name: "both key sources",
			opts: LoadOptions{
				ConfigJSON: `{"bots":[{"id":"a","url_env":"U","token_env":"T","key_env":"K","key_file":"/x"}]}`,
				LookupEnv:  testLookup(map[string]string{"U": testWebhook, "T": testToken, "K": testWebhookKey}),
			},
			want: "only one of key_env or key_file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := Load(tt.opts)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tt.want)
			}
		})
	}
}

func TestBotErrorMessagesDoNotLeakLoadedSecrets(t *testing.T) {
	t.Parallel()

	secret := "loaded-but-must-not-appear"
	_, err := Load(LoadOptions{
		ConfigJSON: `{"bots":[{"id":"","url_env":"U","token_env":"T","key_env":"K"}]}`,
		LookupEnv: testLookup(map[string]string{
			"U": testWebhook,
			"T": secret,
			"K": testWebhookKey,
		}),
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaked token: %q", err.Error())
	}
	if strings.Contains(err.Error(), testWebhook) {
		t.Fatalf("error leaked webhook URL: %q", err.Error())
	}
}
