package parser

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxSubscriptionSize = 10 * 1024 * 1024 // 10 MB

// ProxyNode 代理节点配置
type ProxyNode struct {
	Name           string            `json:"name"`
	Type           string            `json:"type"` // vmess, vless, trojan, shadowsocks, hysteria, tuic, anytls
	Server         string            `json:"server"`
	Port           int               `json:"port"`
	UUID           string            `json:"uuid,omitempty"`
	Password       string            `json:"password,omitempty"`
	Cipher         string            `json:"cipher,omitempty"`
	SNI            string            `json:"sni,omitempty"`
	Network        string            `json:"network,omitempty"`
	WSPATH         string            `json:"ws-path,omitempty"`
	WSHost         string            `json:"ws-host,omitempty"`
	GRPCService    string            `json:"grpc-service,omitempty"`
	TLS            bool              `json:"tls"`
	Security       string            `json:"security,omitempty"` // none, tls, reality
	PublicKey      string            `json:"public-key,omitempty"`
	ShortID        string            `json:"short-id,omitempty"`
	SpiderX        string            `json:"spider-x,omitempty"`
	Flow           string            `json:"flow,omitempty"`
	Alpn           []string          `json:"alpn,omitempty"`
	Fingerprint    string            `json:"fingerprint,omitempty"`
	SkipCertVerify bool              `json:"skip-cert-verify,omitempty"`
	Params         map[string]string `json:"params,omitempty"`
}

// Subscription 订阅信息
type Subscription struct {
	Proxies []ProxyNode `json:"proxies"`
	Count   int         `json:"count"`
}

// decodeBase64Flex decodes standard or URL-safe base64 with or without padding.
func decodeBase64Flex(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	// Strip embedded whitespace/newlines common in multi-line subscription payloads.
	compact := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, s)

	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	var lastErr error
	for _, enc := range encodings {
		if b, err := enc.DecodeString(compact); err == nil {
			return b, nil
		} else {
			lastErr = err
		}
	}
	return nil, lastErr
}

// DetectProtocol 检测协议类型
func DetectProtocol(input string) string {
	input = strings.TrimSpace(input)
	lower := strings.ToLower(input)

	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return "subscription"
	}
	if strings.HasPrefix(lower, "vmess://") {
		return "vmess"
	}
	if strings.HasPrefix(lower, "vless://") {
		return "vless"
	}
	if strings.HasPrefix(lower, "trojan://") {
		return "trojan"
	}
	if strings.HasPrefix(lower, "ss://") {
		return "shadowsocks"
	}
	if strings.HasPrefix(lower, "ssr://") {
		return "shadowsocks-r"
	}
	if strings.HasPrefix(lower, "hysteria2://") || strings.HasPrefix(lower, "hy2://") || strings.HasPrefix(lower, "hysteria://") {
		return "hysteria"
	}
	if strings.HasPrefix(lower, "tuic://") {
		return "tuic"
	}
	if strings.HasPrefix(lower, "anytls://") {
		return "anytls"
	}
	if strings.HasPrefix(input, "{") {
		return "json-config"
	}
	if strings.HasPrefix(input, "mixed-port:") || strings.HasPrefix(input, "proxies:") {
		return "yaml-config"
	}

	return "unknown"
}

// ParseProxyLink 解析代理链接
func ParseProxyLink(link string) (*ProxyNode, error) {
	link = strings.TrimSpace(link)
	lower := strings.ToLower(link)

	switch {
	case strings.HasPrefix(lower, "vmess://"):
		return parseVMessLink(link)
	case strings.HasPrefix(lower, "vless://"):
		return parseVLessLink(link)
	case strings.HasPrefix(lower, "trojan://"):
		return parseTrojanLink(link)
	case strings.HasPrefix(lower, "ss://"):
		return parseSSLink(link)
	case strings.HasPrefix(lower, "hysteria2://") || strings.HasPrefix(lower, "hy2://") || strings.HasPrefix(lower, "hysteria://"):
		return parseHysteriaLink(link)
	case strings.HasPrefix(lower, "tuic://"):
		return parseTUICLink(link)
	case strings.HasPrefix(lower, "anytls://"):
		return parseAnyTLSLink(link)
	default:
		preview := link
		if r := []rune(preview); len(r) > 20 {
			preview = string(r[:20]) + "..."
		}
		return nil, fmt.Errorf("unsupported protocol link: %s", preview)
	}
}

func parsePort(raw string) (int, error) {
	if raw == "" {
		return 0, fmt.Errorf("missing port")
	}
	p, err := strconv.Atoi(raw)
	if err != nil || p <= 0 || p > 65535 {
		return 0, fmt.Errorf("invalid port: %s", raw)
	}
	return p, nil
}

func splitALPN(raw string) []string {
	if raw == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func isTruthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// parseVMessLink 解析 vmess:// 链接
func parseVMessLink(link string) (*ProxyNode, error) {
	data := link[len("vmess://"):]
	decoded, err := decodeBase64Flex(data)
	if err != nil {
		return nil, fmt.Errorf("decode vmess link: %w", err)
	}

	var config map[string]any
	if err := json.Unmarshal(decoded, &config); err != nil {
		return nil, fmt.Errorf("parse vmess json: %w", err)
	}

	node := &ProxyNode{
		Type: "vmess",
	}

	if v, ok := config["add"].(string); ok {
		node.Server = strings.TrimSpace(v)
	}
	switch v := config["port"].(type) {
	case string:
		p, err := parsePort(strings.TrimSpace(v))
		if err == nil {
			node.Port = p
		}
	case float64:
		if v > 0 && v <= 65535 {
			node.Port = int(v)
		}
	}
	if v, ok := config["id"].(string); ok {
		node.UUID = v
	}
	if v, ok := config["scy"].(string); ok && v != "" {
		node.Cipher = v
	}
	if v, ok := config["net"].(string); ok {
		node.Network = v
	}
	if v, ok := config["path"].(string); ok {
		if node.Network == "grpc" {
			node.GRPCService = v
		} else {
			node.WSPATH = v
		}
	}
	if v, ok := config["host"].(string); ok {
		node.WSHost = v
	}
	if v, ok := config["tls"].(string); ok {
		if strings.EqualFold(v, "tls") {
			node.TLS = true
			node.Security = "tls"
		}
	}
	if v, ok := config["sni"].(string); ok {
		node.SNI = v
	}
	if v, ok := config["alpn"].(string); ok {
		node.Alpn = splitALPN(v)
	}
	if v, ok := config["fp"].(string); ok {
		node.Fingerprint = v
	}
	if v, ok := config["ps"].(string); ok {
		node.Name = v
	}

	if node.Server == "" || node.Port <= 0 {
		return nil, fmt.Errorf("invalid vmess link: missing server or port")
	}
	if node.Name == "" {
		node.Name = fmt.Sprintf("vmess-%s:%d", node.Server, node.Port)
	}

	return node, nil
}

// parseVLessLink 解析 vless:// 链接
func parseVLessLink(link string) (*ProxyNode, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, fmt.Errorf("invalid vless link: %w", err)
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return nil, fmt.Errorf("invalid vless link: %w", err)
	}
	server := u.Hostname()
	if server == "" {
		return nil, fmt.Errorf("invalid vless link: missing server")
	}

	params := u.Query()
	sec := strings.ToLower(params.Get("security"))
	if sec == "" {
		sec = "none"
	}

	node := &ProxyNode{
		Type:     "vless",
		UUID:     u.User.Username(),
		Server:   server,
		Port:     port,
		Security: sec,
		TLS:      sec == "tls" || sec == "reality",
	}

	node.SNI = params.Get("sni")
	node.Network = params.Get("type")
	node.WSPATH = params.Get("path")
	node.WSHost = params.Get("host")
	node.GRPCService = params.Get("serviceName")
	node.Flow = params.Get("flow")
	node.Fingerprint = params.Get("fp")
	node.PublicKey = params.Get("pbk")
	node.ShortID = params.Get("sid")
	node.SpiderX = params.Get("spx")
	node.Alpn = splitALPN(params.Get("alpn"))
	node.SkipCertVerify = isTruthy(params.Get("allowInsecure")) || isTruthy(params.Get("insecure"))
	node.Name = u.Fragment

	if node.Name == "" {
		node.Name = fmt.Sprintf("vless-%s:%d", node.Server, node.Port)
	}
	return node, nil
}

// parseTrojanLink 解析 trojan:// 链接
func parseTrojanLink(link string) (*ProxyNode, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, fmt.Errorf("invalid trojan link: %w", err)
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return nil, fmt.Errorf("invalid trojan link: %w", err)
	}
	server := u.Hostname()
	if server == "" {
		return nil, fmt.Errorf("invalid trojan link: missing server")
	}

	params := u.Query()
	sec := strings.ToLower(params.Get("security"))
	if sec == "" {
		sec = "tls"
	}

	node := &ProxyNode{
		Type:           "trojan",
		Password:       u.User.Username(),
		Server:         server,
		Port:           port,
		Security:       sec,
		TLS:            sec == "tls" || sec == "reality",
		SNI:            params.Get("sni"),
		Network:        params.Get("type"),
		WSPATH:         params.Get("path"),
		WSHost:         params.Get("host"),
		GRPCService:    params.Get("serviceName"),
		Fingerprint:    params.Get("fp"),
		Alpn:           splitALPN(params.Get("alpn")),
		SkipCertVerify: isTruthy(params.Get("allowInsecure")) || isTruthy(params.Get("insecure")),
		Name:           u.Fragment,
	}

	if node.Name == "" {
		node.Name = fmt.Sprintf("trojan-%s:%d", node.Server, node.Port)
	}
	return node, nil
}

// parseSSLink 解析 ss:// 链接（支持 SIP002 与传统 base64 格式）
func parseSSLink(link string) (*ProxyNode, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, fmt.Errorf("invalid ss link: %w", err)
	}

	name := u.Fragment
	var method, password, server string
	var port int

	if u.Host != "" && u.User != nil {
		// SIP002: ss://base64(method:password)@host:port#name
		server = u.Hostname()
		port, err = parsePort(u.Port())
		if err != nil {
			return nil, fmt.Errorf("invalid ss link: %w", err)
		}

		userRaw := u.User.Username()
		if pass, hasPass := u.User.Password(); hasPass {
			method = userRaw
			password = pass
		} else {
			decoded, decErr := decodeBase64Flex(userRaw)
			if decErr != nil {
				return nil, fmt.Errorf("decode ss credentials: %w", decErr)
			}
			parts := strings.SplitN(string(decoded), ":", 2)
			if len(parts) != 2 {
				return nil, fmt.Errorf("invalid ss cipher:password format")
			}
			method, password = parts[0], parts[1]
		}
	} else {
		// Legacy: ss://base64(method:password@host:port)#name
		raw := link[len("ss://"):]
		if idx := strings.IndexByte(raw, '#'); idx >= 0 {
			if name == "" {
				name, _ = url.QueryUnescape(raw[idx+1:])
			}
			raw = raw[:idx]
		}
		decoded, decErr := decodeBase64Flex(raw)
		if decErr != nil {
			return nil, fmt.Errorf("decode ss link: %w", decErr)
		}
		legacyURL, parseErr := url.Parse("ss://" + string(decoded))
		if parseErr != nil {
			return nil, fmt.Errorf("invalid legacy ss link: %w", parseErr)
		}
		server = legacyURL.Hostname()
		port, err = parsePort(legacyURL.Port())
		if err != nil {
			return nil, fmt.Errorf("invalid legacy ss link: %w", err)
		}
		method = legacyURL.User.Username()
		password, _ = legacyURL.User.Password()
	}

	if server == "" || method == "" {
		return nil, fmt.Errorf("invalid ss link: missing server or method")
	}

	node := &ProxyNode{
		Type:     "shadowsocks",
		Cipher:   method,
		Password: password,
		Server:   server,
		Port:     port,
		Name:     name,
	}
	if node.Name == "" {
		node.Name = fmt.Sprintf("ss-%s:%d", node.Server, node.Port)
	}
	return node, nil
}

// parseHysteriaLink 解析 hysteria://, hysteria2:// 与 hy2:// 链接
func parseHysteriaLink(link string) (*ProxyNode, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, fmt.Errorf("invalid hysteria link: %w", err)
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return nil, fmt.Errorf("invalid hysteria link: %w", err)
	}
	server := u.Hostname()
	if server == "" {
		return nil, fmt.Errorf("invalid hysteria link: missing server")
	}

	params := u.Query()
	password := u.User.Username()
	if pass, ok := u.User.Password(); ok && pass != "" {
		password = password + ":" + pass
	}
	if password == "" {
		password = params.Get("auth")
	}

	node := &ProxyNode{
		Type:           "hysteria2",
		Server:         server,
		Port:           port,
		Password:       password,
		TLS:            true,
		Security:       "tls",
		SNI:            params.Get("sni"),
		Alpn:           splitALPN(params.Get("alpn")),
		SkipCertVerify: isTruthy(params.Get("insecure")),
		Name:           u.Fragment,
	}

	if obfs := params.Get("obfs"); obfs != "" {
		node.Params = map[string]string{"obfs": obfs}
		if obfsPass := params.Get("obfs-password"); obfsPass != "" {
			node.Params["obfs-password"] = obfsPass
		}
	}
	if strings.EqualFold(u.Scheme, "hysteria") {
		node.Type = "hysteria"
	}
	if node.Name == "" {
		node.Name = fmt.Sprintf("%s-%s:%d", node.Type, node.Server, node.Port)
	}
	return node, nil
}

// parseTUICLink 解析 tuic:// 链接
func parseTUICLink(link string) (*ProxyNode, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, fmt.Errorf("invalid tuic link: %w", err)
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return nil, fmt.Errorf("invalid tuic link: %w", err)
	}
	server := u.Hostname()
	if server == "" {
		return nil, fmt.Errorf("invalid tuic link: missing server")
	}

	params := u.Query()
	password, _ := u.User.Password()

	node := &ProxyNode{
		Type:           "tuic",
		UUID:           u.User.Username(),
		Password:       password,
		Server:         server,
		Port:           port,
		TLS:            true,
		Security:       "tls",
		SNI:            params.Get("sni"),
		Alpn:           splitALPN(params.Get("alpn")),
		SkipCertVerify: isTruthy(params.Get("allow_insecure")) || isTruthy(params.Get("insecure")),
		Name:           u.Fragment,
	}

	extra := map[string]string{}
	if cc := params.Get("congestion_control"); cc != "" {
		extra["congestion-control"] = cc
	}
	if udp := params.Get("udp_relay_mode"); udp != "" {
		extra["udp-relay-mode"] = udp
	}
	if len(extra) > 0 {
		node.Params = extra
	}
	if node.Name == "" {
		node.Name = fmt.Sprintf("tuic-%s:%d", node.Server, node.Port)
	}
	return node, nil
}

// parseAnyTLSLink 解析 anytls:// 链接
func parseAnyTLSLink(link string) (*ProxyNode, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, fmt.Errorf("invalid anytls link: %w", err)
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return nil, fmt.Errorf("invalid anytls link: %w", err)
	}
	server := u.Hostname()
	if server == "" {
		return nil, fmt.Errorf("invalid anytls link: missing server")
	}

	params := u.Query()
	node := &ProxyNode{
		Type:           "anytls",
		Password:       u.User.Username(),
		Server:         server,
		Port:           port,
		TLS:            true,
		Security:       "tls",
		SNI:            params.Get("sni"),
		Alpn:           splitALPN(params.Get("alpn")),
		Fingerprint:    params.Get("fp"),
		SkipCertVerify: isTruthy(params.Get("insecure")) || isTruthy(params.Get("allowInsecure")),
		Name:           u.Fragment,
	}
	if node.Name == "" {
		node.Name = fmt.Sprintf("anytls-%s:%d", node.Server, node.Port)
	}
	return node, nil
}

// ParseSubscription 解析订阅链接
func ParseSubscription(subURL string) (*Subscription, error) {
	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	resp, err := client.Get(subURL)
	if err != nil {
		return nil, fmt.Errorf("fetch subscription: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("subscription returned status %d", resp.StatusCode)
	}

	buf, err := io.ReadAll(io.LimitReader(resp.Body, maxSubscriptionSize))
	if err != nil {
		return nil, fmt.Errorf("read subscription: %w", err)
	}

	// Support base64-encoded (standard / URL-safe / unpadded) or plain-text link lists.
	raw := string(buf)
	if !strings.Contains(raw, "://") {
		if decoded, decErr := decodeBase64Flex(raw); decErr == nil {
			raw = string(decoded)
		}
	}

	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	sub := &Subscription{
		Proxies: make([]ProxyNode, 0),
	}

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		protocol := DetectProtocol(line)
		if protocol != "unknown" && protocol != "subscription" && protocol != "json-config" && protocol != "yaml-config" {
			node, err := ParseProxyLink(line)
			if err == nil {
				sub.Proxies = append(sub.Proxies, *node)
			}
		}
	}

	sub.Count = len(sub.Proxies)
	return sub, nil
}

// FormatProxyLink 生成代理链接
func FormatProxyLink(node *ProxyNode) (string, error) {
	switch strings.ToLower(node.Type) {
	case "vmess":
		return formatVMessLink(node)
	case "vless":
		return formatVLessLink(node)
	case "trojan":
		return formatTrojanLink(node)
	case "shadowsocks", "ss":
		return formatSSLink(node)
	case "hysteria2", "hy2":
		return formatHysteria2Link(node)
	case "tuic":
		return formatTUICLink(node)
	case "anytls":
		return formatAnyTLSLink(node)
	default:
		return "", fmt.Errorf("unsupported protocol: %s", node.Type)
	}
}

func formatVMessLink(node *ProxyNode) (string, error) {
	config := map[string]any{
		"v":    "2",
		"ps":   node.Name,
		"add":  node.Server,
		"port": fmt.Sprintf("%d", node.Port),
		"id":   node.UUID,
		"aid":  "0",
		"net":  node.Network,
		"type": "none",
		"host": node.WSHost,
		"path": node.WSPATH,
		"tls":  "",
		"sni":  node.SNI,
	}
	if node.TLS {
		config["tls"] = "tls"
	}
	if node.Cipher != "" {
		config["scy"] = node.Cipher
	}
	if node.Fingerprint != "" {
		config["fp"] = node.Fingerprint
	}
	if len(node.Alpn) > 0 {
		config["alpn"] = strings.Join(node.Alpn, ",")
	}

	jsonBytes, err := json.Marshal(config)
	if err != nil {
		return "", err
	}
	return "vmess://" + base64.StdEncoding.EncodeToString(jsonBytes), nil
}

func formatVLessLink(node *ProxyNode) (string, error) {
	params := url.Values{}
	if node.Security != "" {
		params.Set("security", node.Security)
	} else if node.TLS {
		params.Set("security", "tls")
	}
	if node.Network != "" {
		params.Set("type", node.Network)
	}
	if node.SNI != "" {
		params.Set("sni", node.SNI)
	}
	if node.WSPATH != "" {
		params.Set("path", node.WSPATH)
	}
	if node.WSHost != "" {
		params.Set("host", node.WSHost)
	}
	if node.GRPCService != "" {
		params.Set("serviceName", node.GRPCService)
	}
	if node.Flow != "" {
		params.Set("flow", node.Flow)
	}
	if node.Fingerprint != "" {
		params.Set("fp", node.Fingerprint)
	}
	if node.PublicKey != "" {
		params.Set("pbk", node.PublicKey)
	}
	if node.ShortID != "" {
		params.Set("sid", node.ShortID)
	}
	if node.SpiderX != "" {
		params.Set("spx", node.SpiderX)
	}
	if len(node.Alpn) > 0 {
		params.Set("alpn", strings.Join(node.Alpn, ","))
	}

	u := url.URL{
		Scheme:   "vless",
		User:     url.User(node.UUID),
		Host:     formatHostPort(node.Server, node.Port),
		RawQuery: params.Encode(),
		Fragment: node.Name,
	}
	return u.String(), nil
}

func formatTrojanLink(node *ProxyNode) (string, error) {
	params := url.Values{}
	if node.Security != "" {
		params.Set("security", node.Security)
	} else {
		params.Set("security", "tls")
	}
	if node.SNI != "" {
		params.Set("sni", node.SNI)
	}
	if node.Network != "" {
		params.Set("type", node.Network)
	}
	if node.GRPCService != "" {
		params.Set("serviceName", node.GRPCService)
	}

	u := url.URL{
		Scheme:   "trojan",
		User:     url.User(node.Password),
		Host:     formatHostPort(node.Server, node.Port),
		RawQuery: params.Encode(),
		Fragment: node.Name,
	}
	return u.String(), nil
}

func formatSSLink(node *ProxyNode) (string, error) {
	encoded := base64.StdEncoding.EncodeToString(
		[]byte(fmt.Sprintf("%s:%s", node.Cipher, node.Password)),
	)
	u := url.URL{
		Scheme:   "ss",
		User:     url.User(encoded),
		Host:     formatHostPort(node.Server, node.Port),
		Fragment: node.Name,
	}
	return u.String(), nil
}

func formatHysteria2Link(node *ProxyNode) (string, error) {
	params := url.Values{}
	if node.SNI != "" {
		params.Set("sni", node.SNI)
	}
	if node.SkipCertVerify {
		params.Set("insecure", "1")
	}
	if len(node.Alpn) > 0 {
		params.Set("alpn", strings.Join(node.Alpn, ","))
	}
	u := url.URL{
		Scheme:   "hysteria2",
		User:     url.User(node.Password),
		Host:     formatHostPort(node.Server, node.Port),
		RawQuery: params.Encode(),
		Fragment: node.Name,
	}
	return u.String(), nil
}

func formatTUICLink(node *ProxyNode) (string, error) {
	params := url.Values{}
	if node.SNI != "" {
		params.Set("sni", node.SNI)
	}
	if node.SkipCertVerify {
		params.Set("allow_insecure", "1")
	}
	if len(node.Alpn) > 0 {
		params.Set("alpn", strings.Join(node.Alpn, ","))
	}
	u := url.URL{
		Scheme:   "tuic",
		User:     url.UserPassword(node.UUID, node.Password),
		Host:     formatHostPort(node.Server, node.Port),
		RawQuery: params.Encode(),
		Fragment: node.Name,
	}
	return u.String(), nil
}

func formatAnyTLSLink(node *ProxyNode) (string, error) {
	params := url.Values{}
	if node.SNI != "" {
		params.Set("sni", node.SNI)
	}
	if node.SkipCertVerify {
		params.Set("insecure", "1")
	}
	if node.Fingerprint != "" {
		params.Set("fp", node.Fingerprint)
	}
	u := url.URL{
		Scheme:   "anytls",
		User:     url.User(node.Password),
		Host:     formatHostPort(node.Server, node.Port),
		RawQuery: params.Encode(),
		Fragment: node.Name,
	}
	return u.String(), nil
}

func formatHostPort(host string, port int) string {
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return fmt.Sprintf("[%s]:%d", host, port)
	}
	return fmt.Sprintf("%s:%d", host, port)
}
