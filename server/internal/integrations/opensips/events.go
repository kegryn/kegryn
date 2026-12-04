package opensips

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

type EventHandler func(context.Context, Event) error

func (e Event) Validate() error {
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("OpenSIPS event name is required")
	}
	return nil
}

func (c *Client) SubscribeEvent(ctx context.Context, name, socket string, expires time.Duration) error {
	if err := c.validate(ctx); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	socket = strings.TrimSpace(socket)
	if name == "" || socket == "" || expires < 0 {
		return fmt.Errorf("valid OpenSIPS event name, listener socket, and expiry are required")
	}
	_, err := c.Command(ctx, Command{
		Name: "event_subscribe",
		Params: []any{name, socket, strconv.FormatInt(int64(expires/time.Second), 10)},
	})
	if err != nil {
		return fmt.Errorf("subscribe to OpenSIPS event %q: %w", name, err)
	}
	return nil
}

func (c *Client) Events(ctx context.Context, address string, handler EventHandler) error {
	if ctx == nil || handler == nil {
		return fmt.Errorf("OpenSIPS event context and handler are required")
	}
	address = strings.TrimSpace(address)
	if address == "" {
		return fmt.Errorf("OpenSIPS event listener address is required")
	}
	conn, err := net.ListenPacket("udp", address)
	if err != nil {
		return fmt.Errorf("listen for OpenSIPS events on %s: %w", address, err)
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	buffer := make([]byte, 65535)
	for {
		n, _, err := conn.ReadFrom(buffer)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("read OpenSIPS event datagram: %w", err)
		}
		var notification struct {
			Method string `json:"method"`
			Params map[string]any `json:"params"`
		}
		if err := json.Unmarshal(buffer[:n], &notification); err != nil {
			return fmt.Errorf("decode OpenSIPS event notification: %w", err)
		}
		event := Event{
			Name: notification.Method,
			Timestamp: time.Now().UTC(),
			Params: make(map[string]string, len(notification.Params)),
		}
		for key, value := range notification.Params {
			event.Params[key] = fmt.Sprint(value)
		}
		if err := event.Validate(); err != nil {
			return err
		}
		if err := handler(ctx, event); err != nil {
			return fmt.Errorf("handle OpenSIPS event %q: %w", event.Name, err)
		}
	}
}
