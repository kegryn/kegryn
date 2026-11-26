package rtpengine

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestClientOfferCorrelatesNGResponse(t *testing.T) {
	server, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	go func() {
		buffer := make([]byte, 4096)
		n, address, readErr := server.ReadFromUDP(buffer)
		if readErr != nil {
			return
		}
		request := string(buffer[:n])
		separator := strings.IndexByte(request, ' ')
		if separator != 8 {
			return
		}
		response, encodeErr := encodeBencode(map[string]any{
			"result": "ok",
			"sdp":    "v=0\r\n",
		})
		if encodeErr != nil {
			return
		}
		_, _ = server.WriteToUDP(append([]byte(request[:separator+1]), response...), address)
	}()

	client, err := NewClient(Config{Address: server.LocalAddr().String(), Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	response, err := client.Offer(context.Background(), Request{
		CallID:  "call-123",
		FromTag: "from-1",
		SDP:     "v=0\r\n",
	})
	if err != nil {
		t.Fatalf("Offer() error = %v", err)
	}
	if response.Result != "ok" || response.SDP != "v=0\r\n" {
		t.Fatalf("Offer() response = %#v", response)
	}
}

func TestClientRejectsInvalidRequest(t *testing.T) {
	client := &Client{closed: make(chan struct{})}
	_, err := client.Do(context.Background(), Request{Command: CommandOffer})
	if err == nil {
		t.Fatal("Do() expected invalid request error")
	}
}
