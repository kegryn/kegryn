package signaling

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"google.golang.org/grpc"
)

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
		peer + media + "a=rtpmap:0 PCMA/8000",
		peer + media + "a=maxptime:10",
		peer + media + "a=inactive",
		peer + media + "c=IN IP4 127.0.0.1",
		peer + "m=audio 9000 RTP/AVP 0",
	}
	for _, bad := range invalidOffers {
		if _, err := relayPort(bad); err == nil {
			t.Fatalf("accepted incompatible offer %q", bad)
		}
	}
}

type inboundControl struct {
	pb.MediaControlServiceClient
	offers chan *pb.InboundOffer
	events chan *pb.InboundEvent
}

func (c *inboundControl) OfferInbound(_ context.Context, r *pb.InboundOffer, _ ...grpc.CallOption) (*pb.StartSessionResponse, error) {
	c.offers <- r
	return &pb.StartSessionResponse{MediaHost: "172.30.9.11", LocalPort: 31000}, nil
}
func (c *inboundControl) ObserveInbound(_ context.Context, r *pb.InboundEvent, _ ...grpc.CallOption) (*pb.InboundStatus, error) {
	c.events <- r
	return &pb.InboundStatus{Live: true}, nil
}

func TestInboundDialog(t *testing.T) {
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	control := &inboundControl{offers: make(chan *pb.InboundOffer, 2), events: make(chan *pb.InboundEvent, 4)}
	done := make(chan error, 1)
	go func() { done <- serve(ctx, control, listener) }()
	peer, err := net.Dial("udp4", listener.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	deadline, _ := ctx.Deadline()
	if err = peer.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	admission, trunk := uuid.NewString(), uuid.NewString()
	target := "sip:" + admission + "." + trunk + ".+15555550100@" + listener.LocalAddr().String()
	to := "<" + target + ">"
	call := uuid.NewString()
	request := func(method string, seq int, body string, want int) string {
		t.Helper()
		packet := strings.Join([]string{
			method + " " + target + " SIP/2.0",
			fmt.Sprintf("Via: SIP/2.0/UDP %s;branch=z9hG4bK%s;rport", peer.LocalAddr(), uuid.NewString()),
			"From: <sip:caller@example.test>;tag=caller",
			"To: " + to,
			fmt.Sprintf("Contact: <sip:caller@%s>", peer.LocalAddr()),
			"Call-ID: " + call,
			fmt.Sprintf("CSeq: %d %s", seq, method),
			"Content-Type: application/sdp",
			fmt.Sprintf("Content-Length: %d", len(body)),
			"",
			body,
		}, "\r\n")
		if _, err := peer.Write([]byte(packet)); err != nil {
			t.Fatal(err)
		}
		if want == 0 {
			return ""
		}
		buf := make([]byte, 8192)
		for {
			n, err := peer.Read(buf)
			if err != nil {
				t.Fatal(err)
			}
			reply := string(buf[:n])
			if strings.HasPrefix(reply, "SIP/2.0 1") {
				continue
			}
			if !strings.HasPrefix(reply, fmt.Sprintf("SIP/2.0 %d ", want)) {
				t.Fatal(reply)
			}
			return reply
		}
	}
	const offer = "v=0\r\nc=IN IP4 172.30.9.10\r\nm=audio 30010 RTP/AVP "
	request("INVITE", 1, offer+"8\r\n", 488)
	call = uuid.NewString()
	reply := request("INVITE", 1, offer+"8 0\r\na=rtpmap:0 PCMU/8000\r\n", 200)
	for _, field := range []string{"m=audio 31000 RTP/AVP 0\r\n", "a=ptime:20", "a=rtpmap:0 PCMU/8000"} {
		if !strings.Contains(reply, field) {
			t.Fatal(reply)
		}
	}
	for _, line := range strings.Split(reply, "\r\n") {
		if strings.HasPrefix(line, "To: ") {
			to = strings.TrimPrefix(line, "To: ")
		}
	}
	select {
	case r := <-control.offers:
		if r.Id != admission || r.TrunkId != trunk || r.RelayPort != 30010 || r.SipCallId != call || r.Number != "+15555550100" {
			t.Fatal(r)
		}
	default:
		t.Fatal("missing admission")
	}
	event := func(ended bool) {
		t.Helper()
		select {
		case e := <-control.events:
			if e.Id != admission || e.Ended != ended || e.Confirmed == ended {
				t.Fatal(e)
			}
		case <-ctx.Done():
			t.Fatal("missing dialog event")
		}
	}
	request("ACK", 1, "", 0)
	event(false)
	request("BYE", 2, "", 200)
	event(true)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("listener did not stop")
	}
}
