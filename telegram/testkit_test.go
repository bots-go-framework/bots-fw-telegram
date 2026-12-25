package telegram

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/bots-go-framework/bots-api-telegram/tgbotapi"
	"github.com/bots-go-framework/bots-fw-store/botsfwstore/botsfwstoretest"
	"github.com/bots-go-framework/bots-fw-telegram-models/botsfwtgmodels"
	"github.com/bots-go-framework/bots-fw/botinput"
	"github.com/bots-go-framework/bots-fw/botsfw"
)

const (
	testBotToken = "123456:PRIVATE-BOT-TOKEN"
	testChatID   = int64(123)
	okMessage    = `{"ok":true,"result":{"message_id":9,"chat":{"id":123,"type":"private"}}}`
	okTrue       = `{"ok":true,"result":true}`
)

// newTestWebhookContext builds a real tgWebhookContext for an update, backed by
// the given HTTP client in place of the Telegram API.
func newTestWebhookContext(
	t *testing.T, ctx context.Context, client *http.Client, update *tgbotapi.Update, chatInstances ChatInstanceStore,
) *tgWebhookContext {
	t.Helper()
	input, err := NewTelegramWebhookInput(update, nil)
	if err != nil {
		t.Fatalf("NewTelegramWebhookInput() error = %v", err)
	}
	args := newTestContextArgs(ctx, client, input)
	whc, err := newTelegramWebhookContext(args, input.(TgWebhookInput), tgBotRecordsFieldsSetter{}, chatInstances)
	if err != nil {
		t.Fatalf("newTelegramWebhookContext() error = %v", err)
	}
	return whc
}

func newTestContextArgs(ctx context.Context, client *http.Client, input botinput.InputMessage) botsfw.CreateWebhookContextArgs {
	request := httptest.NewRequest(http.MethodPost, "/tg/hook?id=public-bot", nil).WithContext(ctx)
	appContext := redactionTestAppContext{}
	settings := &botsfw.BotSettings{Code: "public-bot", Token: testBotToken, Store: &botsfwstoretest.FakeStateStore{}}
	return botsfw.NewCreateWebhookContextArgs(
		request,
		appContext,
		botsfw.BotContext{AppContext: appContext, BotHost: redactionTestBotHost{client: client}, BotSettings: settings},
		input,
		settings.Store,
	)
}

type telegramCall struct {
	method string
	form   url.Values
}

// telegramAPI stands in for the Telegram Bot API: it records every request and
// answers with a canned response.
type telegramAPI struct {
	response string
	err      error
	calls    []telegramCall
}

func (a *telegramAPI) client() *http.Client { return &http.Client{Transport: a} }

func (a *telegramAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.HasPrefix(r.URL.Path, "/bot"+testBotToken+"/") {
		return nil, io.ErrUnexpectedEOF
	}
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	a.calls = append(a.calls, telegramCall{method: r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:], form: r.PostForm})
	if a.err != nil {
		return nil, a.err
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(a.response)),
	}, nil
}

// memoryChatInstances is a ChatInstanceStore keeping records in a map.
type memoryChatInstances struct {
	records map[string]botsfwtgmodels.TgChatInstanceData
	getErr  error
	saveErr error
	gets    int
	saves   int
}

func (s *memoryChatInstances) Get(_ context.Context, botCode, id string) (botsfwtgmodels.TgChatInstanceData, bool, error) {
	s.gets++
	data, found := s.records[botCode+":"+id]
	return data, found, s.getErr
}

func (s *memoryChatInstances) Save(_ context.Context, botCode, id string, data botsfwtgmodels.TgChatInstanceData) error {
	s.saves++
	if s.saveErr != nil {
		return s.saveErr
	}
	if s.records == nil {
		s.records = make(map[string]botsfwtgmodels.TgChatInstanceData)
	}
	s.records[botCode+":"+id] = data
	return nil
}

func testUser() *tgbotapi.User {
	return &tgbotapi.User{ID: 7, FirstName: "Jane", LastName: "Doe", UserName: "jdoe", LanguageCode: "fr", IsBot: true}
}

// testMessage returns a contentless message; content sets the part under test.
func testMessage(content func(*tgbotapi.Message)) *tgbotapi.Message {
	m := &tgbotapi.Message{
		MessageID: 5,
		Date:      1700000000,
		From:      testUser(),
		Chat:      &tgbotapi.Chat{ID: testChatID, Type: "private"},
	}
	if content != nil {
		content(m)
	}
	return m
}

func withText(text string) func(*tgbotapi.Message) {
	return func(m *tgbotapi.Message) { m.Text = text }
}

func textUpdate() *tgbotapi.Update {
	return &tgbotapi.Update{UpdateID: 1, Message: testMessage(withText("hi"))}
}

func callbackUpdate(change func(*tgbotapi.CallbackQuery)) *tgbotapi.Update {
	q := &tgbotapi.CallbackQuery{ID: "cb1", From: testUser(), Data: "menu?x=1", Message: testMessage(nil)}
	if change != nil {
		change(q)
	}
	return &tgbotapi.Update{UpdateID: 2, CallbackQuery: q}
}

func inlineCallbackUpdate() *tgbotapi.Update {
	return callbackUpdate(func(q *tgbotapi.CallbackQuery) {
		q.Message = nil
		q.InlineMessageID = "inline1"
		q.ChatInstance = "ci1"
	})
}

func inlineQueryUpdate() *tgbotapi.Update {
	return &tgbotapi.Update{UpdateID: 3, InlineQuery: &tgbotapi.InlineQuery{ID: "iq1", From: testUser(), Query: "find", Offset: "10"}}
}

// wantPanic runs f and fails unless it panics with a message containing want.
func wantPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		var text string
		switch r := recover().(type) {
		case nil:
			t.Fatalf("no panic, want one containing %q", want)
		case error:
			text = r.Error()
		case string:
			text = r
		default:
			t.Fatalf("panic value of unexpected type %T: %v", r, r)
		}
		if !strings.Contains(text, want) {
			t.Fatalf("panic = %q, want it to contain %q", text, want)
		}
	}()
	f()
}

func equal[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func wantErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want one containing %q", err, want)
	}
}
