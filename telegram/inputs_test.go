package telegram

import (
	"errors"
	"testing"
	"time"

	"github.com/bots-go-framework/bots-api-telegram/tgbotapi"
	"github.com/bots-go-framework/bots-fw/botinput"
	"github.com/bots-go-framework/bots-fw/botsfw"
)

func mustInput(t *testing.T, update *tgbotapi.Update) botinput.InputMessage {
	t.Helper()
	input, err := NewTelegramWebhookInput(update, nil)
	if err != nil {
		t.Fatal(err)
	}
	return input
}

// Content must be decoded identically whether Telegram delivers it as a new or
// as an edited message.
func TestMessageInputs(t *testing.T) {
	cases := []struct {
		name    string
		content func(*tgbotapi.Message)
		want    botinput.Type
		check   func(*testing.T, botinput.InputMessage)
	}{
		{"text", withText("hello"), botinput.TypeText, func(t *testing.T, i botinput.InputMessage) {
			equal(t, "Text", i.(botinput.TextMessage).Text(), "hello")
		}},
		{"location", func(m *tgbotapi.Message) { m.Location = &tgbotapi.Location{Latitude: 1.5, Longitude: -2.5} }, botinput.TypeLocation,
			func(t *testing.T, i botinput.InputMessage) {
				l := i.(botinput.LocationMessage)
				equal(t, "GetLatitude", l.GetLatitude(), 1.5)
				equal(t, "GetLongitude", l.GetLongitude(), -2.5)
				equal(t, "Text", i.(interface{ Text() string }).Text(), "")
			}},
		{"contact", func(m *tgbotapi.Message) {
			m.Contact = &tgbotapi.Contact{PhoneNumber: "+1", FirstName: "A", LastName: "B", UserID: 42, VCard: "vc"}
		}, botinput.TypeText, func(t *testing.T, i botinput.InputMessage) {
			c := i.(botinput.ContactMessage)
			equal(t, "GetPhoneNumber", c.GetPhoneNumber(), "+1")
			equal(t, "GetFirstName", c.GetFirstName(), "A")
			equal(t, "GetLastName", c.GetLastName(), "B")
			equal(t, "GetBotUserID", c.GetBotUserID(), "42")
			equal(t, "GetVCard", c.GetVCard(), "vc")
		}},
		{"new chat members", func(m *tgbotapi.Message) {
			m.NewChatMembers = []tgbotapi.User{{ID: 1, FirstName: "One"}, {ID: 2, FirstName: "Two", IsBot: true}}
		}, botinput.TypeText, func(t *testing.T, i botinput.InputMessage) {
			members := i.(botinput.NewChatMembersMessage).NewChatMembers()
			if len(members) != 2 {
				t.Fatalf("got %d members, want 2", len(members))
			}
			equal(t, "members[0].GetFirstName", members[0].GetFirstName(), "One")
			equal(t, "members[0].IsBotUser", members[0].IsBotUser(), false)
			equal(t, "members[1].IsBotUser", members[1].IsBotUser(), true)
		}},
		{"left chat member", func(m *tgbotapi.Message) { m.LeftChatMember = &tgbotapi.User{ID: 3, FirstName: "Gone"} }, botinput.TypeLeftChatMembers,
			func(t *testing.T, i botinput.InputMessage) {
				members := i.(botinput.LeftChatMembersMessage).LeftChatMembers()
				if len(members) != 1 {
					t.Fatalf("got %d members, want 1", len(members))
				}
				equal(t, "members[0].GetFirstName", members[0].GetFirstName(), "Gone")
			}},
		{"voice", func(m *tgbotapi.Message) { m.Voice = &tgbotapi.Voice{} }, botinput.TypeVoice, nil},
		{"photo", func(m *tgbotapi.Message) { m.Photo = &[]tgbotapi.PhotoSize{{FileID: "p"}} }, botinput.TypePhoto, nil},
		{"audio", func(m *tgbotapi.Message) { m.Audio = &tgbotapi.Audio{} }, botinput.TypeAudio, nil},
		{"sticker", func(m *tgbotapi.Message) { m.Sticker = &tgbotapi.Sticker{} }, botinput.TypeSticker, nil},
		{"users shared", func(m *tgbotapi.Message) {
			m.UsersShared = &tgbotapi.UsersShared{RequestID: 8, Users: []tgbotapi.SharedUser{{
				UserID: 11, Photo: []tgbotapi.PhotoSize{{FileID: "f", FileUniqueID: "u", Width: 1, Height: 2, FileSize: 3}},
			}}}
		}, botinput.TypeSharedUsers, func(t *testing.T, i botinput.InputMessage) {
			shared := i.(botinput.SharedUsersMessage)
			equal(t, "GetRequestID", shared.GetRequestID(), 8)
			photo := shared.GetSharedUsers()[0].GetPhotos()[0]
			equal(t, "GetFileID", photo.GetFileID(), "f")
			equal(t, "GetFileUniqueID", photo.GetFileUniqueID(), "u")
			equal(t, "GetWidth", photo.GetWidth(), 1)
			equal(t, "GetHeight", photo.GetHeight(), 2)
			equal(t, "GetFileSize", photo.GetFileSize(), 3)
		}},
		{"refunded payment", func(m *tgbotapi.Message) {
			m.RefundedPayment = &tgbotapi.RefundedPayment{
				Currency: "XTR", TotalAmount: 9, InvoicePayload: "pl", TelegramPaymentChargeID: "tg", ProviderPaymentChargeID: "pr",
			}
		}, botinput.TypeRefundedPayment, func(t *testing.T, i botinput.InputMessage) {
			p := i.(botinput.RefundedPayment)
			equal(t, "GetCurrency", p.GetCurrency(), "XTR")
			equal(t, "GetTotalAmount", p.GetTotalAmount(), 9)
			equal(t, "GetInvoicePayload", p.GetInvoicePayload(), "pl")
			equal(t, "GetMessengerChargeID", p.GetMessengerChargeID(), "tg")
			equal(t, "GetPaymentProviderChargeID", p.GetPaymentProviderChargeID(), "pr")
		}},
		{"successful payment", func(m *tgbotapi.Message) {
			m.SuccessfulPayment = &tgbotapi.SuccessfulPayment{
				InvoicePayload: "pl", ShippingOptionID: "ship", SubscriptionExpirationDate: 1800000000, IsRecurring: true, IsFirstRecurring: true,
				OrderInfo: testOrderInfo(),
			}
		}, botinput.TypeSuccessfulPayment, func(t *testing.T, i botinput.InputMessage) {
			p := i.(botinput.SuccessfulPayment)
			equal(t, "GetInvoicePayload", p.GetInvoicePayload(), "pl")
			equal(t, "GetShippingOptionID", p.GetShippingOptionID(), "ship")
			equal(t, "GetSubscriptionExpirationDate", p.GetSubscriptionExpirationDate(), time.Unix(1800000000, 0))
			equal(t, "GetIsRecurring", p.GetIsRecurring(), true)
			equal(t, "GetIsFirstRecurring", p.GetIsFirstRecurring(), true)
			checkOrderInfo(t, p.GetOrderInfo())
		}},
	}
	for _, tt := range cases {
		for _, edited := range []bool{false, true} {
			name := tt.name
			update := &tgbotapi.Update{UpdateID: 77}
			if edited {
				name += " edited"
				update.EditedMessage = testMessage(tt.content)
			} else {
				update.Message = testMessage(tt.content)
			}
			t.Run(name, func(t *testing.T) {
				input := mustInput(t, update)
				equal(t, "InputType", input.InputType(), tt.want)
				equal(t, "MessageIntID", input.MessageIntID(), 5)
				equal(t, "MessageStringID", input.MessageStringID(), "5")
				equal(t, "GetTime", input.GetTime(), time.Unix(1700000000, 0))
				chatID, err := input.BotChatID()
				if err != nil {
					t.Fatal(err)
				}
				equal(t, "BotChatID", chatID, "123")
				equal(t, "TelegramChatID", input.(interface{ TelegramChatID() int64 }).TelegramChatID(), testChatID)
				checkUser(t, input.GetSender())
				chat := input.Chat()
				equal(t, "Chat().GetID", chat.GetID(), "123")
				equal(t, "Chat().GetType", chat.GetType(), "private")
				equal(t, "Chat().IsGroupChat", chat.IsGroupChat(), false)
				if text, ok := input.(tgWebhookTextMessage); ok {
					equal(t, "IsEdited", text.IsEdited(), edited)
					equal(t, "IntID", text.IntID(), 5)
				}
				if tt.check != nil {
					tt.check(t, input)
				}
			})
		}
	}
}

func checkUser(t *testing.T, sender botinput.Sender) {
	t.Helper()
	equal(t, "GetID", sender.GetID(), any(int64(7)))
	equal(t, "GetFirstName", sender.GetFirstName(), "Jane")
	equal(t, "GetLastName", sender.GetLastName(), "Doe")
	equal(t, "GetUserName", sender.GetUserName(), "jdoe")
	equal(t, "GetLanguage", sender.GetLanguage(), "fr")
	equal(t, "Platform", sender.Platform(), "telegram")
	equal(t, "GetCountry", sender.(botinput.User).GetCountry(), "")
	equal(t, "GetAvatar", sender.GetAvatar(), "")
	equal(t, "IsBotUser", sender.IsBotUser(), false)
}

func testOrderInfo() *tgbotapi.OrderInfo {
	return &tgbotapi.OrderInfo{Name: "Ann", PhoneNumber: "+2", Email: "a@example.com", ShippingAddress: &tgbotapi.ShippingAddress{
		CountryCode: "IE", State: "S", City: "C", StreetLine1: "1", StreetLine2: "2", PostCode: "P",
	}}
}

func checkOrderInfo(t *testing.T, info botinput.OrderInfo) {
	t.Helper()
	equal(t, "GetUserName", info.GetUserName(), "Ann")
	equal(t, "GetPhoneNumber", info.GetPhoneNumber(), "+2")
	equal(t, "GetEmailAddress", info.GetEmailAddress(), "a@example.com")
	address := info.GetShippingAddress()
	equal(t, "GetCountryCode", address.GetCountryCode(), "IE")
	equal(t, "GetState", address.GetState(), "S")
	equal(t, "GetCity", address.GetCity(), "C")
	equal(t, "GetStreetLine1", address.GetStreetLine1(), "1")
	equal(t, "GetStreetLine2", address.GetStreetLine2(), "2")
	equal(t, "GetPostCode", address.GetPostCode(), "P")
}

// Absent order details must be comparable with nil rather than be a non-nil
// interface around a nil pointer, whose getters would panic.
func TestAbsentOrderInfoIsNil(t *testing.T) {
	preCheckout := mustInput(t, &tgbotapi.Update{PreCheckoutQuery: &tgbotapi.PreCheckoutQuery{}}).(botinput.PreCheckoutQuery)
	if info := preCheckout.GetOrderInfo(); info != nil {
		t.Errorf("PreCheckoutQuery.GetOrderInfo() = %#v, want nil", info)
	}
	payment := mustInput(t, &tgbotapi.Update{Message: testMessage(func(m *tgbotapi.Message) {
		m.SuccessfulPayment = &tgbotapi.SuccessfulPayment{}
	})}).(botinput.SuccessfulPayment)
	if info := payment.GetOrderInfo(); info != nil {
		t.Errorf("SuccessfulPayment.GetOrderInfo() = %#v, want nil", info)
	}
	if address := newOrderInfo(&tgbotapi.OrderInfo{}).GetShippingAddress(); address != nil {
		t.Errorf("GetShippingAddress() = %#v, want nil", address)
	}
}

func TestPreCheckoutQueryInput(t *testing.T) {
	input := mustInput(t, &tgbotapi.Update{PreCheckoutQuery: &tgbotapi.PreCheckoutQuery{
		ID: "pcq", From: testUser(), Currency: "EUR", TotalAmount: 12, InvoicePayload: "pl", ShippingOptionID: "ship", OrderInfo: testOrderInfo(),
	}})
	equal(t, "InputType", input.InputType(), botinput.TypePreCheckoutQuery)
	checkUser(t, input.GetSender())
	q := input.(botinput.PreCheckoutQuery)
	checkUser(t, q.GetFrom())
	equal(t, "GetPreCheckoutQueryID", q.GetPreCheckoutQueryID(), "pcq")
	equal(t, "GetCurrency", q.GetCurrency(), "EUR")
	equal(t, "GetTotalAmount", q.GetTotalAmount(), 12)
	equal(t, "GetInvoicePayload", q.GetInvoicePayload(), "pl")
	equal(t, "GetShippingOptionID", q.GetShippingOptionID(), "ship")
	checkOrderInfo(t, q.GetOrderInfo())
}

func TestInlineQueryInput(t *testing.T) {
	input := mustInput(t, inlineQueryUpdate())
	equal(t, "InputType", input.InputType(), botinput.TypeInlineQuery)
	checkUser(t, input.GetSender())
	q := input.(botinput.InlineQuery)
	checkUser(t, q.GetFrom())
	equal(t, "GetInlineQueryID", q.GetInlineQueryID(), "iq1")
	equal(t, "GetQuery", q.GetQuery(), "find")
	equal(t, "GetOffset", q.GetOffset(), "10")
	checkNoChat(t, input)
}

func checkNoChat(t *testing.T, input botinput.InputMessage) {
	t.Helper()
	chatID, err := input.BotChatID()
	if chatID != "" || err != nil {
		t.Errorf("BotChatID() = %q, %v; want no chat", chatID, err)
	}
	if chat := input.Chat(); chat != nil {
		t.Errorf("Chat() = %v, want nil", chat)
	}
	equal(t, "MessageIntID", input.MessageIntID(), 0)
	equal(t, "MessageStringID", input.MessageStringID(), "")
	if got := input.GetTime(); !got.IsZero() {
		t.Errorf("GetTime() = %v, want zero", got)
	}
}

func TestChosenInlineResultInput(t *testing.T) {
	input := mustInput(t, &tgbotapi.Update{ChosenInlineResult: &tgbotapi.ChosenInlineResult{
		ResultID: "r1", From: testUser(), Query: "q", InlineMessageID: "im",
	}})
	equal(t, "InputType", input.InputType(), botinput.TypeChosenInlineResult)
	checkUser(t, input.GetSender())
	r := input.(botinput.ChosenInlineResult)
	checkUser(t, r.GetFrom())
	equal(t, "GetResultID", r.GetResultID(), "r1")
	equal(t, "GetQuery", r.GetQuery(), "q")
	equal(t, "GetInlineMessageID", r.GetInlineMessageID(), "im")
	checkNoChat(t, input)
	equal(t, "GetInlineMessageID without a result",
		tgWebhookChosenInlineResult{tgInput: tgInput{update: &tgbotapi.Update{}}}.GetInlineMessageID(), "")
}

func TestCallbackQueryInput(t *testing.T) {
	update := callbackUpdate(func(q *tgbotapi.CallbackQuery) { q.ChatInstance = "ci1" })
	input := mustInput(t, update)
	equal(t, "InputType", input.InputType(), botinput.TypeCallbackQuery)
	checkUser(t, input.GetSender())
	q := input.(WebhookCallbackQuery)
	checkUser(t, q.GetFrom())
	equal(t, "GetID", q.GetID(), "cb1")
	equal(t, "GetData", q.GetData(), "menu?x=1")
	equal(t, "GetInlineMessageID", q.GetInlineMessageID(), "")
	equal(t, "GetChatInstanceID", q.GetChatInstanceID(), "ci1")
	equal(t, "GetMessage().MessageIntID", q.GetMessage().MessageIntID(), 5)
	equal(t, "Chat().GetID", input.Chat().GetID(), "123")
	cbq := q.(callbackQueryInput)
	equal(t, "Sequence", cbq.Sequence(), 2)
	equal(t, "TelegramCallbackMessage", cbq.TelegramCallbackMessage(), update.CallbackQuery.Message)
	chatID, err := input.BotChatID()
	if chatID != "123" || err != nil {
		t.Errorf("BotChatID() = %q, %v", chatID, err)
	}
	edit := EditMessageOnCallbackQuery(q, "HTML", "new")
	equal(t, "Text", edit.Text, "new")
	equal(t, "ParseMode", edit.ParseMode, "HTML")
	equal(t, "ChatID", edit.ChatID, testChatID)
	equal(t, "MessageID", edit.MessageID, 5)
}

// A button on a message sent via inline mode comes without a Message.
func TestCallbackQueryInput_InlineMessage(t *testing.T) {
	input := mustInput(t, inlineCallbackUpdate())
	checkNoChat(t, input)
	q := input.(WebhookCallbackQuery)
	if message := q.GetMessage(); message != nil {
		t.Errorf("GetMessage() = %v, want nil", message)
	}
	edit := EditMessageOnCallbackQuery(q, "", "new")
	equal(t, "InlineMessageID", edit.InlineMessageID, "inline1")
	equal(t, "ChatID", edit.ChatID, 0)
}

func TestUnsupportedUpdates(t *testing.T) {
	_, err := NewTelegramWebhookInput(&tgbotapi.Update{}, nil)
	if !errors.Is(err, botsfw.ErrNotImplemented) {
		t.Errorf("error = %v, want ErrNotImplemented", err)
	}
	if input := mustInput(t, &tgbotapi.Update{Message: testMessage(nil)}); input != nil {
		t.Errorf("input for a contentless message = %v, want nil", input)
	}
}

func TestChannelPostMessageIDs(t *testing.T) {
	equal(t, "ChannelPost", tgInput{update: &tgbotapi.Update{ChannelPost: testMessage(nil)}}.MessageIntID(), 5)
	equal(t, "EditedChannelPost", tgInput{update: &tgbotapi.Update{EditedChannelPost: testMessage(nil)}}.MessageIntID(), 5)
}

func TestTgInput_BotChatID(t *testing.T) {
	for want, update := range map[string]*tgbotapi.Update{
		"123": {ChannelPost: testMessage(nil)},
		"":    inlineQueryUpdate(),
	} {
		chatID, err := tgInput{update: update}.BotChatID()
		if chatID != want || err != nil {
			t.Errorf("BotChatID() = %q, %v; want %q", chatID, err, want)
		}
	}
}

func TestTgInput_LogRequestAndID(t *testing.T) {
	var logged int
	input, err := NewTelegramWebhookInput(textUpdate(), func() { logged++ })
	if err != nil {
		t.Fatal(err)
	}
	input.LogRequest()
	equal(t, "logged", logged, 1)
	mustInput(t, textUpdate()).LogRequest() // no logger configured
	equal(t, "GetID", input.(interface{ GetID() any }).GetID(), any(1))
}

func TestInputsRejectMissingPayload(t *testing.T) {
	empty := tgInput{update: &tgbotapi.Update{}}
	noPayment := tgInput{update: &tgbotapi.Update{Message: testMessage(nil)}}
	for _, tt := range []struct {
		want string
		f    func()
	}{
		{"Unknown From sender", func() { empty.GetSender() }},
		{"Not implemented", func() { empty.GetRecipient() }},
		{"Can't get Telegram chat ID", func() { empty.TelegramChatID() }},
		{"message == nil", func() { newTelegramWebhookMessage(empty, nil) }},
		{"update.CallbackQuery == nil", func() { newTelegramWebhookCallbackQuery(empty) }},
		{"update.PreCheckoutQuery == nil", func() { newTgWebhookPreCheckoutQuery(empty) }},
		{"message.SuccessfulPayment == nil", func() { newTgWebhookSuccessfulPayment(noPayment) }},
		{"message.RefundedPayment == nil", func() { newTgWebhookRefundedPayment(noPayment) }},
		{"m.message is nil", func() { tgWebhookUsersSharedMessage{}.GetSharedUsers() }},
	} {
		t.Run(tt.want, func(t *testing.T) { wantPanic(t, tt.want, tt.f) })
	}
}

func TestTgWebhookEntry(t *testing.T) {
	entry := tgWebhookEntry{update: textUpdate()}
	equal(t, "GetID", entry.GetID(), any(1))
	equal(t, "GetTime", entry.GetTime(), time.Unix(1700000000, 0))
	edited := tgWebhookEntry{update: &tgbotapi.Update{EditedMessage: testMessage(nil)}}
	equal(t, "GetTime of an edit", edited.GetTime(), time.Unix(1700000000, 0))
	wantPanic(t, "are nil", func() { tgWebhookEntry{update: &tgbotapi.Update{}}.GetTime() })
}
