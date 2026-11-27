package rtpengine

// Command identifies an RTPengine NG control command.
type Command string

const (
	CommandOffer  Command = "offer"
	CommandAnswer Command = "answer"
	CommandDelete Command = "delete"
	CommandQuery  Command = "query"
)

// Request contains the common NG call identifiers and command parameters.
// Additional carries command-specific NG fields not represented here.
type Request struct {
	Command    Command
	CallID     string
	FromTag    string
	ToTag      string
	ViaBranch  string
	SDP        string
	Additional map[string]any
}

// Response contains common RTPengine response fields. Fields retains the
// complete decoded response for commands with additional response data.
type Response struct {
	Result string
	SDP    string
	Fields map[string]any
}
