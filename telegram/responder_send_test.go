package telegram

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/bots-go-framework/bots-api-telegram/tgbotapi"
	"github.com/bots-go-framework/bots-fw/botmsg"
	"github.com/bots-go-framework/bots-fw/botsfw"
	"github.com/bots-go-framework/bots-go-core/botkb"
)

// textChatUID is a botmsg.ChatUID that is not a botmsg.ChatIntID.
type textChatUID string

func (v textChatUID) ChatUID() string { return string(v) }

type fakeMessageUID struct{}

func (fakeMessageUID) UID() string { return "" }

type fakeBotMessage botmsg.Type

func (m fakeBotMessage) BotMessageType() botmsg.Type { return botmsg.Type(m) }

// unknownKeyboard is a Telegram keyboard of a type the responder can't edit.
type unknownKeyboard struct{ *tgbotapi.ReplyKeyboardMarkup }

func newTestResponder(t *testing.T, update *tgbotapi.Update, client *http.Client) (tgWebhookResponder, *httptest.ResponseRecorder) {
	t.Helper()
	recorder := httptest.NewRecorder()
	whc := newTestWebhookContext(t, context.Background(), client, update, testChatInstanceStore{})
	return newTgWebhookResponder(recorder, whc), recorder
}

// sendForm sends a message over the webhook response and returns the Telegram
// request encoded there; nil means nothing was sent.
func sendForm(t *testing.T, update *tgbotapi.Update, m botmsg.MessageFromBot) (url.Values, error) {
	t.Helper()
	responder, recorder := newTestResponder(t, update, nil)
	_, err := responder.SendMessage(context.Background(), m, botsfw.BotAPISendMessageOverResponse)
	if recorder.Body.Len() == 0 {
		return nil, err
	}
	form, parseErr := url.ParseQuery(recorder.Body.String())
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	return form, err
}

func text(s string, change ...func(*botmsg.MessageFromBot)) botmsg.MessageFromBot {
	m := botmsg.MessageFromBot{TextMessageFromBot: botmsg.TextMessageFromBot{Text: s}}
	for _, f := range change {
		f(&m)
	}
	return m
}

func edit(m *botmsg.MessageFromBot) { m.IsEdit = true }

func keyboard(kb botkb.Keyboard) func(*botmsg.MessageFromBot) {
	return func(m *botmsg.MessageFromBot) { m.Keyboard = kb }
}

func editUID(uid botmsg.MessageUID) func(*botmsg.MessageFromBot) {
	return func(m *botmsg.MessageFromBot) { m.IsEdit = true; m.EditMessageUID = uid }
}

func toChat(uid botmsg.ChatUID) func(*botmsg.MessageFromBot) {
	return func(m *botmsg.MessageFromBot) { m.ToChat = uid }
}

func bot(message botmsg.BotMessage, change ...func(*botmsg.MessageFromBot)) botmsg.MessageFromBot {
	m := text("", change...)
	m.BotMessage = message
	return m
}

func inlineKb() botkb.Keyboard {
	return botkb.NewMessageKeyboard(botkb.KeyboardTypeInline, []botkb.Button{botkb.NewDataButton("Go", "go")})
}

func bottomKb() botkb.Keyboard {
	return botkb.NewMessageKeyboard(botkb.KeyboardTypeBottom, []botkb.Button{botkb.NewTextButton("Go")})
}

const inlineKbJSON = `{"inline_keyboard":[[{"text":"Go","callback_data":"go"}]]}`

func TestSendMessage_Requests(t *testing.T) {
	rich := nativeTableRichMessage()
	leaveChat := func(chatID string) LeaveChat { v := LeaveChat{}; v.ChatID = chatID; return v }
	exportLink := func(chatID string) ExportChatInviteLink { v := ExportChatInviteLink{}; v.ChatID = chatID; return v }

	for _, tt := range []struct {
		name   string
		update *tgbotapi.Update
		m      botmsg.MessageFromBot
		want   map[string]string // expected form values; "" means the field must be absent
	}{
		{"text", textUpdate(), text("hi", keyboard(inlineKb())),
			map[string]string{"method": "sendMessage", "chat_id": "123", "text": "hi", "reply_markup": inlineKbJSON}},
		{"text to an explicit chat", textUpdate(), text("hi", toChat(botmsg.ChatIntID(55))),
			map[string]string{"method": "sendMessage", "chat_id": "55"}},
		{"text to a chat given as string", textUpdate(), text("hi", toChat(textChatUID("-100"))),
			map[string]string{"method": "sendMessage", "chat_id": "-100"}},
		{"text to an explicit chat when there is no current one", inlineQueryUpdate(), text("hi", toChat(botmsg.ChatIntID(55))),
			map[string]string{"method": "sendMessage", "chat_id": "55"}},

		{"edit text", callbackUpdate(nil), text("new", edit),
			map[string]string{"method": "editMessageText", "chat_id": "123", "message_id": "5", "text": "new", "parse_mode": "", "reply_markup": ""}},
		{"edit text with inline keyboard", callbackUpdate(nil), text("new", edit, keyboard(inlineKb())),
			map[string]string{"method": "editMessageText", "reply_markup": inlineKbJSON}},
		{"edit text with bottom keyboard sends a new message", callbackUpdate(nil), text("new", edit, keyboard(bottomKb())),
			map[string]string{"method": "sendMessage", "chat_id": "123", "message_id": "", "text": "new"}},
		{"edit keyboard only", callbackUpdate(nil), text("", edit, keyboard(inlineKb())),
			map[string]string{"method": "editMessageReplyMarkup", "chat_id": "123", "message_id": "5", "reply_markup": inlineKbJSON}},
		{"edit to bottom keyboard only sends a new message", callbackUpdate(nil), text("", edit, keyboard(bottomKb())),
			map[string]string{"method": "sendMessage", "chat_id": "123"}},
		{"reply to a button on an inline message edits it", inlineCallbackUpdate(), text("new"),
			map[string]string{"method": "editMessageText", "inline_message_id": "inline1", "chat_id": ""}},
		{"edit by message ID", callbackUpdate(nil), text("new", func(m *botmsg.MessageFromBot) { m.EditMessageIntID = 8 }),
			map[string]string{"method": "editMessageText", "chat_id": "123", "message_id": "8"}},
		{"edit current callback message", callbackUpdate(nil), text("new", editUID(CallbackCurrent)),
			map[string]string{"method": "editMessageText", "chat_id": "123", "message_id": "5"}},
		{"edit by inline message UID", callbackUpdate(nil), text("new", editUID(NewInlineMessageUID("im"))),
			map[string]string{"method": "editMessageText", "inline_message_id": "im", "chat_id": "", "message_id": ""}},
		{"edit by chat message UID", callbackUpdate(nil), text("new", editUID(NewChatMessageUID(77, 6))),
			map[string]string{"method": "editMessageText", "chat_id": "77", "message_id": "6"}},

		{"inline results", inlineQueryUpdate(), bot(InlineBotMessage{InlineQueryID: "iq1", Results: []tgbotapi.InlineQueryResult{tgbotapi.NewInlineQueryResultArticle("a", "t", "m")}}),
			map[string]string{"method": "answerInlineQuery", "inline_query_id": "iq1"}},
		{"Telegram callback answer", callbackUpdate(nil), bot(CallbackAnswer{Text: "ok"}),
			map[string]string{"method": "answerCallbackQuery", "callback_query_id": "cb1", "text": "ok"}},
		{"platform-neutral callback answer", callbackUpdate(nil), bot(botmsg.AnswerCallbackQuery{CallbackQueryID: "other", Text: "ok", ShowAlert: true}),
			map[string]string{"method": "answerCallbackQuery", "callback_query_id": "other", "text": "ok", "show_alert": "true"}},
		{"leave current chat", textUpdate(), bot(leaveChat("")), map[string]string{"method": "leaveChat", "chat_id": "123"}},
		{"leave a given chat", textUpdate(), bot(leaveChat("9")), map[string]string{"method": "leaveChat", "chat_id": "9"}},
		{"export link of current chat", textUpdate(), bot(exportLink("")), map[string]string{"method": "exportChatInviteLink", "chat_id": "123"}},
		{"invoice", textUpdate(), bot(Invoice{Title: "T"}), map[string]string{"method": "sendInvoice", "chat_id": "123", "title": "T"}},
		{"invoice to another chat", textUpdate(), bot(Invoice{Title: "T"}, toChat(botmsg.ChatIntID(55))),
			map[string]string{"method": "sendInvoice", "chat_id": "55"}},
		{"invoice to a channel", inlineQueryUpdate(), bot(Invoice{BaseChat: tgbotapi.BaseChat{ChannelUsername: "@ch"}}),
			map[string]string{"method": "sendInvoice", "chat_id": "@ch"}},
		{"bot description", textUpdate(), bot(SetBotDescription{Description: "d"}), map[string]string{"method": "setMyDescription", "description": "d"}},
		{"bot short description", textUpdate(), bot(SetBotShortDescription{ShortDescription: "s"}),
			map[string]string{"method": "setMyShortDescription", "short_description": "s"}},
		{"bot commands", textUpdate(), bot(SetBotCommands{Commands: []tgbotapi.TelegramBotCommand{{Command: "help", Description: "Help"}}}),
			map[string]string{"method": "setMyCommands", "commands": `[{"command":"help","description":"Help"}]`}},
		{"pre-checkout answer", textUpdate(), bot(PreCheckoutQueryAnswer(tgbotapi.AnswerPreCheckoutQueryWithOK("pcq"))),
			map[string]string{"method": "answerPreCheckoutQuery", "pre_checkout_query_id": "pcq", "ok": "true"}},
		{"photo with caption", textUpdate(), bot(SendPhoto{Photo: tgbotapi.FileID("f"), Caption: "c"}, func(m *botmsg.MessageFromBot) { m.Format = botmsg.FormatHTML }),
			map[string]string{"method": "sendPhoto", "chat_id": "123", "photo": "f", "caption": "c"}},
		{"chat action", textUpdate(), bot(botmsg.ChatAction{Action: "typing"}),
			map[string]string{"method": "sendChatAction", "chat_id": "123", "action": "typing"}},
		{"chat action for an explicit chat when there is no current one", inlineQueryUpdate(), bot(botmsg.ChatAction{Action: "typing", ChatID: "9"}),
			map[string]string{"method": "sendChatAction", "chat_id": "9"}},
		{"raw request", textUpdate(), bot(NewTelegramBooleanRequest(tgbotapi.NewDeleteEphemeralMessage(1, 2, 3))),
			map[string]string{"method": "deleteEphemeralMessage", "receiver_user_id": "2"}},

		{"rich message", textUpdate(), bot(NewSendRichMessage(0, rich), keyboard(inlineKb())),
			map[string]string{"method": "sendRichMessage", "chat_id": "123", "reply_markup": inlineKbJSON}},
		{"rich draft to another chat", textUpdate(), bot(NewSendRichMessageDraft(0, 4, rich), toChat(botmsg.ChatIntID(55))),
			map[string]string{"method": "sendRichMessageDraft", "chat_id": "55", "draft_id": "4"}},
		{"rich edit of the callback message", callbackUpdate(nil), bot(EditRichMessage{RichMessage: &rich}, keyboard(inlineKb())),
			map[string]string{"method": "editMessageText", "chat_id": "123", "message_id": "5", "reply_markup": inlineKbJSON}},
		{"rich edit by message ID", inlineCallbackUpdate(),
			bot(EditRichMessage{RichMessage: &rich}, toChat(botmsg.ChatIntID(55)), func(m *botmsg.MessageFromBot) { m.EditMessageIntID = 8 }),
			map[string]string{"method": "editMessageText", "chat_id": "55", "message_id": "8", "inline_message_id": ""}},
		{"rich edit of the inline message", inlineCallbackUpdate(), bot(EditRichMessage{RichMessage: &rich}),
			map[string]string{"method": "editMessageText", "chat_id": "", "inline_message_id": "inline1"}},
		{"rich edit of a given inline message", textUpdate(), bot(NewEditInlineRichMessage("im", rich)),
			map[string]string{"method": "editMessageText", "chat_id": "", "inline_message_id": "im"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			form, err := sendForm(t, tt.update, tt.m)
			if err != nil {
				t.Fatal(err)
			}
			for field, want := range tt.want {
				equal(t, field, strings.TrimSpace(form.Get(field)), want)
			}
		})
	}
}

func TestSendMessage_Errors(t *testing.T) {
	rich := nativeTableRichMessage()
	for _, tt := range []struct {
		name   string
		update *tgbotapi.Update
		m      botmsg.MessageFromBot
		want   string
	}{
		{"unparsable target chat", textUpdate(), text("hi", toChat(textChatUID("bad"))), `invalid Telegram target chat ID "bad"`},
		{"leave with no chat", inlineQueryUpdate(), bot(LeaveChat{}), "can not determine Telegram target chat ID"},
		{"export link with no chat", inlineQueryUpdate(), bot(ExportChatInviteLink{}), "can not determine Telegram target chat ID"},
		{"invoice with no chat", inlineQueryUpdate(), bot(Invoice{}), "can not determine Telegram target chat ID"},
		{"photo with no chat", inlineQueryUpdate(), bot(SendPhoto{}), "can not determine Telegram target chat ID"},
		{"chat action with no chat", inlineQueryUpdate(), bot(botmsg.ChatAction{}), "can not determine Telegram target chat ID"},
		{"rich message with no chat", inlineQueryUpdate(), bot(SendRichMessage{}), "can not determine Telegram target chat ID"},
		{"rich draft with no chat", inlineQueryUpdate(), bot(SendRichMessageDraft{}), "can not determine Telegram target chat ID"},
		{"rich edit with no chat", inlineQueryUpdate(), bot(EditRichMessage{}), "can not determine Telegram target chat ID"},
		{"rich edit with incomplete target", textUpdate(), bot(NewEditRichMessage(1, 0, rich)), "requires inline_message_id or both chat_id and message_id"},
		{"rich edit with bottom keyboard", textUpdate(), bot(NewEditRichMessage(1, 2, rich), keyboard(bottomKb())), "require an inline keyboard"},
		{"undefined message type", textUpdate(), bot(fakeBotMessage(botmsg.TypeUndefined)), "==undefined"},
		{"unknown message type", textUpdate(), bot(fakeBotMessage(999)), "unknown bot message type"},
		{"edit without a target", inlineQueryUpdate(), text("new", edit), "can't edit Telegram message as inlineMessageID is empty"},
		{"edit by unknown UID", textUpdate(), text("new", editUID(fakeMessageUID{})), "unknown EditMessageUID type telegram.fakeMessageUID"},
		{"edit keyboard of unknown type", textUpdate(), text("", edit, keyboard(unknownKeyboard{})), "unknown Telegram keyboard type telegram.unknownKeyboard"},
		{"edit text with keyboard of unknown type", textUpdate(), text("new", edit, keyboard(unknownKeyboard{})), "unknown Telegram keyboard type telegram.unknownKeyboard"},
		{"invalid request values", textUpdate(), bot(TelegramRequest{}), "TelegramRequest.Request is required"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			form, err := sendForm(t, tt.update, tt.m)
			wantErr(t, err, tt.want)
			if form != nil {
				t.Errorf("sent %v despite the error", form)
			}
		})
	}
}

func TestSendMessage_NothingToSend(t *testing.T) {
	for _, tt := range []struct {
		name   string
		update *tgbotapi.Update
		m      botmsg.MessageFromBot
	}{
		{"explicit no message", textUpdate(), text(botmsg.NoMessageToSend)},
		{"empty reply to text", textUpdate(), text("")},
		{"empty reply to inline query", inlineQueryUpdate(), text("")},
		{"empty reply to chosen inline result", &tgbotapi.Update{ChosenInlineResult: &tgbotapi.ChosenInlineResult{}}, text("")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			form, err := sendForm(t, tt.update, tt.m)
			if form != nil || err != nil {
				t.Errorf("sent %v, error %v; want neither", form, err)
			}
		})
	}
}

func TestSendMessage_Panics(t *testing.T) {
	responder, _ := newTestResponder(t, textUpdate(), nil)
	wantPanic(t, "Unknown channel: [pigeon]", func() {
		_, _ = responder.SendMessage(context.Background(), text("hi"), "pigeon")
	})
	wantPanic(t, "without text or keyboard", func() {
		_, _ = responder.SendMessage(context.Background(), text("", edit), botsfw.BotAPISendMessageOverResponse)
	})
	wantPanic(t, "Unknown message parse_mode value: 99", func() { telegramParseMode(99) })
	wantPanic(t, "Unknown button type at [0][0]", func() {
		getInlineKeyboard(botkb.NewMessageKeyboard(botkb.KeyboardTypeInline, []botkb.Button{botkb.NewTextButton("x")}))
	})
}

func TestTelegramParseMode(t *testing.T) {
	equal(t, "FormatText", telegramParseMode(botmsg.FormatText), "")
	equal(t, "FormatMarkdown", telegramParseMode(botmsg.FormatMarkdown), "MarkdownV2")
}

func TestSendMessage_OverHTTPS(t *testing.T) {
	rich := nativeTableRichMessage()
	for _, tt := range []struct {
		name          string
		update        *tgbotapi.Update
		m             botmsg.MessageFromBot
		response      string
		wantMethod    string
		wantMessageID int
	}{
		{"text", textUpdate(), text("hi"), okMessage, "sendMessage", 9},
		{"callback answer returns no message", callbackUpdate(nil), bot(CallbackAnswer{}), okTrue, "answerCallbackQuery", 0},
		{"rich draft returns a boolean", textUpdate(), bot(NewSendRichMessageDraft(1, 2, rich)), okTrue, "sendRichMessageDraft", 0},
		{"inline rich edit returns a boolean", inlineCallbackUpdate(), bot(NewEditInlineRichMessage("im", rich)), okTrue, "editMessageText", 0},
		{"inline text edit returns a boolean", inlineCallbackUpdate(), text("new"), okTrue, "editMessageText", 0},
		{"raw boolean request", textUpdate(), bot(NewTelegramBooleanRequest(tgbotapi.NewDeleteEphemeralMessage(1, 2, 3))), okTrue, "deleteEphemeralMessage", 0},
		{"raw message request", textUpdate(), bot(NewTelegramMessageRequest(tgbotapi.NewMessage(1, "raw"))), okMessage, "sendMessage", 9},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := &telegramAPI{response: tt.response}
			responder, recorder := newTestResponder(t, tt.update, api.client())
			resp, err := responder.SendMessage(context.Background(), tt.m, botsfw.BotAPISendMessageOverHTTPS)
			if err != nil {
				t.Fatal(err)
			}
			if len(api.calls) != 1 {
				t.Fatalf("made %d API calls, want 1", len(api.calls))
			}
			equal(t, "method", api.calls[0].method, tt.wantMethod)
			equal(t, "MessageID", resp.Message.(*tgbotapi.Message).MessageID, tt.wantMessageID)
			equal(t, "bytes written to the webhook response", recorder.Body.Len(), 0)
		})
	}
	t.Run("transport error", func(t *testing.T) {
		offline := errors.New("offline")
		api := &telegramAPI{err: offline}
		responder, _ := newTestResponder(t, textUpdate(), api.client())
		if _, err := responder.SendMessage(context.Background(), text("hi"), botsfw.BotAPISendMessageOverHTTPS); !errors.Is(err, offline) {
			t.Errorf("error = %v, want it to wrap the transport error", err)
		}
	})
}

func TestDeleteMessage(t *testing.T) {
	for _, tt := range []struct {
		name       string
		update     *tgbotapi.Update
		chatID     string
		wantChatID string
	}{
		{"chat of a text message", textUpdate(), "", "123"},
		{"chat of a callback", callbackUpdate(nil), "", "123"},
		{"chat resolved from chat instance", inlineCallbackUpdate(), "-5", "-5"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := &telegramAPI{response: okTrue}
			responder, _ := newTestResponder(t, tt.update, api.client())
			responder.whc.chatID = tt.chatID
			if err := responder.DeleteMessage(context.Background(), "9"); err != nil {
				t.Fatal(err)
			}
			equal(t, "method", api.calls[0].method, "deleteMessage")
			equal(t, "chat_id", api.calls[0].form.Get("chat_id"), tt.wantChatID)
			equal(t, "message_id", api.calls[0].form.Get("message_id"), "9")
		})
	}
	t.Run("unknown chat", func(t *testing.T) {
		responder, _ := newTestResponder(t, inlineCallbackUpdate(), nil)
		wantErr(t, responder.DeleteMessage(context.Background(), "9"), "can not determine chatID")
	})
}

// Buttons passed by value must be converted the same way as pointers.
func TestGetInlineKeyboard_ButtonsByValue(t *testing.T) {
	kb := botkb.NewMessageKeyboard(botkb.KeyboardTypeInline, []botkb.Button{
		*botkb.NewDataButton("d", "data"),
		*botkb.NewUrlButton("u", "https://example.com"),
		*botkb.NewSwitchInlineQueryButton("s", "q1"),
		*botkb.NewSwitchInlineQueryCurrentChatButton("c", "q2"),
		*botkb.NewSwitchInlineQueryChosenChatButton("cc", "q3"),
		*botkb.NewCopyTextButton("t", "copy"),
	})
	row := GetInlineKeyboard(kb).InlineKeyboard[0]
	equal(t, "CallbackData", row[0].CallbackData, "data")
	equal(t, "URL", row[1].URL, "https://example.com")
	equal(t, "SwitchInlineQuery", *row[2].SwitchInlineQuery, "q1")
	equal(t, "SwitchInlineQueryCurrentChat", *row[3].SwitchInlineQueryCurrentChat, "q2")
	equal(t, "SwitchInlineQueryChosenChat", row[4].SwitchInlineQueryChosenChat.Query, "q3")
	equal(t, "CopyText", row[5].CopyText.Text, "copy")
	for i, want := range []string{"d", "u", "s", "c", "cc", "t"} {
		equal(t, "Text", row[i].Text, want)
	}
}

func TestGetTelegramKeyboard_Hide(t *testing.T) {
	hide, ok := GetTelegramKeyboard(botkb.NewMessageKeyboard(botkb.KeyboardTypeHide)).(*tgbotapi.ReplyKeyboardHide)
	if !ok || !hide.HideKeyboard {
		t.Errorf("GetTelegramKeyboard() = %#v, want a keyboard removal", hide)
	}
}

func TestBotEndpoints(t *testing.T) {
	for want, m := range map[string]interface{ BotEndpoint() string }{
		"answerInlineQuery":     InlineBotMessage{},
		"answerCallbackQuery":   CallbackAnswer{},
		"leaveChat":             LeaveChat{},
		"exportChatInviteLink":  ExportChatInviteLink{},
		"sendInvoice":           Invoice{},
		"setMyDescription":      SetBotDescription{},
		"setMyShortDescription": SetBotShortDescription{},
		"setMyCommands":         SetBotCommands{},
		"sendPhoto":             SendPhoto{},
		"sendRichMessage":       SendRichMessage{},
		"sendRichMessageDraft":  SendRichMessageDraft{},
		"editMessageText":       EditRichMessage{},
	} {
		equal(t, "BotEndpoint", m.BotEndpoint(), want)
	}
	equal(t, "BotMessageType of a raw request", TelegramRequest{}.BotMessageType(), botmsg.TypeUndefined)
	equal(t, "TelegramMethod of an empty request", TelegramRequest{}.TelegramMethod(), "")
}

func TestMessageUIDs(t *testing.T) {
	equal(t, "CallbackCurrent", CallbackCurrent.UID(), "callbackCurrent")
	equal(t, "InlineMessageUID", NewInlineMessageUID("im").UID(), "im")
	equal(t, "ChatMessageUID", NewChatMessageUID(3, 4).UID(), "3:4")
}
