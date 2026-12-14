package placement

import "errors"

var ErrNoWorker = errors.New("no runtime worker available")
var ErrOwnerUnavailable = errors.New("runtime session owner unavailable")
