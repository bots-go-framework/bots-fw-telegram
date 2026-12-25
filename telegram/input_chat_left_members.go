package telegram

import (
	"github.com/bots-go-framework/bots-fw/botinput"
)

type tgWebhookLeftChatMembersMessage struct {
	tgInputMessage
}

func (*tgWebhookLeftChatMembersMessage) InputType() botinput.Type {
	return botinput.TypeLeftChatMembers
}

var _ botinput.LeftChatMembersMessage = (*tgWebhookLeftChatMembersMessage)(nil)

func newTgWebhookLeftChatMembersMessage(input tgInput) *tgWebhookLeftChatMembersMessage {
	return &tgWebhookLeftChatMembersMessage{tgInputMessage: newTelegramWebhookMessage(input, input.chatMessage())}
}

func (m *tgWebhookLeftChatMembersMessage) LeftChatMembers() []botinput.Actor {
	return []botinput.Actor{&tgUserActor{User: *m.message.LeftChatMember}}
}
