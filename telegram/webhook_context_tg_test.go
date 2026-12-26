package telegram

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/bots-go-framework/bots-api-telegram/tgbotapi"
	"github.com/bots-go-framework/bots-fw-store/botsfwmodels"
	"github.com/bots-go-framework/bots-fw-store/botsfwstore"
	"github.com/bots-go-framework/bots-fw-store/botsfwstore/botsfwstoretest"
	"github.com/bots-go-framework/bots-fw-telegram-models/botsfwtgmodels"
	"github.com/bots-go-framework/bots-fw/botinput"
	"github.com/bots-go-framework/bots-fw/botmsg"
	"github.com/bots-go-framework/bots-fw/botsfw"
	"github.com/bots-go-framework/bots-fw/mocks/mock_botinput"
	"github.com/strongo/i18n"
	"go.uber.org/mock/gomock"
)

func groupInstance() *memoryChatInstances {
	return &memoryChatInstances{records: map[string]botsfwtgmodels.TgChatInstanceData{
		"public-bot:ci1": NewTelegramChatInstance("ci1", -50, "fr-FR"),
	}}
}

func chatInstanceContext(t *testing.T, update *tgbotapi.Update, store ChatInstanceStore) *tgWebhookContext {
	return newTestWebhookContext(t, context.Background(), nil, update, store)
}

func TestNewTelegramWebhookContext_RequiresChatInstances(t *testing.T) {
	_, err := newTelegramWebhookContext(botsfw.CreateWebhookContextArgs{}, nil, nil, nil)
	wantErr(t, err, "chat instance store is required")
}

func TestWebhookContext_IsInGroup(t *testing.T) {
	inChat := func(chatType string) *tgbotapi.Update {
		update := textUpdate()
		update.Message.Chat.Type = chatType
		return update
	}
	buttonInSupergroup := &tgbotapi.Update{CallbackQuery: &tgbotapi.CallbackQuery{
		ID: "1", From: inChat("supergroup").Message.From, Message: inChat("supergroup").Message, ChatInstance: "not stored yet",
	}}
	for _, tt := range []struct {
		name   string
		update *tgbotapi.Update
		store  *memoryChatInstances
		want   bool
	}{
		{"private chat", textUpdate(), groupInstance(), false},
		{"group chat", inChat("group"), groupInstance(), true},
		{"supergroup", inChat("supergroup"), &memoryChatInstances{}, true},
		{"button in a supergroup", buttonInSupergroup, &memoryChatInstances{}, true},
		{"channel", inChat("channel"), &memoryChatInstances{}, false},
		{"inline callback in a known group", inlineCallbackUpdate(), groupInstance(), true},
		{"inline callback in an unknown chat", inlineCallbackUpdate(), &memoryChatInstances{}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := chatInstanceContext(t, tt.update, tt.store).IsInGroup()
			if err != nil {
				t.Fatal(err)
			}
			equal(t, "IsInGroup", got, tt.want)
		})
	}
	t.Run("store failure", func(t *testing.T) {
		down := errors.New("down")
		if _, err := chatInstanceContext(t, inlineCallbackUpdate(), &memoryChatInstances{getErr: down}).IsInGroup(); !errors.Is(err, down) {
			t.Errorf("error = %v, want %v", err, down)
		}
	})
}

func TestWebhookContext_ChatFromChatInstance(t *testing.T) {
	store := groupInstance()
	whc := chatInstanceContext(t, inlineCallbackUpdate(), store)
	for range 2 { // the second lookup must be served from the cache
		locale, chatID, err := whc.getLocalAndChatIDByChatInstance(context.Background())
		if locale != "fr-FR" || chatID != "-50" || err != nil {
			t.Fatalf("got %q, %q, %v", locale, chatID, err)
		}
	}
	equal(t, "store reads", store.gets, 1)
	equal(t, "isInGroup", whc.isInGroup(), true)
	equal(t, "BotChatID", whc.MustBotChatID(), "-50")

	t.Run("message carries a chat", func(t *testing.T) {
		update := callbackUpdate(func(q *tgbotapi.CallbackQuery) { q.ChatInstance = "ci1" })
		store := groupInstance()
		_, chatID, err := chatInstanceContext(t, update, store).getLocalAndChatIDByChatInstance(context.Background())
		if chatID != "" || err != nil || store.gets != 0 {
			t.Errorf("chatID=%q, err=%v, store reads=%d; want no lookup", chatID, err, store.gets)
		}
	})
	t.Run("store failure", func(t *testing.T) {
		down := errors.New("down")
		_, _, err := chatInstanceContext(t, inlineCallbackUpdate(), &memoryChatInstances{getErr: down}).
			getLocalAndChatIDByChatInstance(context.Background())
		if !errors.Is(err, down) {
			t.Errorf("error = %v, want %v", err, down)
		}
	})
}

type tgBotProfile struct{ botsfw.BotProfile }

func (tgBotProfile) NewBotChatData() botsfwmodels.BotChatData {
	return new(botsfwtgmodels.TgChatBaseData)
}

func (tgBotProfile) NewPlatformUserData() botsfwmodels.PlatformUserData {
	return new(botsfwtgmodels.TgPlatformUserBaseDbo)
}

// withChatData makes the context's store serve the given chat record.
func withChatData(whc *tgWebhookContext, chat *botsfwtgmodels.TgChatBaseData) {
	settings := whc.GetBotSettings()
	settings.Profile = tgBotProfile{}
	settings.Store.(*botsfwstoretest.FakeStateStore).EnsureLinkedFunc =
		func(context.Context, botsfwstore.LinkRequest) (botsfwstore.LinkedIdentity, error) {
			return botsfwstore.LinkedIdentity{ChatData: chat}, nil
		}
}

func TestCreateOrUpdateTgChatInstance(t *testing.T) {
	const key = "public-bot:ci1"
	callback := func() *tgbotapi.Update {
		return callbackUpdate(func(q *tgbotapi.CallbackQuery) { q.ChatInstance = "ci1" })
	}
	run := func(t *testing.T, update *tgbotapi.Update, store *memoryChatInstances) (*botsfwtgmodels.TgChatBaseData, error) {
		t.Helper()
		chat := new(botsfwtgmodels.TgChatBaseData)
		chat.PreferredLanguage = "en-US"
		whc := chatInstanceContext(t, update, store)
		withChatData(whc, chat)
		return chat, whc.CreateOrUpdateTgChatInstance()
	}

	t.Run("new instance is stored", func(t *testing.T) {
		store := &memoryChatInstances{}
		chat, err := run(t, callback(), store)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "GetTgChatInstanceID", chat.GetTgChatInstanceID(), "ci1")
		equal(t, "stored chat ID", store.records[key].GetTgChatID(), testChatID)
		equal(t, "stored language", store.records[key].GetPreferredLanguage(), "en-US")
	})
	t.Run("language change is stored", func(t *testing.T) {
		store := &memoryChatInstances{records: map[string]botsfwtgmodels.TgChatInstanceData{key: NewTelegramChatInstance("ci1", testChatID, "fr-FR")}}
		if _, err := run(t, callback(), store); err != nil {
			t.Fatal(err)
		}
		equal(t, "stored language", store.records[key].GetPreferredLanguage(), "en-US")
		equal(t, "saves", store.saves, 1)
	})
	t.Run("unchanged instance is not saved", func(t *testing.T) {
		store := &memoryChatInstances{records: map[string]botsfwtgmodels.TgChatInstanceData{key: NewTelegramChatInstance("ci1", testChatID, "en-US")}}
		if _, err := run(t, callback(), store); err != nil {
			t.Fatal(err)
		}
		equal(t, "saves", store.saves, 0)
	})
	t.Run("instance of another chat is rejected", func(t *testing.T) {
		store := groupInstance()
		_, err := run(t, callback(), store)
		wantErr(t, err, "does not match callback chat")
		equal(t, "saves", store.saves, 0)
	})
	for name, store := range map[string]*memoryChatInstances{
		"read failure":  {getErr: errors.New("down")},
		"write failure": {saveErr: errors.New("down")},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := run(t, callback(), store)
			wantErr(t, err, "down")
		})
	}
	for name, update := range map[string]*tgbotapi.Update{
		"not a callback":             textUpdate(),
		"no chat instance ID":        callbackUpdate(nil),
		"callback on inline message": inlineCallbackUpdate(),
		"callback without a chat ID": callbackUpdate(func(q *tgbotapi.CallbackQuery) { q.ChatInstance = "ci1"; q.Message.Chat.ID = 0 }),
	} {
		t.Run(name, func(t *testing.T) {
			store := &memoryChatInstances{}
			if _, err := run(t, update, store); err != nil {
				t.Fatal(err)
			}
			equal(t, "store access", store.gets+store.saves, 0)
		})
	}
}

func TestGetTgMessageIDs(t *testing.T) {
	message := testMessage(nil)
	for _, tt := range []struct {
		name          string
		update        tgbotapi.Update
		wantInlineID  string
		wantChatID    int64
		wantMessageID int
	}{
		{"callback", *callbackUpdate(nil), "", testChatID, 5},
		{"inline callback", *inlineCallbackUpdate(), "inline1", 0, 0},
		{"message", tgbotapi.Update{Message: message}, "", testChatID, 5},
		{"edited message", tgbotapi.Update{EditedMessage: message}, "", testChatID, 5},
		{"channel post", tgbotapi.Update{ChannelPost: message}, "", testChatID, 5},
		{"edited channel post", tgbotapi.Update{EditedChannelPost: message}, "", testChatID, 5},
		{"chosen inline result", tgbotapi.Update{ChosenInlineResult: &tgbotapi.ChosenInlineResult{InlineMessageID: "im"}}, "im", 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inlineID, chatID, messageID := getTgMessageIDs(&tt.update)
			equal(t, "inlineMessageID", inlineID, tt.wantInlineID)
			equal(t, "chatID", chatID, tt.wantChatID)
			equal(t, "messageID", messageID, tt.wantMessageID)
		})
	}
}

func TestAcknowledgeCallbackQuery_Preconditions(t *testing.T) {
	whc := chatInstanceContext(t, textUpdate(), testChatInstanceStore{})
	wantErr(t, whc.AcknowledgeCallbackQuery("", false), "not a callback query")
	equal(t, "WasCallbackQueryAcknowledged", whc.WasCallbackQueryAcknowledged(), false)

	whc = chatInstanceContext(t, callbackUpdate(nil), testChatInstanceStore{})
	wantErr(t, whc.AcknowledgeCallbackQuery("", false), "responder is not initialized")
	equal(t, "WasCallbackQueryAcknowledged", whc.WasCallbackQueryAcknowledged(), false)

	// A rejected attempt must not block a later valid one.
	api := &telegramAPI{response: okTrue}
	whc = newTestWebhookContext(t, context.Background(), api.client(), callbackUpdate(nil), testChatInstanceStore{})
	newTgWebhookResponder(nil, whc)
	if err := whc.AcknowledgeCallbackQuery("done", true); err != nil {
		t.Fatal(err)
	}
	equal(t, "callback_query_id", api.calls[0].form.Get("callback_query_id"), "cb1")
	equal(t, "text", api.calls[0].form.Get("text"), "done")
}

func TestWebhookContext_NewEditMessage(t *testing.T) {
	m, err := new(tgWebhookContext).NewEditMessage("t", botmsg.FormatHTML)
	if err != nil {
		t.Fatal(err)
	}
	if m.Text != "t" || m.Format != botmsg.FormatHTML || !m.IsEdit {
		t.Errorf("NewEditMessage() = %+v", m)
	}
}

func TestWebhookContext_NewTgMessage(t *testing.T) {
	message := chatInstanceContext(t, textUpdate(), testChatInstanceStore{}).NewTgMessage("t")
	equal(t, "ChatID", message.ChatID, testChatID)
	equal(t, "Text", message.Text, "t")

	wantPanic(t, "returned an empty string", func() {
		chatInstanceContext(t, inlineCallbackUpdate(), &memoryChatInstances{}).NewTgMessage("t")
	})
	wantPanic(t, "failed to resolve Telegram BotChatID", func() {
		chatInstanceContext(t, inlineCallbackUpdate(), &memoryChatInstances{getErr: errors.New("down")}).NewTgMessage("t")
	})
	wantPanic(t, "not able to parse Telegram BotChatID", func() {
		whc := chatInstanceContext(t, textUpdate(), testChatInstanceStore{})
		whc.SetChatID("@channel")
		whc.NewTgMessage("t")
	})
}

// The adapter keeps no per-request resources and does not track processed updates.
func TestWebhookContext_Lifecycle(t *testing.T) {
	whc := chatInstanceContext(t, textUpdate(), testChatInstanceStore{})
	if err := errors.Join(whc.Init(nil, nil), whc.UpdateLastProcessed(nil), whc.Close(context.Background())); err != nil {
		t.Error(err)
	}
	equal(t, "IsNewerThen", whc.IsNewerThen(nil), true)
}

func TestWebhookContext_BotAPI(t *testing.T) {
	client := new(http.Client)
	whc := newTestWebhookContext(t, context.Background(), client, textUpdate(), testChatInstanceStore{})
	equal(t, "Client", whc.BotAPI().Client, client)
	equal(t, "Token", whc.BotAPI().Token, testBotToken)
}

func newBaseWithInput(t *testing.T, input botinput.InputMessage) *botsfw.WebhookContextBase {
	t.Helper()
	base, err := botsfw.NewWebhookContextBase(newTestContextArgs(context.Background(), nil, input), Platform, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return base
}

func TestGetMessageUID(t *testing.T) {
	uid, err := GetMessageUID(chatInstanceContext(t, callbackUpdate(nil), testChatInstanceStore{}))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "UID", uid.UID(), "123:5")

	_, err = GetMessageUID(chatInstanceContext(t, inlineCallbackUpdate(), testChatInstanceStore{}))
	wantErr(t, err, "invalid syntax")

	input := mock_botinput.NewMockInputMessage(gomock.NewController(t))
	input.EXPECT().BotChatID().Return("", errors.New("no chat"))
	_, err = GetMessageUID(&tgWebhookContext{WebhookContextBase: newBaseWithInput(t, input)})
	wantErr(t, err, "no chat")
	_, err = GetMessageUID(nil)
	wantErr(t, err, "whc is a required parameter")
}

func TestBotRecordsFieldsSetter(t *testing.T) {
	setter := NewBotRecordsFieldsSetter()
	equal(t, "Platform", setter.Platform(), "telegram")

	user, err := BaseTgUserDtoMaker("bot")
	if err != nil {
		t.Fatal(err)
	}
	if err = setter.SetBotUserFields(user, tgWebhookUser{tgUser: testUser()}, "bot", "7", "app1"); err != nil {
		t.Fatal(err)
	}
	tgUser := user.(*botsfwtgmodels.TgPlatformUserBaseDbo)
	equal(t, "FirstName", tgUser.FirstName, "Jane")
	equal(t, "LastName", tgUser.LastName, "Doe")

	chat, err := BaseTgChatDtoMaker("bot")
	if err != nil {
		t.Fatal(err)
	}
	if err = setter.SetBotChatFields(chat, nil, "bot", "7", "app1", true); err != nil {
		t.Fatal(err)
	}
	equal(t, "GetAppUserID", chat.GetAppUserID(), "app1")
	equal(t, "IsAccessGranted", chat.IsAccessGranted(), true)
	if ids := chat.(*botsfwtgmodels.TgChatBaseData).BotUserIDs; !slices.Contains(ids, "7") {
		t.Errorf("BotUserIDs = %v, want it to contain 7", ids)
	}
}

func TestPlatform(t *testing.T) {
	equal(t, "ID", Platform.ID(), "telegram")
	equal(t, "Version", Platform.Version(), "2.0")
}

func TestNewTelegramBot(t *testing.T) {
	settings := NewTelegramBot("prod", tgBotProfile{}, "code", "token", "payTest", "pay", "ga", i18n.LocaleEnUS, &botsfwstoretest.FakeStateStore{})
	equal(t, "Platform", string(settings.Platform), "telegram")
	equal(t, "Env", settings.Env, "prod")
	equal(t, "Code", settings.Code, "code")
	equal(t, "Token", settings.Token, "token")
	equal(t, "PaymentTestToken", settings.PaymentTestToken, "payTest")
	equal(t, "PaymentToken", settings.PaymentToken, "pay")
	equal(t, "GAToken", settings.GAToken, "ga") //nolint:staticcheck // deprecated, but still a parameter
}
