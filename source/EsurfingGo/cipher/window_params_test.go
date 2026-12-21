package cipher

import (
	"bytes"
	"testing"
)

func TestLegacyDESRoundTrip(t *testing.T) {
	key := []byte("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKL")
	for _, c := range []Cipher{NewDESECBSix(key), NewDESedeDoubleCBCAndroid(key, key[:8])} {
		for _, s := range []string{"12345678", "<response>test</response>"} {
			if c.Decrypt(c.Encrypt(s)) != s || c.Decrypt("ff") != "" {
				t.Fatal("invalid DES round trip")
			}
		}
	}
}
func TestCandidateBounds(t *testing.T) {
	id := "76C9B8BC-FCAA-445A-93CC-D22B9413159D"
	b := append([]byte("001@"), bytes.Repeat([]byte{1}, 64)...)
	b = append(b, 36)
	b = append(b, id...)
	b = append(b, make([]byte, 64)...)
	for i := 0; i <= len(b); i++ {
		if c, e := WindowsCandidate(id, b[:i]); c != nil || e == nil {
			t.Fatal(i)
		}
	}
}
