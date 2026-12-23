package parser

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDetectProtocol(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://example.com/sub", "subscription"},
		{"vmess://abc", "vmess"},
		{"vless://uuid@host:443", "vless"},
		{"trojan://pass@host:443", "trojan"},
		{"ss://abc@host:8388", "shadowsocks"},
		{"hy2://pass@host:443", "hysteria"},
		{"hysteria2://pass@host:443", "hysteria"},
		{"tuic://uuid:pass@host:443", "tuic"},
		{"anytls://pass@host:443", "anytls"},
		{"not-a-link", "unknown"},
	}
	for _, tc := range cases {
		if got := DetectProtocol(tc.in); got != tc.want {
			t.Errorf("DetectProtocol(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseShortUnsupportedLinkNoPanic(t *testing.T) {
	if _, err := ParseProxyLink("bad://x"); err == nil {
		t.Fatal("expected error for unsupported short link")
	}
}

func TestParseVMessNumericPort(t *testing.T) {
	raw := `{"v":"2","ps":"HK-01","add":"hk.example.com","port":8443,"id":"11111111-1111-1111-1111-111111111111","net":"ws","host":"cdn.example.com","path":"/ws","tls":"tls","sni":"sni.example.com"}`
	link := "vmess://" + base64.RawStdEncoding.EncodeToString([]byte(raw))
	n, err := ParseProxyLink(link)
	if err != nil {
		t.Fatalf("parseVMessLink failed: %v", err)
	}
	if n.Port != 8443 || n.Server != "hk.example.com" || n.Name != "HK-01" || !n.TLS || n.WSPATH != "/ws" {
		t.Fatalf("unexpected vmess node: %+v", n)
	}
}

func TestParseVLessReality(t *testing.T) {
	link := "vless://uuid-1@example.com:443?security=reality&type=tcp&flow=xtls-rprx-vision&sni=www.cloudflare.com&fp=chrome&pbk=PUBKEY&sid=abcd&spx=%2F#RealityNode"
	n, err := ParseProxyLink(link)
	if err != nil {
		t.Fatalf("parseVLessLink failed: %v", err)
	}
	if !n.TLS || n.Security != "reality" || n.PublicKey != "PUBKEY" || n.ShortID != "abcd" || n.SpiderX != "/" || n.Fingerprint != "chrome" {
		t.Fatalf("unexpected reality node: %+v", n)
	}
}

func TestParseSSFormats(t *testing.T) {
	// SIP002 with URL-safe unpadded base64
	creds := base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:p:ass"))
	n, err := ParseProxyLink("ss://" + creds + "@ss.example.com:8388#SS-SIP002")
	if err != nil {
		t.Fatalf("SIP002 failed: %v", err)
	}
	if n.Cipher != "aes-256-gcm" || n.Password != "p:ass" || n.Port != 8388 || n.Name != "SS-SIP002" {
		t.Fatalf("unexpected SIP002 node: %+v", n)
	}

	// Legacy base64(method:password@host:port)
	legacy := base64.StdEncoding.EncodeToString([]byte("chacha20-ietf-poly1305:secret@legacy.example.com:9000"))
	n2, err := ParseProxyLink("ss://" + legacy + "#LegacySS")
	if err != nil {
		t.Fatalf("legacy SS failed: %v", err)
	}
	if n2.Cipher != "chacha20-ietf-poly1305" || n2.Password != "secret" || n2.Server != "legacy.example.com" || n2.Port != 9000 {
		t.Fatalf("unexpected legacy SS node: %+v", n2)
	}
}

func TestParseHysteria2TUICAnyTLS(t *testing.T) {
	hy, err := ParseProxyLink("hy2://mypass@hy.example.com:443?sni=hy.sni&insecure=1&obfs=salamander&obfs-password=opass#HY2")
	if err != nil {
		t.Fatalf("hy2 failed: %v", err)
	}
	if hy.Type != "hysteria2" || hy.Password != "mypass" || hy.SNI != "hy.sni" || !hy.SkipCertVerify || hy.Params["obfs"] != "salamander" {
		t.Fatalf("unexpected hy2 node: %+v", hy)
	}

	tuic, err := ParseProxyLink("tuic://uuid-1:tpass@tuic.example.com:8443?sni=tuic.sni&alpn=h3&congestion_control=bbr#TUIC")
	if err != nil {
		t.Fatalf("tuic failed: %v", err)
	}
	if tuic.UUID != "uuid-1" || tuic.Password != "tpass" || tuic.SNI != "tuic.sni" || len(tuic.Alpn) != 1 || tuic.Alpn[0] != "h3" {
		t.Fatalf("unexpected tuic node: %+v", tuic)
	}

	at, err := ParseProxyLink("anytls://apass@at.example.com:443?sni=at.sni&fp=chrome#AnyTLS")
	if err != nil {
		t.Fatalf("anytls failed: %v", err)
	}
	if at.Password != "apass" || at.SNI != "at.sni" || at.Fingerprint != "chrome" {
		t.Fatalf("unexpected anytls node: %+v", at)
	}
}

func TestParseSubscriptionBase64AndPlain(t *testing.T) {
	links := "vless://u1@one.example.com:443?security=tls#One\r\ntrojan://p1@two.example.com:443?sni=two.example.com#Two\n"
	encoded := base64.RawStdEncoding.EncodeToString([]byte(links)) + "\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/b64" {
			_, _ = w.Write([]byte(encoded))
			return
		}
		_, _ = w.Write([]byte(links))
	}))
	defer srv.Close()

	for _, path := range []string{"/b64", "/plain"} {
		sub, err := ParseSubscription(srv.URL + path)
		if err != nil {
			t.Fatalf("ParseSubscription(%s) failed: %v", path, err)
		}
		if sub.Count != 2 {
			t.Errorf("%s: got %d nodes, want 2", path, sub.Count)
		}
	}
}
