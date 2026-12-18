package challenges

import "encoding/hex"

func validFlowID(id string) bool {
	if len(id) != 32 {
		return false
	}
	raw, err := hex.DecodeString(id)
	return err == nil && hex.EncodeToString(raw) == id
}

func validCode(code string) bool {
	if len(code) != 6 {
		return false
	}
	for i := range len(code) {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}
	return true
}

func (p Purpose) valid() bool {
	switch p {
	case PurposeEmailLogin, PurposeEmailChange, PurposeEmailVerification, PurposePasswordRecovery:
		return true
	default:
		return false
	}
}
