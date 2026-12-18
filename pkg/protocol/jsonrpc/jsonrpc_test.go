package jsonrpc

import (
	"testing"
)

func TestDecodeMessage(t *testing.T) {
	t.Run("request", func(t *testing.T) {
		msg, err := DecodeMessage([]byte(`{"jsonrpc":"2.0","method":"ping","params":{},"id":"1"}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := msg.(Request); !ok {
			t.Fatalf("expected Request, got %T", msg)
		}
	})

	t.Run("response", func(t *testing.T) {
		msg, err := DecodeMessage([]byte(`{"jsonrpc":"2.0","result":"pong","id":"1"}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := msg.(Response); !ok {
			t.Fatalf("expected Response, got %T", msg)
		}
	})

	t.Run("event", func(t *testing.T) {
		msg, err := DecodeMessage([]byte(`{"jsonrpc":"2.0","method":"videoInputState","params":{"state":"ok"}}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := msg.(Event); !ok {
			t.Fatalf("expected Event, got %T", msg)
		}
	})
}

func TestFirmwareVoidAcknowledgement(t *testing.T) {
	msg, err := DecodeMessage([]byte(`{"jsonrpc":"2.0","id":"rpc-12"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp, ok := msg.(Response)
	if !ok || resp.ID != "rpc-12" || resp.Error != nil || resp.Result != nil {
		t.Fatalf("unexpected acknowledgement %#v", msg)
	}
	for _, data := range []string{`{"jsonrpc":"2.0"}`, `{"id":"rpc-12"}`, `{"jsonrpc":"2.0","id":null}`} {
		if _, err := DecodeMessage([]byte(data)); err == nil {
			t.Fatalf("accepted malformed message %s", data)
		}
	}
}
