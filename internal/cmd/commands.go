package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Geek0ne/ProxyMan/internal/config"
	"github.com/Geek0ne/ProxyMan/internal/engine"
	nstore "github.com/Geek0ne/ProxyMan/internal/node"
	"github.com/Geek0ne/ProxyMan/internal/parser"
	"github.com/spf13/cobra"
)

var (
	importStore bool
	proxyPort   int
)

// ==================== install ====================
var installCmd = &cobra.Command{
	Use:   "install [engine]",
	Short: "Install a proxy engine (v2ray or clash)",
	Long: `Install a proxy engine. Supported engines:
  - v2ray/xray: Xray-core with full protocol support
  - clash/mihomo: Mihomo (Clash Meta) with rule-based routing`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		canonical, err := engine.NormalizeEngine(args[0])
		if err != nil {
			return err
		}
		if dryRun {
			fmt.Printf("[DRY RUN] would install %s\n", canonical)
			return nil
		}
		fmt.Printf("Installing %s...\n", canonical)
		cfg := config.LoadConfig()
		em := engine.NewManager(cfg)
		if err := em.Install(canonical); err != nil {
			return fmt.Errorf("install failed: %w", err)
		}
		fmt.Printf("✓ %s installed successfully\n", canonical)
		return nil
	},
}

// ==================== uninstall ====================
var uninstallCmd = &cobra.Command{
	Use:   "uninstall [engine]",
	Short: "Uninstall a proxy engine",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		canonical, err := engine.NormalizeEngine(args[0])
		if err != nil {
			return err
		}
		if dryRun {
			fmt.Printf("[DRY RUN] would uninstall %s\n", canonical)
			return nil
		}
		fmt.Printf("Uninstalling %s...\n", canonical)
		cfg := config.LoadConfig()
		em := engine.NewManager(cfg)
		if err := em.Uninstall(canonical); err != nil {
			return fmt.Errorf("uninstall failed: %w", err)
		}
		fmt.Printf("✓ %s uninstalled successfully\n", canonical)
		return nil
	},
}

// ==================== start ====================
var startCmd = &cobra.Command{
	Use:   "start [engine] [config-file]",
	Short: "Start a proxy engine with a configuration file",
	Args:  cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		canonical, err := engine.NormalizeEngine(args[0])
		if err != nil {
			return err
		}
		cfg := config.LoadConfig()
		em := engine.NewManager(cfg)
		cfgPath := ""
		if len(args) >= 2 {
			cfgPath = args[1]
		} else {
			cfgPath = em.GetConfigPath(canonical)
		}
		if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
			return fmt.Errorf("config file not found: %s", cfgPath)
		}
		if dryRun {
			fmt.Printf("[DRY RUN] would start %s with %s\n", canonical, cfgPath)
			return nil
		}
		fmt.Printf("Starting %s with %s...\n", canonical, filepath.Base(cfgPath))
		if err := em.Start(canonical, cfgPath); err != nil {
			return fmt.Errorf("start failed: %w", err)
		}
		fmt.Printf("✓ %s started successfully\n", canonical)
		return nil
	},
}

// ==================== stop ====================
var stopCmd = &cobra.Command{
	Use:   "stop [engine]",
	Short: "Stop a running proxy engine",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		canonical, err := engine.NormalizeEngine(args[0])
		if err != nil {
			return err
		}
		if dryRun {
			fmt.Printf("[DRY RUN] would stop %s\n", canonical)
			return nil
		}
		fmt.Printf("Stopping %s...\n", canonical)
		cfg := config.LoadConfig()
		em := engine.NewManager(cfg)
		if err := em.Stop(canonical); err != nil {
			return fmt.Errorf("stop failed: %w", err)
		}
		return nil
	},
}

// ==================== status ====================
var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show status of all proxy engines",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := config.LoadConfig()
		em := engine.NewManager(cfg)
		statuses, err := em.Status()
		if err != nil {
			return fmt.Errorf("status failed: %w", err)
		}
		fmt.Println("Proxy Engine Status:")
		fmt.Println("====================")
		for _, s := range statuses {
			extra := ""
			if s.Version != "" {
				extra += "  " + s.Version
			}
			if s.PID > 0 {
				extra += fmt.Sprintf("  (PID %d)", s.PID)
			}
			fmt.Printf("  %-10s  %-14s%s\n", s.Engine, s.State, extra)
		}
		return nil
	},
}

// ==================== config ====================
var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage ProxyMan configuration",
}

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show current configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := config.LoadConfig()
		fmt.Println("Current Configuration:")
		fmt.Println("=====================")
		fmt.Printf("  Work Dir:     %s\n", cfg.WorkDir)
		fmt.Printf("  Log Level:    %s\n", cfg.LogLevel)
		fmt.Printf("  IPv6:         %v\n", cfg.IPv6)
		fmt.Printf("  System Proxy: %v\n", cfg.SystemProxy)
		if cfg.V2RayURL != "" {
			fmt.Printf("  V2Ray URL:    %s\n", cfg.V2RayURL)
		}
		if cfg.ClashURL != "" {
			fmt.Printf("  Clash URL:    %s\n", cfg.ClashURL)
		}
		return nil
	},
}

var configSetCmd = &cobra.Command{
	Use:   "set [key] [value]",
	Short: "Set a configuration value",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := strings.ToLower(args[0])
		value := args[1]
		cfg := config.LoadConfig()
		switch key {
		case "workdir":
			cfg.WorkDir = value
		case "loglevel":
			switch strings.ToLower(value) {
			case "debug", "info", "warning", "warn", "error", "none":
				cfg.LogLevel = strings.ToLower(value)
			default:
				return fmt.Errorf("invalid loglevel: %s (use debug|info|warning|error|none)", value)
			}
		case "ipv6":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("invalid boolean for ipv6: %s", value)
			}
			cfg.IPv6 = b
		case "systemproxy":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("invalid boolean for systemproxy: %s", value)
			}
			cfg.SystemProxy = b
		case "v2ray_url":
			cfg.V2RayURL = value
		case "clash_url":
			cfg.ClashURL = value
		default:
			return fmt.Errorf("unknown config key: %s", key)
		}
		if dryRun {
			fmt.Printf("[DRY RUN] would set %s = %s\n", key, value)
			return nil
		}
		if err := config.SaveConfig(cfg); err != nil {
			return fmt.Errorf("save failed: %w", err)
		}
		fmt.Printf("✓ Set %s = %s\n", key, value)
		return nil
	},
}

var configEditCmd = &cobra.Command{
	Use:   "edit [engine]",
	Short: "Open config file in editor",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		canonical, err := engine.NormalizeEngine(args[0])
		if err != nil {
			return err
		}
		cfg := config.LoadConfig()
		em := engine.NewManager(cfg)
		configPath := em.GetConfigPath(canonical)
		if _, err := os.Stat(configPath); os.IsNotExist(err) {
			return fmt.Errorf("no config found for %s. Run 'ProxyMan install %s' first", canonical, canonical)
		}
		editor := os.Getenv("EDITOR")
		if editor == "" {
			editor = "vi"
		}
		fmt.Printf("Editing %s config: %s\n", canonical, configPath)
		c := exec.Command(editor, configPath)
		c.Stdin = os.Stdin
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		return c.Run()
	},
}

// ==================== test ====================
var testCmd = &cobra.Command{
	Use:   "test [engine] [config-file]",
	Short: "Validate engine configuration with the installed core",
	Args:  cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		canonical, err := engine.NormalizeEngine(args[0])
		if err != nil {
			return err
		}
		cfg := config.LoadConfig()
		em := engine.NewManager(cfg)
		configPath := ""
		if len(args) >= 2 {
			configPath = args[1]
		} else {
			configPath = em.GetConfigPath(canonical)
		}
		if _, err := os.Stat(configPath); os.IsNotExist(err) {
			return fmt.Errorf("no config found for %s: %s", canonical, configPath)
		}

		fmt.Printf("Testing %s configuration...\n", canonical)
		fmt.Printf("Config: %s\n", configPath)
		if err := em.TestConfig(canonical, configPath); err != nil {
			return err
		}
		fmt.Println("✓ Configuration is valid and ready to start")
		return nil
	},
}

// ==================== split ====================
var splitCmd = &cobra.Command{
	Use:   "split [engine] [mode]",
	Short: "Configure traffic splitting (auto-split domestic/international)",
	Long: `Configure automatic traffic splitting:
  - full: All traffic goes through proxy
  - china-split: Domestic traffic direct, international through proxy

When stored nodes exist, ProxyMan regenerates the config using those nodes
instead of overwriting with placeholder templates.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		canonical, err := engine.NormalizeEngine(args[0])
		if err != nil {
			return err
		}
		mode := args[1]
		if mode != "full" && mode != "china-split" {
			return fmt.Errorf("invalid mode: %s (use 'full' or 'china-split')", mode)
		}

		cfg := config.LoadConfig()
		engineDir := filepath.Join(cfg.WorkDir, "engines", canonical)
		if _, err := os.Stat(engineDir); os.IsNotExist(err) {
			return fmt.Errorf("%s is not installed", canonical)
		}

		store := nstore.NewStore(cfg.WorkDir)
		warnStoreLoadError(store)
		nodes := store.List()

		var configPath string
		if len(nodes) > 0 {
			gen := nstore.NewGenerator(engineDir, cfg.LogLevel, nstore.SplitMode(mode))
			if dryRun {
				var content string
				if canonical == "v2ray" {
					configPath, content, err = gen.RenderXray(nodes)
				} else {
					configPath, content, err = gen.RenderClash(nodes)
				}
				if err != nil {
					return fmt.Errorf("render config: %w", err)
				}
				fmt.Printf("[DRY RUN] would update %s (mode: %s, nodes: %d)\n\n%s\n", configPath, mode, len(nodes), content)
				return nil
			}
			if canonical == "v2ray" {
				configPath, err = gen.WriteXray(nodes)
			} else {
				configPath, err = gen.WriteClash(nodes)
			}
		} else {
			if dryRun {
				fmt.Printf("[DRY RUN] would write template config for %s (mode: %s)\n", canonical, mode)
				return nil
			}
			fmt.Println("  (no stored nodes found — writing template config)")
			switch canonical {
			case "v2ray":
				configPath, err = engine.WriteXrayConfig(engineDir, cfg.LogLevel, "vmess", nil)
			case "clash":
				configPath, err = engine.WriteMihomoConfig(engineDir, cfg.LogLevel, mode)
			}
		}
		if err != nil {
			return fmt.Errorf("generate config: %w", err)
		}

		fmt.Printf("✓ Config updated: %s\n", configPath)
		fmt.Printf("✓ Mode: %s\n", mode)
		if mode == "china-split" {
			fmt.Println("  - Domestic traffic: DIRECT")
			fmt.Println("  - International traffic: PROXY")
		} else {
			fmt.Println("  - All traffic: PROXY")
		}
		return nil
	},
}

// ==================== import ====================
var importCmd = &cobra.Command{
	Use:   "import [link|subscription-url]",
	Short: "Import proxy configuration from link or subscription URL",
	Long: `Import proxy configuration from various sources:
  - vmess:// links
  - vless:// links (including Reality and gRPC)
  - trojan:// links
  - ss:// links (SIP002 and legacy)
  - hysteria:// / hysteria2:// / hy2:// links
  - tuic:// links
  - anytls:// links
  - Subscription URLs (base64 or plain-text link lists)

Examples:
  ProxyMan import "vmess://eyJ2IjoiMiIs..." --store
  ProxyMan import "vless://uuid@server:port?security=tls#name" --store
  ProxyMan import "https://example.com/sub?token=xxx" --store`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		input := args[0]
		protocol := parser.DetectProtocol(input)

		switch protocol {
		case "subscription":
			fmt.Println("检测到订阅链接，正在解析...")
			sub, err := parser.ParseSubscription(input)
			if err != nil {
				return fmt.Errorf("解析订阅失败: %w", err)
			}
			fmt.Printf("✓ 解析成功，共 %d 个节点\n", sub.Count)
			for i, p := range sub.Proxies {
				fmt.Printf("  %d. [%s] %s → %s:%d\n", i+1, p.Type, p.Name, p.Server, p.Port)
			}

			if importStore {
				cfg := config.LoadConfig()
				store := nstore.NewStore(cfg.WorkDir)
				warnStoreLoadError(store)
				added := 0
				for i := range sub.Proxies {
					if store.Add(nstore.FromProxyNode(&sub.Proxies[i], "subscription")) {
						added++
					}
				}
				if dryRun {
					fmt.Printf("\n[DRY RUN] would store %d new node(s) in %s\n", added, store.Path())
					return nil
				}
				if err := store.Save(); err != nil {
					return fmt.Errorf("保存节点失败: %w", err)
				}
				fmt.Printf("\n✓ 已保存 %d 个新节点（累计 %d）→ %s\n",
					added, len(store.List()), store.Path())
				fmt.Println("  下一步: ProxyMan list   然后   ProxyMan apply <engine>")
			}

		case "vmess", "vless", "trojan", "shadowsocks", "hysteria", "tuic", "anytls":
			fmt.Printf("检测到 %s 协议链接\n", protocol)
			p, err := parser.ParseProxyLink(input)
			if err != nil {
				return fmt.Errorf("解析链接失败: %w", err)
			}
			fmt.Printf("✓ 解析成功\n")
			fmt.Printf("  名称:   %s\n", p.Name)
			fmt.Printf("  类型:   %s\n", p.Type)
			fmt.Printf("  服务器: %s:%d\n", p.Server, p.Port)
			if p.UUID != "" {
				fmt.Printf("  UUID:   %s\n", p.UUID)
			}
			if p.SNI != "" {
				fmt.Printf("  SNI:    %s\n", p.SNI)
			}

			if importStore {
				cfg := config.LoadConfig()
				store := nstore.NewStore(cfg.WorkDir)
				warnStoreLoadError(store)
				isNew := store.Add(nstore.FromProxyNode(p, protocol))
				if dryRun {
					fmt.Printf("\n[DRY RUN] would store node %q into %s\n", p.Name, store.Path())
					return nil
				}
				if err := store.Save(); err != nil {
					return fmt.Errorf("保存节点失败: %w", err)
				}
				if isNew {
					fmt.Printf("\n✓ 节点已保存: %s\n", p.Name)
				} else {
					fmt.Printf("\n✓ 节点已更新: %s\n", p.Name)
				}
				fmt.Printf("  存储位置: %s\n", store.Path())
				fmt.Println("  下一步: ProxyMan list   然后   ProxyMan apply <engine>")
			}

		default:
			return fmt.Errorf("无法识别的输入格式: %s\n支持: vmess://, vless://, trojan://, ss://, hysteria2://, hy2://, tuic://, anytls://, 订阅链接", input)
		}
		return nil
	},
}

// ==================== system-proxy ====================
var systemProxyCmd = &cobra.Command{
	Use:   "system-proxy [enable|disable|status]",
	Short: "Manage system-wide proxy settings",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		action := args[0]
		cfg := config.LoadConfig()
		sp := config.NewSystemProxy(cfg)
		switch action {
		case "enable":
			port := proxyPort
			if port == 0 {
				port = sp.DetectPort()
			}
			if dryRun {
				fmt.Printf("[DRY RUN] would enable system proxy on http://127.0.0.1:%d (%s)\n", port, sp.EnvFile())
				return nil
			}
			if err := sp.EnableWithPort(port); err != nil {
				return fmt.Errorf("enable failed: %w", err)
			}
			fmt.Printf("✓ System proxy enabled (http://127.0.0.1:%d)\n", port)
			fmt.Printf("  Load in current shell: source %s\n", sp.EnvFile())
		case "disable":
			if dryRun {
				fmt.Printf("[DRY RUN] would disable system proxy (%s)\n", sp.EnvFile())
				return nil
			}
			if err := sp.Disable(); err != nil {
				return fmt.Errorf("disable failed: %w", err)
			}
			fmt.Println("✓ System proxy disabled")
		case "status":
			enabled, err := sp.Status()
			if err != nil {
				return fmt.Errorf("status failed: %w", err)
			}
			if enabled {
				fmt.Println("System proxy: ENABLED")
				fmt.Printf("  Env file: %s\n", sp.EnvFile())
			} else {
				fmt.Println("System proxy: DISABLED")
			}
		default:
			return fmt.Errorf("unknown action: %s (use enable|disable|status)", action)
		}
		return nil
	},
}

func init() {
	importCmd.Flags().BoolVar(&importStore, "store", false, "persist parsed nodes to the local store")
	systemProxyCmd.Flags().IntVar(&proxyPort, "port", 0, "local HTTP proxy port (0 = auto-detect active engine)")

	configCmd.AddCommand(configShowCmd)
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configEditCmd)
	rootCmd.AddCommand(installCmd)
	rootCmd.AddCommand(uninstallCmd)
	rootCmd.AddCommand(startCmd)
	rootCmd.AddCommand(stopCmd)
	rootCmd.AddCommand(statusCmd)
	rootCmd.AddCommand(configCmd)
	rootCmd.AddCommand(systemProxyCmd)
	rootCmd.AddCommand(testCmd)
	rootCmd.AddCommand(splitCmd)
	rootCmd.AddCommand(importCmd)
}
