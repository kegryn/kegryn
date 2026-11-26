package rtpengine

import "errors"

var (
	ErrInvalidConfig   = errors.New("rtpengine: invalid client configuration")
	ErrInvalidRequest  = errors.New("rtpengine: invalid request")
	ErrClientClosed    = errors.New("rtpengine: client is closed")
	ErrInvalidResponse = errors.New("rtpengine: invalid NG response")
	ErrCommandFailed   = errors.New("rtpengine: command failed")
)
