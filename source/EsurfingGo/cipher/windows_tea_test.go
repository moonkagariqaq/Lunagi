package cipher

import "testing"

func TestWindowsTEAOfflineReferenceVectors(t *testing.T) {
	// Produced offline by the Apache-2.0 reference C implementation at 5a60652
	// using synthetic inputs. Not an operator or campus login test.
	vs := [][2]string{
		{"MOONLITE", "4A5C92527350E036"},
		{"sample offline payload", "90BA13B08C7EA29C377B0F2B7CE18823B654BF525AE60856"},
		{"<response><response-code>0</response-code></response>", "5D245D0F10F90C151026F2032E79D0C7CBA8F5A5DD3B841A7269B7420FE5B0E225FC313382A5139B33F859AE64EC89AE64B4E2582938EBB4"},
	}
	c, err := NewCipher(windowsTEAID)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if got := c.Encrypt(v[0]); got != v[1] {
			t.Errorf("wire mismatch: %q", got)
		}
		if got := c.Decrypt(v[1]); got != v[0] {
			t.Errorf("unexpected decoded text: %q", got)
		}
	}
	for _, invalid := range []string{"", "AA", "zzzzzzzzzzzzzzzz"} {
		if c.Decrypt(invalid) != "" {
			t.Fatal("malformed ciphertext accepted")
		}
	}
}
