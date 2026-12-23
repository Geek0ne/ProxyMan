package node

import (
	"fmt"
	"strings"
)

// ClashProxy renders a node as a Mihomo/Clash proxy mapping.
func ClashProxy(n *Node) map[string]any {
	typ := clashType(n.Type)
	p := map[string]any{
		"name":   n.Name,
		"type":   typ,
		"server": n.Server,
		"port":   n.Port,
	}
	if n.UUID != "" {
		p["uuid"] = n.UUID
	}
	if n.Password != "" {
		p["password"] = n.Password
	}
	if n.Cipher != "" {
		p["cipher"] = n.Cipher
	}
	if n.SNI != "" {
		if typ == "vless" || typ == "vmess" {
			p["servername"] = n.SNI
		} else {
			p["sni"] = n.SNI
		}
	}
	if n.TLS || n.Security == "reality" {
		p["tls"] = true
	}
	if n.SkipCertVerify {
		p["skip-cert-verify"] = true
	}
	if n.Fingerprint != "" {
		p["client-fingerprint"] = n.Fingerprint
	}
	if n.Security == "reality" && n.PublicKey != "" {
		ro := map[string]any{"public-key": n.PublicKey}
		if n.ShortID != "" {
			ro["short-id"] = n.ShortID
		}
		p["reality-opts"] = ro
	}
	if n.Network != "" {
		p["network"] = n.Network
	}
	if n.Network == "ws" {
		opts := map[string]any{}
		if n.WSPath != "" {
			opts["path"] = n.WSPath
		}
		if n.WSHost != "" {
			opts["headers"] = map[string]any{"Host": n.WSHost}
		}
		if len(opts) > 0 {
			p["ws-opts"] = opts
		}
	}
	if n.Network == "grpc" && n.GRPCService != "" {
		p["grpc-opts"] = map[string]any{"grpc-service-name": n.GRPCService}
	}
	if n.Flow != "" {
		p["flow"] = n.Flow
	}
	if len(n.Alpn) > 0 {
		p["alpn"] = n.Alpn
	}
	for k, v := range n.Params {
		p[k] = v
	}
	return p
}

func clashType(t string) string {
	switch strings.ToLower(t) {
	case "shadowsocks", "ss":
		return "ss"
	case "shadowsocks-r", "ssr":
		return "ssr"
	case "hysteria2", "hy2":
		return "hysteria2"
	case "hysteria":
		return "hysteria"
	case "tuic":
		return "tuic"
	default:
		return strings.ToLower(t)
	}
}

// SupportsXray reports whether ProxyMan can render a valid Xray outbound for this node type.
func SupportsXray(typ string) bool {
	switch strings.ToLower(typ) {
	case "vmess", "vless", "trojan", "shadowsocks", "ss", "socks", "socks5", "http":
		return true
	default:
		return false
	}
}

// XrayOutbound renders a node as an Xray outbound mapping.
func XrayOutbound(n *Node) map[string]any {
	out, err := XrayOutboundWithTag(n, fmt.Sprintf("proxy-%s", sanitise(n.Name)))
	if err != nil {
		return map[string]any{
			"tag":      fmt.Sprintf("proxy-%s", sanitise(n.Name)),
			"protocol": strings.ToLower(n.Type),
			"settings": map[string]any{"address": n.Server, "port": n.Port},
		}
	}
	return out
}

// XrayOutboundWithTag renders a node as an Xray outbound with an explicit tag,
// returning an error for protocols Xray cannot handle directly.
func XrayOutboundWithTag(n *Node, tag string) (map[string]any, error) {
	protocol := strings.ToLower(n.Type)
	settings := map[string]any{}
	switch protocol {
	case "vmess":
		user := map[string]any{"id": n.UUID, "alterId": 0, "security": "auto"}
		if n.Cipher != "" && n.Cipher != "auto" {
			user["security"] = n.Cipher
		}
		settings["vnext"] = []any{map[string]any{
			"address": n.Server,
			"port":    n.Port,
			"users":   []any{user},
		}}
	case "vless":
		user := map[string]any{"id": n.UUID, "encryption": "none"}
		if n.Flow != "" {
			user["flow"] = n.Flow
		}
		settings["vnext"] = []any{map[string]any{
			"address": n.Server,
			"port":    n.Port,
			"users":   []any{user},
		}}
	case "trojan":
		settings["servers"] = []any{map[string]any{
			"address":  n.Server,
			"port":     n.Port,
			"password": n.Password,
		}}
	case "shadowsocks", "ss":
		protocol = "shadowsocks"
		m := map[string]any{
			"address":  n.Server,
			"port":     n.Port,
			"password": n.Password,
		}
		if n.Cipher != "" {
			m["method"] = n.Cipher
		}
		settings["servers"] = []any{m}
	case "socks", "socks5":
		protocol = "socks"
		srv := map[string]any{"address": n.Server, "port": n.Port}
		if n.Password != "" || n.UUID != "" {
			srv["users"] = []any{map[string]any{"user": n.UUID, "pass": n.Password}}
		}
		settings["servers"] = []any{srv}
	case "http":
		srv := map[string]any{"address": n.Server, "port": n.Port}
		if n.Password != "" || n.UUID != "" {
			srv["users"] = []any{map[string]any{"user": n.UUID, "pass": n.Password}}
		}
		settings["servers"] = []any{srv}
	default:
		return nil, fmt.Errorf("protocol %q is not supported by xray outbound renderer", n.Type)
	}

	out := map[string]any{
		"tag":      tag,
		"protocol": protocol,
		"settings": settings,
	}

	stream := map[string]any{}
	if n.Network != "" {
		stream["network"] = n.Network
	}
	if n.Network == "ws" {
		ws := map[string]any{}
		if n.WSPath != "" {
			ws["path"] = n.WSPath
		}
		if n.WSHost != "" {
			ws["headers"] = map[string]any{"Host": n.WSHost}
		}
		stream["wsSettings"] = ws
	}
	if n.Network == "grpc" && n.GRPCService != "" {
		stream["grpcSettings"] = map[string]any{"serviceName": n.GRPCService}
	}

	if n.Security == "reality" {
		stream["security"] = "reality"
		rs := map[string]any{}
		if n.SNI != "" {
			rs["serverName"] = n.SNI
		}
		if n.Fingerprint != "" {
			rs["fingerprint"] = n.Fingerprint
		}
		if n.PublicKey != "" {
			rs["publicKey"] = n.PublicKey
		}
		if n.ShortID != "" {
			rs["shortId"] = n.ShortID
		}
		if n.SpiderX != "" {
			rs["spiderX"] = n.SpiderX
		}
		stream["realitySettings"] = rs
	} else if n.SNI != "" || n.TLS || n.Security == "tls" {
		stream["security"] = "tls"
		tls := map[string]any{}
		if n.SNI != "" {
			tls["serverName"] = n.SNI
		}
		if n.Fingerprint != "" {
			tls["fingerprint"] = n.Fingerprint
		}
		if len(n.Alpn) > 0 {
			tls["alpn"] = n.Alpn
		}
		if n.SkipCertVerify {
			tls["allowInsecure"] = true
		}
		if len(tls) > 0 {
			stream["tlsSettings"] = tls
		}
	}

	if len(stream) > 0 {
		out["streamSettings"] = stream
	}
	return out, nil
}

func sanitise(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		s = "node"
	}
	return s
}
