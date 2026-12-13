package themeedit

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestValidateColorExactByteAlphabetAndLength(t *testing.T) {
	check := func(s string) {
		t.Helper()
		want := false
		if (len(s) == 7 || len(s) == 9) && s[0] == '#' {
			_, err := hex.DecodeString(s[1:])
			want = err == nil
		}
		if (ValidateColor(s) == nil) != want {
			t.Fatalf("unexpected validation of %q", s)
		}
	}
	for _, s := range []string{"#aF129B", "#80cDb0fF"} {
		check(s)
		for i := range len(s) {
			for b := range 256 {
				check(s[:i] + string([]byte{byte(b)}) + s[i+1:])
			}
		}
	}
	for i := range 18 {
		check("#" + strings.Repeat("a", i))
	}
	for _, s := range []string{"", "aabbcc", "＃ffffff", "#０００", "#fffffg", "#FfF", " #ffffff", "#ffffff\n", "#ff ffaa", "#abcdef00 ", "#1e+201"} {
		check(s)
	}
}
