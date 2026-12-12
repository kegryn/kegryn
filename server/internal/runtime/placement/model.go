package placement

import "errors"

var ErrNoCapacity = errors.New("no runtime capacity available")
var ErrOwnerUnavailable = errors.New("runtime session owner unavailable")
