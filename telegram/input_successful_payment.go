package telegram

import (
	"github.com/bots-go-framework/bots-fw/botinput"
	"time"
)

var (
	_ TgWebhookInput             = (*tgWebhookSuccessfulPayment)(nil)
	_ botinput.InputMessage      = (*tgWebhookSuccessfulPayment)(nil)
	_ botinput.SuccessfulPayment = (*tgWebhookSuccessfulPayment)(nil)
)

type tgWebhookSuccessfulPayment struct {
	tgInputMessage
}

func (t tgWebhookSuccessfulPayment) GetSubscriptionExpirationDate() time.Time {
	return time.Unix(t.message.SuccessfulPayment.SubscriptionExpirationDate, 0)
}

func (t tgWebhookSuccessfulPayment) GetIsRecurring() bool {
	return t.message.SuccessfulPayment.IsRecurring
}

func (t tgWebhookSuccessfulPayment) GetIsFirstRecurring() bool {
	return t.message.SuccessfulPayment.IsFirstRecurring
}

func (t tgWebhookSuccessfulPayment) GetShippingOptionID() string {
	return t.message.SuccessfulPayment.ShippingOptionID
}

func (t tgWebhookSuccessfulPayment) GetOrderInfo() botinput.OrderInfo {
	return newOrderInfo(t.message.SuccessfulPayment.OrderInfo)
}

func (t tgWebhookSuccessfulPayment) GetCurrency() string {
	return t.message.SuccessfulPayment.Currency
}

func (t tgWebhookSuccessfulPayment) GetTotalAmount() int {
	return t.message.SuccessfulPayment.TotalAmount
}

func (t tgWebhookSuccessfulPayment) GetInvoicePayload() string {
	return t.message.SuccessfulPayment.InvoicePayload
}

func (t tgWebhookSuccessfulPayment) GetMessengerChargeID() string {
	return t.message.SuccessfulPayment.TelegramPaymentChargeID
}

func (t tgWebhookSuccessfulPayment) GetPaymentProviderChargeID() string {
	return t.message.SuccessfulPayment.ProviderPaymentChargeID
}

func newTgWebhookSuccessfulPayment(input tgInput) tgWebhookSuccessfulPayment {
	message := newTelegramWebhookMessage(input, input.chatMessage())
	if message.message.SuccessfulPayment == nil {
		panic("message.SuccessfulPayment == nil")
	}
	return tgWebhookSuccessfulPayment{tgInputMessage: message}
}
