package telegram

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bots-go-framework/bots-fw/botsfw"
	"github.com/bots-go-framework/bots-fw/botsfwconst"
	"github.com/strongo/i18n"
)

type botContexts struct {
	bot *botsfw.BotContext
	err error
}

func (p botContexts) GetBotContext(context.Context, botsfwconst.Platform, string) (*botsfw.BotContext, error) {
	return p.bot, p.err
}

type driverFunc func(http.ResponseWriter, *http.Request, botsfw.WebhookHandler)

func (driverFunc) RegisterWebhookHandlers(botsfw.HttpRouter, string, ...botsfw.WebhookHandler) {}
func (f driverFunc) HandleWebhook(w http.ResponseWriter, r *http.Request, h botsfw.WebhookHandler) {
	f(w, r, h)
}

// muxRouter serves the registered routes with a real http.ServeMux.
type muxRouter struct{ *http.ServeMux }

func (m muxRouter) Handle(method, path string, handler http.HandlerFunc) {
	m.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { handler(w, r) })
}

type failingWriter struct{ http.ResponseWriter }

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("connection closed") }

type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (failingBody) Close() error             { return errors.New("close failed") }

func noTranslator(context.Context) i18n.Translator { return nil }

func testBot(change func(*botsfw.BotSettings)) *botsfw.BotContext {
	settings := &botsfw.BotSettings{Code: "public-bot", Token: testBotToken}
	if change != nil {
		change(settings)
	}
	return &botsfw.BotContext{BotSettings: settings}
}

func newTestRoutes(driver botsfw.WebhookDriver, bots botContexts, client *http.Client, opts ...TgWebhookHandlerOption) http.Handler {
	h := NewTelegramWebhookHandler(bots, noTranslator, testChatInstanceStore{}, opts...)
	router := muxRouter{http.NewServeMux()}
	h.RegisterHttpHandlers(driver, redactionTestBotHost{client: client}, router, "/bot/")
	return router
}

func serve(h http.Handler, method, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, target, nil))
	return w
}

func TestHandleWebhookRequest(t *testing.T) {
	var handled int
	routes := newTestRoutes(driverFunc(func(w http.ResponseWriter, _ *http.Request, h botsfw.WebhookHandler) {
		handled++
		if _, ok := h.(tgWebhookHandler); !ok {
			t.Errorf("driver got handler %T", h)
		}
		w.WriteHeader(http.StatusAccepted)
	}), botContexts{}, nil)

	equal(t, "GET status", serve(routes, http.MethodGet, "/bot/tg/hook").Code, http.StatusMethodNotAllowed)
	equal(t, "handled after GET", handled, 0)
	equal(t, "POST status", serve(routes, http.MethodPost, "/bot/tg/hook").Code, http.StatusAccepted)
	equal(t, "handled after POST", handled, 1)
}

func TestHandleWebhookRequest_RecoversFromPanic(t *testing.T) {
	ctx, logs := captureRedactionLogs(t)
	routes := newTestRoutes(driverFunc(func(http.ResponseWriter, *http.Request, botsfw.WebhookHandler) {
		panic("PRIVATE-PANIC")
	}), botContexts{}, nil)
	routes.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/bot/tg/hook", nil).WithContext(ctx))
	if !strings.Contains(logs(), "Unhandled panic in Telegram handler: panic_type=string") {
		t.Errorf("panic was not logged: %s", logs())
	}
	assertLogOmits(t, logs(), "PRIVATE-PANIC")
}

func TestTestTimeNow(t *testing.T) {
	w := serve(newTestRoutes(fakeWebhookDriver{}, botContexts{}, nil), http.MethodGet, "/bot/tg/test/time-now")
	if !strings.HasPrefix(w.Body.String(), "Test: 20") {
		t.Errorf("body = %q", w.Body.String())
	}
	ctx, logs := captureRedactionLogs(t)
	httpHandlerTestTimeNow(failingWriter{}, httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx))
	if !strings.Contains(logs(), "Failed to write test response: connection closed") {
		t.Errorf("write failure was not logged: %s", logs())
	}
}

func TestSetWebhook(t *testing.T) {
	withFleetWebhookSecret(t, "")
	const target = "https://bots.example/bot/tg/set-webhook?code=public-bot"

	t.Run("registers the public hook URL with the secret", func(t *testing.T) {
		api := &telegramAPI{response: `{"ok":true,"result":true,"description":"Webhook was set"}`}
		routes := newTestRoutes(fakeWebhookDriver{}, botContexts{bot: testBot(func(s *botsfw.BotSettings) { s.WebhookSecretToken = "s3cret" })}, api.client())
		w := serve(routes, http.MethodGet, target)
		equal(t, "status", w.Code, http.StatusOK)
		if !strings.Contains(w.Body.String(), "Description: Webhook was set\nContent: true") {
			t.Errorf("body = %s", w.Body)
		}
		call := api.calls[0]
		equal(t, "method", call.method, "setWebhook")
		equal(t, "url", call.form.Get("url"), "https://bots.example/bot/tg/hook?id=public-bot")
		equal(t, "secret_token", call.form.Get("secret_token"), "s3cret")
		if allowed := call.form.Get("allowed_updates"); !strings.Contains(allowed, `"callback_query"`) {
			t.Errorf("allowed_updates = %s", allowed)
		}
	})
	t.Run("warns when there is no secret", func(t *testing.T) {
		ctx, logs := captureRedactionLogs(t)
		api := &telegramAPI{response: okTrue}
		routes := newTestRoutes(fakeWebhookDriver{}, botContexts{bot: testBot(nil)}, api.client())
		routes.ServeHTTP(failingWriter{httptest.NewRecorder()}, httptest.NewRequest(http.MethodGet, target, nil).WithContext(ctx))
		for _, want := range []string{"WITHOUT a secret_token", "Failed to write error to response: connection closed"} {
			if !strings.Contains(logs(), want) {
				t.Errorf("logs do not contain %q: %s", want, logs())
			}
		}
	})
	for _, tt := range []struct {
		name   string
		target string
		bots   botContexts
		status int
	}{
		{"no bot code", "/bot/tg/set-webhook", botContexts{}, http.StatusBadRequest},
		{"unknown bot", target, botContexts{err: errors.New("PRIVATE")}, http.StatusInternalServerError},
		{"Telegram failure", target, botContexts{bot: testBot(nil)}, http.StatusInternalServerError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := &telegramAPI{err: errors.New("PRIVATE")}
			w := serve(newTestRoutes(fakeWebhookDriver{}, tt.bots, api.client()), http.MethodGet, tt.target)
			equal(t, "status", w.Code, tt.status)
			assertLogOmits(t, w.Body.String(), "PRIVATE")
		})
	}
}

func TestWebhookSecretFromEnvironment(t *testing.T) {
	t.Setenv(EnvTelegramWebhookSecret, "from-env")
	equal(t, "effectiveWebhookSecret", effectiveWebhookSecret(nil), "from-env")
	for value, want := range map[string]bool{"true": true, " YES ": true, "1": true, "on": true, "": false, "false": false, "0": false} {
		t.Setenv(EnvTelegramRequireWebhookSecret, value)
		if got := resolveRequireWebhookSecret(); got != want {
			t.Errorf("resolveRequireWebhookSecret() with %q = %t, want %t", value, got, want)
		}
	}
}

func TestGetBotContextAndInputs_Errors(t *testing.T) {
	request := func(body string) *http.Request {
		return httptest.NewRequest(http.MethodPost, "/bot/tg/hook?id=public-bot", strings.NewReader(body))
	}
	broken := request("")
	broken.Body = failingBody{}
	unknownBot := errors.New("unknown bot")

	for _, tt := range []struct {
		name    string
		bots    botContexts
		request *http.Request
		is      error
		want    string
	}{
		{"unknown bot", botContexts{err: unknownBot}, request(""), unknownBot, "unknown bot"},
		{"no secret header", botContexts{bot: testBot(func(s *botsfw.BotSettings) { s.WebhookSecretToken = "x" })}, request(""), nil, "invalid or missing"},
		{"unreadable body", botContexts{bot: testBot(nil)}, broken, nil, "failed to read request body: read failed"},
		{"unsupported update", botContexts{bot: testBot(nil)}, request(`{"update_id":1}`), botsfw.ErrNotImplemented, ""},
		{"unsupported message", botContexts{bot: testBot(nil)}, request(`{"update_id":1,"message":{"message_id":1}}`), botsfw.ErrNotImplemented, "telegram input is <nil>"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := NewTelegramWebhookHandler(tt.bots, noTranslator, testChatInstanceStore{})
			_, entries, err := h.GetBotContextAndInputs(context.Background(), tt.request)
			wantErr(t, err, tt.want)
			if tt.is != nil && !errors.Is(err, tt.is) {
				t.Errorf("error = %v, want %v", err, tt.is)
			}
			if entries != nil {
				t.Errorf("entries = %v, want none", entries)
			}
		})
	}
}

func TestHandleUnmatched(t *testing.T) {
	h := tgWebhookHandler{}
	m := h.HandleUnmatched(chatInstanceContext(t, callbackUpdate(nil), testChatInstanceStore{}))
	answer, ok := m.BotMessage.(CallbackAnswer)
	if !ok || !answer.ShowAlert || !strings.Contains(answer.Text, "Not matched to any command") {
		t.Errorf("BotMessage = %#v, want an alert", m.BotMessage)
	}
	if m = h.HandleUnmatched(chatInstanceContext(t, textUpdate(), testChatInstanceStore{})); m.BotMessage != nil || m.Text != "" {
		t.Errorf("reply to unmatched text = %+v, want none", m)
	}
}

func TestResponderSelection(t *testing.T) {
	forRouter, forContext := &recordingResponder{}, &recordingResponder{}
	h := NewTelegramWebhookHandler(botContexts{}, noTranslator, testChatInstanceStore{},
		WithRouterResponderTransform(func(botsfw.WebhookContext, botsfw.WebhookResponder) botsfw.WebhookResponder { return forRouter }),
		WithResponderTransform(func(botsfw.WebhookContext, botsfw.WebhookResponder) botsfw.WebhookResponder { return forContext }),
	).(tgWebhookHandler)

	whc, err := h.CreateWebhookContext(newTestContextArgs(context.Background(), nil, mustInput(t, textUpdate())))
	if err != nil {
		t.Fatal(err)
	}
	responder := h.GetResponder(httptest.NewRecorder(), whc)
	equal(t, "GetResponder", responder, botsfw.WebhookResponder(forContext))
	equal(t, "whc.Responder", whc.Responder(), botsfw.WebhookResponder(forContext))
	equal(t, "GetRouterResponder", h.GetRouterResponder(whc, responder), botsfw.WebhookResponder(forRouter))
	equal(t, "GetRouterResponder without a transform",
		h.GetRouterResponder(&tgWebhookContext{}, responder), botsfw.WebhookResponder(forContext))
}

func TestWebhookHandler_RejectsMisconfiguration(t *testing.T) {
	toNil := func(botsfw.WebhookContext, botsfw.WebhookResponder) botsfw.WebhookResponder { return nil }
	for _, tt := range []struct {
		want string
		f    func()
	}{
		{"botContextProvider == nil", func() { NewTelegramWebhookHandler(nil, nil, nil) }},
		{"translatorProvider == nil", func() { NewTelegramWebhookHandler(botContexts{}, nil, nil) }},
		{"chatInstances == nil", func() { NewTelegramWebhookHandler(botContexts{}, noTranslator, nil) }},
		{"transform == nil", func() { WithResponderTransform(nil) }},
		{"transform == nil", func() { WithRouterResponderTransform(nil) }},
		{"router == nil", func() { tgWebhookHandler{}.RegisterHttpHandlers(nil, nil, nil, "") }},
		{"Router WebhookResponderTransform returned nil", func() {
			tgWebhookHandler{routerResponderTransform: toNil}.GetResponder(nil, &tgWebhookContext{})
		}},
		{"WebhookResponderTransform returned nil", func() {
			tgWebhookHandler{responderTransform: toNil}.GetResponder(nil, &tgWebhookContext{})
		}},
		{"Expected tgWebhookContext, got: <nil>", func() { tgWebhookHandler{}.GetResponder(nil, nil) }},
	} {
		t.Run(tt.want, func(t *testing.T) { wantPanic(t, tt.want, tt.f) })
	}
}
