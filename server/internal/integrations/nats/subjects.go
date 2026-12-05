package nats

const (
	JobsStreamName   = "KEGRYN_JOBS"
	EventsStreamName = "KEGRYN_EVENTS"
	DLQStreamName    = "KEGRYN_DLQ"

	JobsSubjectPrefix   = "kegryn.job."
	EventsSubjectPrefix = "kegryn.event."
	DLQSubjectPrefix    = "kegryn.dlq."

	JobsSubject   = JobsSubjectPrefix + ">"
	EventsSubject = EventsSubjectPrefix + ">"
	DLQSubject    = DLQSubjectPrefix + ">"
)
