// SPDX-License-Identifier: Apache-2.0
// Compatibility adaptation of the public ESurfingClient-CVersion
// 5a60652 KeyData.c and tea_triple_ecb.c. These fixed protocol parameters
// are public and provide neither peer authentication nor transport security.
package cipher

import (
	"strings"
)

const windowsTEAID = "0A4E0BB5-A13D-4FB1-A5C5-D78F1D92CE64"

type windowsTEA struct {
	keys [3][4]uint32
	iv   []byte
}

func (t windowsTEA) Encrypt(text string) string {
	if text == "" || strings.IndexByte(text, 0) >= 0 {
		return ""
	}
	buf := padToMultipleOf8([]byte(text))
	defer clear(buf)
	prev := t.iv
	for i := 0; i < len(buf); i += 8 {
		a, b := getUint32BE(buf, i), getUint32BE(buf, i+4)
		if len(prev) != 0 {
			a ^= getUint32BE(prev, 0)
			b ^= getUint32BE(prev, 4)
			prev = buf[i : i+8]
		}
		for _, k := range t.keys {
			var sum uint32
			for range xteaNumRounds {
				a += (b ^ sum) + k[sum&3] + (b<<4 ^ b>>5)
				sum += xteaDelta
				b += (a ^ sum) + k[(sum>>11)&3] + (a<<4 ^ a>>5)
			}
		}
		setUint32BE(buf, i, a)
		setUint32BE(buf, i+4, b)
	}
	return hexEncode(buf)
}

func (t windowsTEA) Decrypt(text string) string {
	if text == "" || len(text)%16 != 0 {
		return ""
	}
	buf, err := hexDecode(text)
	if err != nil {
		return ""
	}
	defer clear(buf)
	// Walk backwards so the preceding CBC block is still ciphertext.
	for i := len(buf) - 8; i >= 0; i -= 8 {
		a, b := getUint32BE(buf, i), getUint32BE(buf, i+4)
		prev := t.iv
		if len(prev) != 0 && i > 0 {
			prev = buf[i-8 : i]
		}
		for j := len(t.keys) - 1; j >= 0; j-- {
			k := t.keys[j]
			sum := uint32(0xc6ef3720)
			for range xteaNumRounds {
				b -= (a ^ sum) + k[(sum>>11)&3] + (a<<4 ^ a>>5)
				sum -= xteaDelta
				a -= (b ^ sum) + k[sum&3] + (b<<4 ^ b>>5)
			}
		}
		if len(prev) != 0 {
			a ^= getUint32BE(prev, 0)
			b ^= getUint32BE(prev, 4)
		}
		setUint32BE(buf, i, a)
		setUint32BE(buf, i+4, b)
	}
	return string(stripTrailingZeros(buf))
}
