package telegram

import (
	"context"
	"testing"
)

func TestUnmarshalUpdatePreservesLegacyJSONCompatibility(t *testing.T) {
	h := tgWebhookHandler{}
	t.Run("duplicate fields and case insensitive nested fields", func(t *testing.T) {
		update, err := h.unmarshalUpdate(context.Background(), []byte(`{"update_id":1,"update_id":2,"MESSAGE":{"message_id":3,"TEXT":"retained"}}`))
		if err != nil {
			t.Fatal(err)
		}
		if update.UpdateID != 2 || update.Message == nil || update.Message.Text != "retained" {
			t.Fatalf("legacy update fields were lost: %#v", update)
		}
	})
	t.Run("rejects trailing JSON values", func(t *testing.T) {
		if _, err := h.unmarshalUpdate(context.Background(), []byte(`{"update_id":1} {"update_id":2}`)); err == nil {
			t.Fatal("accepted a second JSON value")
		}
	})
}
