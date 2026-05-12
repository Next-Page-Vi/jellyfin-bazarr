package main

import (
	"hash/crc32"
	"strconv"
)

func stableID(parts ...string) int {
	h := crc32.NewIEEE()
	for _, part := range parts {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{0})
	}
	id := int(h.Sum32() & 0x7fffffff)
	if id == 0 {
		return 1
	}
	return id
}

func atoiID(value string) (int, bool) {
	id, err := strconv.Atoi(value)
	return id, err == nil
}
