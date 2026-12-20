// Package hasher computes the SIP digest used by OpenSIPS.
package hasher

import (
	"crypto/md5" // #nosec G501 -- MD5 is required by the SIP Digest protocol.
	"encoding/hex"
)

func ComputeHA1MD5(username, domain, password string) string {
	sum := md5.Sum([]byte(username + ":" + domain + ":" + password))
	return hex.EncodeToString(sum[:])
}
