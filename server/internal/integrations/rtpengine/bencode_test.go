package rtpengine

import (
	"reflect"
	"testing"
)

func TestBencodeRoundTrip(t *testing.T) {
	input := map[string]any{
		"command": "offer",
		"call-id": "call-123",
		"flags":   []any{"trust-address", "replace-origin"},
		"ptime":   int64(20),
		"enabled": true,
	}
	encoded, err := encodeBencode(input)
	if err != nil {
		t.Fatalf("encodeBencode() error = %v", err)
	}
	decoded, err := decodeBencode(encoded)
	if err != nil {
		t.Fatalf("decodeBencode() error = %v", err)
	}
	got, ok := decoded.(map[string]any)
	if !ok {
		t.Fatalf("decoded type = %T, want map[string]any", decoded)
	}
	want := map[string]any{
		"command": "offer",
		"call-id": "call-123",
		"flags":   []any{"trust-address", "replace-origin"},
		"ptime":   int64(20),
		"enabled": int64(1),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip = %#v, want %#v", got, want)
	}
}

func TestDecodeBencodeRejectsMalformedInput(t *testing.T) {
	for _, input := range [][]byte{
		[]byte("d3:foo"),
		[]byte("i12"),
		[]byte("4:abc"),
		[]byte("d1:ai1eeextra"),
	} {
		if _, err := decodeBencode(input); err == nil {
			t.Errorf("decodeBencode(%q) expected error", input)
		}
	}
}
