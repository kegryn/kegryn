package signaling

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
	"github.com/google/uuid"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
)

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)

func Serve(ctx context.Context, control pb.MediaControlServiceClient) error {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{
		IP:   net.IPv4(127, 0, 0, 1),
		Port: 5070,
	})
	if err != nil {
		return err
	}
	return serve(ctx, control, conn)
}

func serve(ctx context.Context, control pb.MediaControlServiceClient, conn *net.UDPConn) error {
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	port := conn.LocalAddr().(*net.UDPAddr).Port
	ua, err := sipgo.NewUA()
	if err != nil {
		return err
	}
	defer ua.Close()
	srv, err := sipgo.NewServer(ua)
	if err != nil {
		return err
	}
	client, err := sipgo.NewClient(ua)
	if err != nil {
		return err
	}
	dialogs := sipgo.NewDialogServerCache(
		client,
		sip.ContactHeader{Address: sip.Uri{
			Scheme: "sip",
			User:   "voice",
			Host:   "127.0.0.1",
			Port:   port,
		}},
	)
	srv.OnAck(func(req *sip.Request, tx sip.ServerTransaction) { _ = dialogs.ReadAck(req, tx) })
	srv.OnBye(func(req *sip.Request, tx sip.ServerTransaction) {
		if err := dialogs.ReadBye(req, tx); err != nil {
			_ = tx.Respond(sip.NewResponseFromRequest(req, 481, "Unknown dialog", nil))
		}
	})
	srv.OnInvite(func(req *sip.Request, tx sip.ServerTransaction) {
		id, target, found := strings.Cut(req.Recipient.User, ".")
		admissionID, idErr := uuid.Parse(id)
		trunk, number, ok := strings.Cut(target, ".")
		trunkID, trunkErr := uuid.Parse(trunk)
		port, err := relayPort(string(req.Body()))
		if !found || idErr != nil || admissionID == uuid.Nil ||
			!ok || trunkErr != nil || trunkID == uuid.Nil || !e164.MatchString(number) ||
			err != nil || req.CallID() == nil || req.From() == nil || req.Contact() == nil {
			_ = tx.Respond(sip.NewResponseFromRequest(req, 488, "PCMU required", nil))
			return
		}
		dialog, err := dialogs.ReadInvite(req, tx)
		if err != nil {
			_ = tx.Respond(sip.NewResponseFromRequest(req, 400, "Invalid dialog", nil))
			return
		}
		defer dialog.Close()
		call := req.CallID().Value()
		offer, cancel := context.WithTimeout(dialog.Context(), 10*time.Second)
		answer, err := control.OfferInbound(
			offer,
			&pb.InboundOffer{
				Id:        id,
				TrunkId:   trunk,
				Number:    number,
				SipCallId: call,
				FromUri:   req.From().Address.String(),
				RelayPort: port,
			},
		)
		cancel()
		observe := func(confirmed, ended bool) bool {
			callCtx, done := context.WithTimeout(context.Background(), 2*time.Second)
			defer done()
			response, err := control.ObserveInbound(
				callCtx,
				&pb.InboundEvent{
					Id:        id,
					SipCallId: call,
					Confirmed: confirmed,
					Ended:     ended,
				},
			)
			return err == nil && response.Live
		}
		defer observe(false, true)
		if err != nil || answer == nil || net.ParseIP(answer.MediaHost).To4() == nil ||
			answer.LocalPort == 0 ||
			answer.LocalPort > 65535 {
			_ = dialog.Respond(503, "Voice unavailable", nil)
			return
		}
		if err := dialog.RespondSDP(audioAnswer(answer)); err != nil {
			return
		}

		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for live := observe(true, false); live && ctx.Err() == nil; live = observe(false, false) {
			select {
			case <-dialog.Context().Done():
				return
			case <-ctx.Done():
			case <-ticker.C:
			}
		}
		bye, done := context.WithTimeout(context.Background(), 2*time.Second)
		defer done()
		_ = dialog.Bye(bye)
	})
	return srv.ServeUDP(conn)
}

func audioAnswer(answer *pb.StartSessionResponse) []byte {
	lines := []string{
		"v=0",
		fmt.Sprintf("o=kegryn %d 1 IN IP4 %s", time.Now().UnixNano(), answer.MediaHost),
		"s=voice",
		"c=IN IP4 " + answer.MediaHost,
		"t=0 0",
		fmt.Sprintf("m=audio %d RTP/AVP 0", answer.LocalPort),
		"a=rtpmap:0 PCMU/8000",
		"a=ptime:20",
		"a=sendrecv",
	}
	return []byte(strings.Join(lines, "\r\n") + "\r\n")
}

// Accept a single anchored PCMU stream. Never forward caller-provided
// addresses or arbitrary transport parameters to Python.
func relayPort(sdp string) (uint32, error) {
	bad := errors.New("invalid internal PCMU offer")
	var port uint64
	anchored := false
	for _, line := range strings.Split(sdp, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "c="):
			if line != "c=IN IP4 172.30.9.10" {
				return 0, bad
			}
			anchored = true
		case strings.HasPrefix(line, "m="):
			fields := strings.Fields(line)
			if port != 0 || len(fields) < 4 || fields[0] != "m=audio" || fields[2] != "RTP/AVP" ||
				!slices.Contains(fields[3:], "0") {
				return 0, bad
			}
			v, err := strconv.ParseUint(fields[1], 10, 16)
			if err != nil || v < 30000 || v > 39999 {
				return 0, bad
			}
			port = v
		case strings.HasPrefix(line, "a=rtpmap:"):
			fields := strings.Fields(line)
			if len(fields) != 2 {
				return 0, bad
			}
			if fields[0] == "a=rtpmap:0" && !strings.EqualFold(fields[1], "PCMU/8000") &&
				!strings.EqualFold(fields[1], "PCMU/8000/1") {
				return 0, bad
			}
		case strings.HasPrefix(line, "a=maxptime:"):
			maxTime, err := strconv.Atoi(strings.TrimPrefix(line, "a=maxptime:"))
			if err != nil || maxTime < 20 {
				return 0, bad
			}
		case strings.HasPrefix(line, "a=ptime:") && line != "a=ptime:20",
			line == "a=inactive",
			line == "a=sendonly",
			line == "a=recvonly":
			return 0, bad
		}
	}
	if !anchored || port == 0 {
		return 0, bad
	}
	return uint32(port), nil
}
