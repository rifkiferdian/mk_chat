package chat

import (
	"encoding/hex"
	"strconv"
)

func parseID(v string) (uint64, error) {
	id, e := strconv.ParseUint(v, 10, 64)
	if e != nil || id == 0 {
		return 0, ErrInvalid
	}
	return id, nil
}
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for _, i := range []int{8, 13, 18, 23} {
		if s[i] != '-' {
			return false
		}
	}
	v := s[:8] + s[9:13] + s[14:18] + s[19:23] + s[24:]
	_, e := hex.DecodeString(v)
	return e == nil
}
