package node

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// SplitMode selects the routing strategy written into a generated config.
type SplitMode string

const (
	// SplitFull routes all traffic through the proxy group.
	SplitFull SplitMode = "full"
	// SplitChina routes domestic traffic direct and the rest via the proxy.
	SplitChina SplitMode = "china-split"
)

// Generator writes node sets into engine configuration files.
type Generator struct {
	EngineDir   string
	LogLevel    string
	Mode        SplitMode
	GroupName   string
	DefaultNode string // optional preferred node name for Xray default outbound
}

// NewGenerator builds a generator for an engine directory.
func NewGenerator(engineDir, logLevel string, mode SplitMode) *Generator {
	if mode == "" {
		mode = SplitFull
	}
	return &Generator{
		EngineDir: engineDir,
		LogLevel:  logLevel,
		Mode:      mode,
		GroupName: "ProxyMan",
	}
}

// ConfigPath returns the config file path the generator writes for Xray.
func (g *Generator) ConfigPath() string {
	return filepath.Join(g.EngineDir, "config.json")
}

// WriteXray renders nodes into a complete Xray config and returns its path.
func (g *Generator) WriteXray(nodes []*Node) (string, error) {
	path, content, err := g.RenderXray(nodes)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(content+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("write config: %w", err)
	}
	return path, nil
}

// WriteClash renders nodes into a Mihomo/Clash config and returns its path.
func (g *Generator) WriteClash(nodes []*Node) (string, error) {
	path, content, err := g.RenderClash(nodes)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", fmt.Errorf("write config: %w", err)
	}
	return path, nil
}

func xrayInbounds() []any {
	return []any{
		map[string]any{
			"tag":      "http-in",
			"port":     10809,
			"protocol": "http",
			"listen":   "127.0.0.1",
			"settings": map[string]any{"allowTransparent": false},
		},
		map[string]any{
			"tag":      "socks-in",
			"port":     10808,
			"protocol": "socks",
			"listen":   "127.0.0.1",
			"settings": map[string]any{"udp": true, "auth": "noauth"},
		},
	}
}

func uniqueTag(base string, used map[string]int) string {
	count := used[base]
	used[base] = count + 1
	if count == 0 {
		return base
	}
	return fmt.Sprintf("%s-%d", base, count+1)
}

func pickDefaultNodeIndex(nodes []*Node, preferred string) int {
	if preferred != "" {
		for i, n := range nodes {
			if n.Name == preferred {
				return i
			}
		}
	}
	bestIdx := 0
	bestDelay := 0
	for i, n := range nodes {
		if n.LastDelay > 0 && (bestDelay == 0 || n.LastDelay < bestDelay) {
			bestDelay = n.LastDelay
			bestIdx = i
		}
	}
	return bestIdx
}

// RenderXray returns the target path and generated Xray config JSON.
func (g *Generator) RenderXray(nodes []*Node) (string, string, error) {
	outbounds := make([]any, 0, len(nodes)+2)
	compatible := make([]*Node, 0, len(nodes))
	tags := make([]string, 0, len(nodes))
	usedTags := make(map[string]int)

	for _, n := range nodes {
		baseTag := fmt.Sprintf("proxy-%s", sanitise(n.Name))
		tag := uniqueTag(baseTag, usedTags)
		out, err := XrayOutboundWithTag(n, tag)
		if err != nil {
			continue
		}
		compatible = append(compatible, n)
		tags = append(tags, tag)
		outbounds = append(outbounds, out)
	}

	if len(nodes) > 0 && len(compatible) == 0 {
		return "", "", fmt.Errorf("none of the %d stored node(s) use a protocol supported by Xray; use 'apply clash' instead", len(nodes))
	}

	// Put the selected/fastest outbound first so Xray uses it as the default proxy outbound.
	defaultTag := ""
	if len(compatible) > 0 {
		idx := pickDefaultNodeIndex(compatible, g.DefaultNode)
		defaultTag = tags[idx]
		if idx > 0 {
			outbounds[0], outbounds[idx] = outbounds[idx], outbounds[0]
		}
	}

	outbounds = append(outbounds,
		map[string]any{"tag": "direct", "protocol": "freedom", "settings": map[string]any{}},
		map[string]any{"tag": "block", "protocol": "blackhole", "settings": map[string]any{}},
	)

	rules := []any{
		map[string]any{"type": "field", "ip": []string{"geoip:private"}, "outboundTag": "direct"},
	}
	if g.Mode == SplitChina {
		rules = append(rules,
			map[string]any{"type": "field", "ip": []string{"geoip:cn"}, "outboundTag": "direct"},
			map[string]any{"type": "field", "domain": []string{"geosite:cn"}, "outboundTag": "direct"},
		)
	}
	if defaultTag != "" {
		rules = append(rules, map[string]any{
			"type":        "field",
			"network":     "tcp,udp",
			"outboundTag": defaultTag,
		})
	}

	cfg := map[string]any{
		"log":       map[string]any{"loglevel": g.LogLevel},
		"inbounds":  xrayInbounds(),
		"outbounds": outbounds,
		"routing":   map[string]any{"domainStrategy": "IPIfNonMatch", "rules": rules},
	}
	path := filepath.Join(g.EngineDir, "config.json")
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", "", fmt.Errorf("marshal config: %w", err)
	}
	return path, string(data), nil
}

// RenderClash returns the target path and generated Clash/Mihomo config YAML.
func (g *Generator) RenderClash(nodes []*Node) (string, string, error) {
	proxies := make([]any, 0, len(nodes))
	names := make([]string, 0, len(nodes))
	usedNames := make(map[string]int)
	for _, n := range nodes {
		p := ClashProxy(n)
		name := uniqueTag(n.Name, usedNames)
		p["name"] = name
		proxies = append(proxies, p)
		names = append(names, name)
	}

	groups := make([]any, 0, 2)
	selectMembers := make([]string, 0, len(names)+2)

	if len(names) > 1 {
		autoProxies := append([]string(nil), names...)
		groups = append(groups, map[string]any{
			"type":      "url-test",
			"name":      "Auto",
			"proxies":   autoProxies,
			"url":       "https://www.gstatic.com/generate_204",
			"interval":  300,
			"tolerance": 50,
		})
		selectMembers = append(selectMembers, "Auto")
	}

	// If a preferred node is specified, place it first in the select list.
	if g.DefaultNode != "" {
		for _, name := range names {
			if name == g.DefaultNode {
				selectMembers = append(selectMembers, name)
				break
			}
		}
		for _, name := range names {
			if name != g.DefaultNode {
				selectMembers = append(selectMembers, name)
			}
		}
	} else {
		selectMembers = append(selectMembers, names...)
	}
	selectMembers = append(selectMembers, "DIRECT")

	groups = append(groups, map[string]any{
		"type":    "select",
		"name":    g.GroupName,
		"proxies": selectMembers,
	})

	rules := []any{
		"GEOIP,private,DIRECT,no-resolve",
	}
	if g.Mode == SplitChina {
		rules = append(rules,
			"GEOSITE,cn,DIRECT",
			"GEOIP,cn,DIRECT,no-resolve",
			"GEOSITE,category-ads-all,REJECT",
		)
	}
	rules = append(rules, "MATCH,"+g.GroupName)

	cfg := map[string]any{
		"mixed-port": 7890,
		"allow-lan":  false,
		"mode":       "rule",
		"log-level":  g.LogLevel,
		"dns": map[string]any{
			"enable":        true,
			"enhanced-mode": "fake-ip",
			"nameserver":    []string{"223.5.5.5", "119.29.29.29"},
			"fallback":      []string{"https://dns.google/dns-query"},
		},
		"proxies":      proxies,
		"proxy-groups": groups,
		"rules":        rules,
	}
	path := filepath.Join(g.EngineDir, "config.yaml")
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return "", "", fmt.Errorf("marshal config: %w", err)
	}
	var sb strings.Builder
	sb.WriteString("# Generated by ProxyMan — update via 'ProxyMan apply'\n")
	sb.Write(data)
	return path, sb.String(), nil
}
