package telegram

import (
	"github.com/bots-go-framework/bots-fw/botinput"
)

var (
	_ TgWebhookInput           = (*tgWebhookRefundedPayment)(nil)
	_ botinput.InputMessage    = (*tgWebhookRefundedPayment)(nil)
	_ botinput.RefundedPayment = (*tgWebhookRefundedPayment)(nil)
)

type tgWebhookRefundedPayment struct {
	tgInputMessage
}

func (t tgWebhookRefundedPayment) GetCurrency() string {
	return t.message.RefundedPayment.Currency
}

func (t tgWebhookRefundedPayment) GetTotalAmount() int {
	return t.message.RefundedPayment.TotalAmount
}

func (t tgWebhookRefundedPayment) GetInvoicePayload() string {
	return t.message.RefundedPayment.InvoicePayload
}

func (t tgWebhookRefundedPayment) GetMessengerChargeID() string {
	return t.message.RefundedPayment.TelegramPaymentChargeID
}

func (t tgWebhookRefundedPayment) GetPaymentProviderChargeID() string {
	return t.message.RefundedPayment.ProviderPaymentChargeID
}

func newTgWebhookRefundedPayment(input tgInput) tgWebhookRefundedPayment {
	message := newTelegramWebhookMessage(input, input.chatMessage())
	if message.message.RefundedPayment == nil {
		panic("message.RefundedPayment == nil")
	}
	return tgWebhookRefundedPayment{tgInputMessage: message}
}
