package rtpengine

import (
	"fmt"
	"strings"
	"time"
)

type Config struct {
	Address        string
	ConnectTimeout time.Duration
	CommandTimeout time.Duration
	MaxRetries     int
}

func DefaultConfig(address string) Config {
	return Config{
		Address:        strings.TrimSpace(address),
		ConnectTimeout: 5 * time.Second,
		CommandTimeout: 5 * time.Second,
		MaxRetries:     2,
	}
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.Address) == "" {
		return fmt.Errorf("RTPEngine address is required")
	}
	if c.ConnectTimeout <= 0 {
		return fmt.Errorf("RTPEngine connect timeout must be positive")
	}
	if c.CommandTimeout <= 0 {
		return fmt.Errorf("RTPEngine command timeout must be positive")
	}
	if c.MaxRetries < 0 {
		return fmt.Errorf("RTPEngine max retries cannot be negative")
	}
	return nil
}

type Command string

const (
	CommandPing   Command = "ping"
	CommandOffer  Command = "offer"
	CommandAnswer Command = "answer"
	CommandDelete Command = "delete"
	CommandQuery  Command = "query"
)

type Session struct {
	CallID    string
	FromTag   string
	ToTag     string
	Branch    string
	CreatedAt time.Time
}

func (s Session) Validate() error {
	if strings.TrimSpace(s.CallID) == "" {
		return fmt.Errorf("RTPEngine call ID is required")
	}
	if strings.TrimSpace(s.FromTag) == "" {
		return fmt.Errorf("RTPEngine from tag is required")
	}
	if strings.TrimSpace(s.Branch) == "" {
		return fmt.Errorf("RTPEngine branch is required")
	}
	return nil
}

type OfferRequest struct {
	Session Session
	SDP     string
	Flags   []string
}

func (r OfferRequest) Validate() error {
	if err := r.Session.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(r.SDP) == "" {
		return fmt.Errorf("RTPEngine offer SDP is required")
	}
	return nil
}

type AnswerRequest struct {
	Session Session
	SDP     string
	Flags   []string
}

func (r AnswerRequest) Validate() error {
	if err := r.Session.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(r.SDP) == "" {
		return fmt.Errorf("RTPEngine answer SDP is required")
	}
	return nil
}

type DeleteRequest struct {
	Session Session
	Flags   []string
}

func (r DeleteRequest) Validate() error {
	return r.Session.Validate()
}

type BencodeKind uint8

const (
	BencodeBytes BencodeKind = iota + 1
	BencodeInteger
	BencodeList
	BencodeDictionary
)

type BencodeValue struct {
	Kind       BencodeKind
	Bytes      []byte
	Integer    int64
	List       []BencodeValue
	Dictionary map[string]BencodeValue
}

func bencodeBytes(value []byte) BencodeValue {
	return BencodeValue{Kind: BencodeBytes, Bytes: append([]byte(nil), value...)}
}
func bencodeString(value string) BencodeValue { return bencodeBytes([]byte(value)) }
func bencodeInteger(value int64) BencodeValue {
	return BencodeValue{Kind: BencodeInteger, Integer: value}
}
func bencodeList(value []BencodeValue) BencodeValue {
	return BencodeValue{Kind: BencodeList, List: value}
}
func bencodeDictionary(value map[string]BencodeValue) BencodeValue {
	return BencodeValue{Kind: BencodeDictionary, Dictionary: value}
}

func (v BencodeValue) String() string {
	if v.Kind != BencodeBytes {
		return ""
	}
	return string(v.Bytes)
}

type OfferResponse struct {
	SDP  string
	Data map[string]BencodeValue
}

type AnswerResponse struct {
	SDP  string
	Data map[string]BencodeValue
}

type QueryResponse struct {
	Data map[string]BencodeValue
}

type Response struct {
	Result string
	Error  string
	Data   map[string]BencodeValue
}

func (r Response) OK() bool {
	return strings.EqualFold(r.Result, "ok")
}

func (r Response) String(key string) string {
	return r.Data[key].String()
}

func (r Response) RequiredString(key string) (string, error) {
	value := strings.TrimSpace(r.String(key))
	if value == "" {
		return "", fmt.Errorf("RTPEngine response field %q is required", key)
	}
	return value, nil
}

// NewSession creates a validated RTPEngine session.
func NewSession(callID, fromTag, branch string) (Session, error) {
	session := Session{
		CallID:    strings.TrimSpace(callID),
		FromTag:   strings.TrimSpace(fromTag),
		Branch:    strings.TrimSpace(branch),
		CreatedAt: time.Now().UTC(),
	}
	if err := session.Validate(); err != nil {
		return Session{}, err
	}
	return session, nil
}

// WithToTag returns a copy of the session with the normalized to-tag.
func (s Session) WithToTag(toTag string) Session {
	s.ToTag = strings.TrimSpace(toTag)
	return s
}

// String returns a stable human-readable session identifier.
func (s Session) String() string {
	if s.ToTag == "" {
		return fmt.Sprintf("%s/%s/%s", s.CallID, s.FromTag, s.Branch)
	}
	return fmt.Sprintf("%s/%s/%s/%s", s.CallID, s.FromTag, s.ToTag, s.Branch)
}

func sessionParams(session Session, sdp string, flags []string) map[string]BencodeValue {
	params := map[string]BencodeValue{
		"call-id":    bencodeString(session.CallID),
		"from-tag":   bencodeString(session.FromTag),
		"via-branch": bencodeString(session.Branch),
	}
	if session.ToTag != "" {
		params["to-tag"] = bencodeString(session.ToTag)
	}
	if sdp != "" {
		params["sdp"] = bencodeString(sdp)
	}
	if len(flags) > 0 {
		items := make([]BencodeValue, 0, len(flags))
		for _, flag := range flags {
			items = append(items, bencodeString(flag))
		}
		params["flags"] = bencodeList(items)
	}
	return params
}
