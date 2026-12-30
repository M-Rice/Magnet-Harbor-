package magnet

import (
	"encoding/base32"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

var sample = strings.Repeat("ab12", 10)

func TestParse(t *testing.T) {
	b, _ := hex.DecodeString(sample)
	for _, raw := range []string{"magnet:?xt=urn:btih:" + sample, " MAGNET:?XT=urn:btih:" + strings.ToUpper(sample) + " ", "magnet:?dn=测试&xt=urn:btih:" + base32.StdEncoding.EncodeToString(b)} {
		m, e := Parse(raw)
		if e != nil || m.InfoHash != sample {
			t.Fatalf("%q: %v %#v", raw, e, m)
		}
	}
}
func TestRejectInvalid(t *testing.T) {
	cases := []struct {
		raw  string
		want error
	}{{"https://example.com", ErrNotMagnet}, {"magnet:?dn=movie", ErrMissingXT}, {"magnet:?xt=urn:btih:" + sample[:39], ErrInvalidHash}, {"magnet:?xt=urn:btih:" + strings.Repeat("g", 40), ErrInvalidHash}}
	for _, c := range cases {
		if _, e := Parse(c.raw); !errors.Is(e, c.want) {
			t.Errorf("%s: %v", c.raw, e)
		}
	}
	for _, raw := range []string{"magnet:?xt=urn:btmh:1220abc", "magnet:?xt=urn:btih:" + sample + "&xt=urn:btih:" + strings.Repeat("a", 40), "magnet:?xt=%ZZ"} {
		if _, e := Parse(raw); e == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
func TestNormalizationAndTrackerFiltering(t *testing.T) {
	raw := "magnet:?tr=https%3A%2F%2Ftracker.example.org%2Fannounce&dn=Movie%20Name&xt=urn:btih:" + sample + "&tr=https%3A%2F%2Ftracker.example.org%2Fannounce&tr=http://127.0.0.1/secret&xs=http://private/metadata&ws=http://private/file"
	m, e := Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	if m.DisplayName != "Movie Name" || len(m.Trackers) != 1 || strings.Contains(m.Raw, "xs=") || strings.Contains(m.Raw, "ws=") {
		t.Fatalf("unexpected normalized magnet: %#v", m)
	}
}
