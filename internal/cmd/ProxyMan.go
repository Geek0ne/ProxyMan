package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	cfgFile   string
	version   = "1.2.0"
	buildTime = "dev"
)

// rootCmd is the base command.
var rootCmd = &cobra.Command{
	Use:   "ProxyMan",
	Short: "A unified proxy CLI for Linux — Xray & Mihomo",
	Long: `ProxyMan is a unified proxy CLI that manages Xray-core (V2Ray) and
Mihomo (Clash Meta) on Linux.

Supports: Xray   (vmess, vless, vless-reality, vless-grpc, trojan, trojan-grpc, ss, ss2022, socks, http)
          Mihomo (vmess, vless, trojan, ss, http, https, socks5, tuic, hysteria, hysteria2, anytls)`,
	Version: version,
}

// Execute runs the root command.
func Execute() error {
	rootCmd.Version = version
	return rootCmd.Execute()
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.SetVersionTemplate("{{.Version}}\n")

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.config/ProxyMan/.ProxyMan.yaml)")
	rootCmd.PersistentFlags().BoolP("verbose", "v", false, "verbose output")
	_ = viper.BindPFlag("verbose", rootCmd.PersistentFlags().Lookup("verbose"))
}

// initConfig reads in config file and ENV variables.
func initConfig() {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		home, err := os.UserHomeDir()
		cobra.CheckErr(err)

		viper.AddConfigPath(filepath.Join(home, ".config", "ProxyMan"))
		viper.AddConfigPath(home)
		viper.SetConfigType("yaml")
		viper.SetConfigName(".ProxyMan")
	}

	viper.SetEnvPrefix("PROXYMAN")
	_ = viper.BindEnv("workdir", "PROXYMAN_WORKDIR")
	_ = viper.BindEnv("loglevel", "PROXYMAN_LOGLEVEL")
	_ = viper.BindEnv("ipv6", "PROXYMAN_IPV6")
	_ = viper.BindEnv("systemproxy", "PROXYMAN_SYSTEMPROXY")
	_ = viper.BindEnv("v2ray_url", "PROXYMAN_V2RAY_URL")
	_ = viper.BindEnv("clash_url", "PROXYMAN_CLASH_URL")

	if err := viper.ReadInConfig(); err == nil {
		if viper.GetBool("verbose") {
			fmt.Fprintln(os.Stderr, "Using config file:", viper.ConfigFileUsed())
		}
	}
}
