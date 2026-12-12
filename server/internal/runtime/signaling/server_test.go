package signaling

import "testing"

func TestAnchoredAudio(t *testing.T) {
	const peer = "c=IN IP4 172.30.9.10\r\n"
	const media = "m=audio 30010 RTP/AVP 0 101\r\n"
	if port, err := relayPort(peer + media); err != nil || port != 30010 {
		t.Fatal(port, err)
	}
	invalidOffers := []string{
		media,
		peer + media + media,
		peer + "m=audio 30001 RTP/AVP 8",
		peer + media + "a=ptime:40",
		peer + media + "c=IN IP4 127.0.0.1",
		peer + "m=audio 9000 RTP/AVP 0",
	}
	for _, bad := range invalidOffers {
		if _, err := relayPort(bad); err == nil {
			t.Fatalf("accepted incompatible offer %q", bad)
		}
	}
}
