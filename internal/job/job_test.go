package job

import (
	"encoding/json"
	"testing"
	"time"
)

func TestValidateCreateRequest(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		err := ValidateCreateRequest(CreateRequest{
			Type:    "email_send",
			Payload: json.RawMessage(`{"to":"dev@example.com"}`),
		})
		if err != nil {
			t.Fatalf("expected valid request, got %v", err)
		}
	})

	t.Run("missing type", func(t *testing.T) {
		err := ValidateCreateRequest(CreateRequest{
			Payload: json.RawMessage(`{"to":"dev@example.com"}`),
		})
		if err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestNewCopiesPayload(t *testing.T) {
	payload := json.RawMessage(`{"ok":true}`)
	j := New("email_send", payload, time.Unix(0, 0))
	if j.Type != "email_send" {
		t.Fatalf("unexpected type %q", j.Type)
	}
	if string(j.Payload) != `{"ok":true}` {
		t.Fatalf("unexpected payload %s", string(j.Payload))
	}
}
