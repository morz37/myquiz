package rooms

import (
	"crypto/rand"
	"math/big"
)

// codeAlphabet excludes easily confused characters (0/O/1/I/L/l).
const codeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

// CodeLength is the number of characters in a room code.
const CodeLength = 6

// generateCode returns a random room code using a crypto-secure source.
func generateCode() (string, error) {
	buf := make([]byte, CodeLength)
	max := big.NewInt(int64(len(codeAlphabet)))
	for i := range buf {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = codeAlphabet[n.Int64()]
	}
	return string(buf), nil
}
