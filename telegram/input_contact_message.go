package telegram

import (
	"github.com/bots-go-framework/bots-fw/botinput"
	"strconv"
)

var (
	_ botinput.InputMessage   = (*tgWebhookContactMessage)(nil)
	_ botinput.Message        = (*tgWebhookContactMessage)(nil)
	_ botinput.ContactMessage = (*tgWebhookContactMessage)(nil)
)

type tgWebhookContactMessage struct {
	tgInputMessage
}

func (m tgWebhookContactMessage) GetVCard() string {
	return m.message.Contact.VCard
}

func newTgWebhookContact(input tgInput) tgWebhookContactMessage {
	return tgWebhookContactMessage{tgInputMessage: newTelegramWebhookMessage(input, input.chatMessage())}
}

func (m tgWebhookContactMessage) GetFirstName() string {
	return m.message.Contact.FirstName
}

func (m tgWebhookContactMessage) GetLastName() string {
	return m.message.Contact.LastName
}

func (m tgWebhookContactMessage) GetPhoneNumber() string {
	return m.message.Contact.PhoneNumber
}

func (m tgWebhookContactMessage) GetBotUserID() string {
	return strconv.FormatInt(m.message.Contact.UserID, 10)
}
