package cipher

import (
	"os"
	"strings"
	"testing"
)

func TestWindowsReference(t *testing.T) {
	b, e := os.ReadFile("testdata/windows.txt")
	if e != nil {
		t.Fatal(e)
	}
	seen := map[string]int{}
	for _, row := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		x := strings.Fields(row)
		c, e := NewCipher(x[0])
		if e != nil || c.Encrypt(x[1]) != x[2] || c.Decrypt(x[2]) != x[1] {
			t.Fatalf("reference mismatch %s %s", x[0], x[1])
		}
		seen[x[0]]++
	}
	for id := range windowsProfiles {
		if seen[id] != 3 {
			t.Fatal(id)
		}
	}
}
