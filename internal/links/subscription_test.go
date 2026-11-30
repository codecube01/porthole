package links

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
)

var subLinks = []string{
	"vless://" + testUUID + "@example.com:443?security=none#a",
	"trojan://pw@example.org:443#b",
}

func TestDecodeSubscription_Base64(t *testing.T) {
	body := strings.Join(subLinks, "\r\n") + "\r\n"
	for name, enc := range map[string]string{
		"padded":   base64.StdEncoding.EncodeToString([]byte(body)),
		"unpadded": base64.RawStdEncoding.EncodeToString([]byte(body)),
		"url":      base64.RawURLEncoding.EncodeToString([]byte(body)),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := DecodeSubscription([]byte(enc + "\n"))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, subLinks) {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func TestDecodeSubscription_Plain(t *testing.T) {
	body := "# comment\r\n" + subLinks[0] + "\r\n\r\nrandom text\r\n" + subLinks[1] + "\n"
	got, err := DecodeSubscription([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, subLinks) {
		t.Fatalf("got %q", got)
	}
}

func TestDecodeSubscription_BOM(t *testing.T) {
	const bom = "\xef\xbb\xbf"
	body := strings.Join(subLinks, "\n") + "\n"
	for name, in := range map[string]string{
		"plain":         bom + body,
		"base64":        bom + base64.StdEncoding.EncodeToString([]byte(body)),
		"base64 of bom": base64.StdEncoding.EncodeToString([]byte(bom + body)),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := DecodeSubscription([]byte(in))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, subLinks) {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func TestDecodeSubscription_HTML(t *testing.T) {
	_, err := DecodeSubscription([]byte("<!DOCTYPE html><html><body>Just a moment... Cloudflare</body></html>"))
	if err == nil || !strings.Contains(err.Error(), "no links") {
		t.Fatalf("err = %v", err)
	}
}

func TestDecodeSubscription_Empty(t *testing.T) {
	for _, b := range []string{"", "  \n"} {
		if _, err := DecodeSubscription([]byte(b)); err == nil {
			t.Fatalf("want error for %q", b)
		}
	}
}
