#!/bin/bash
# ProxyMan 安装脚本 (Linux amd64 / arm64)

set -euo pipefail

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

VERSION="${VERSION:-1.2.0}"
REPO="Geek0ne/ProxyMan"
INSTALL_DIR="/usr/local/bin"
CONFIG_DIR="$HOME/.config/ProxyMan"
TMP_DIR=""

info()    { echo -e "${BLUE}[INFO]${NC} $1"; }
success() { echo -e "${GREEN}[OK]${NC} $1"; }
warn()    { echo -e "${YELLOW}[WARN]${NC} $1"; }
error()   { echo -e "${RED}[ERROR]${NC} $1"; exit 1; }

cleanup() {
    if [ -n "$TMP_DIR" ] && [ -d "$TMP_DIR" ]; then
        rm -rf "$TMP_DIR"
    fi
}
trap cleanup EXIT

detect_arch() {
    local machine
    machine="$(uname -m)"
    case "$machine" in
        x86_64|amd64) echo "amd64" ;;
        aarch64|arm64) echo "arm64" ;;
        *) error "暂不支持的架构: $machine（支持 amd64 / arm64）" ;;
    esac
}

check_system() {
    info "检查系统环境..."
    if [ "$(uname -s)" != "Linux" ]; then
        error "仅支持 Linux 系统"
    fi
    ARCH="$(detect_arch)"
    ARCHIVE="ProxyMan-${VERSION}-linux-${ARCH}.tar.gz"
    BIN_NAME="ProxyMan-linux-${ARCH}"

    for tool in curl tar; do
        if ! command -v "$tool" >/dev/null 2>&1; then
            error "缺少依赖工具: $tool，请先安装"
        fi
    done
    success "系统检查通过 (linux/${ARCH})"
}

download_binary() {
    TMP_DIR="$(mktemp -d)"
    info "下载 ProxyMan v${VERSION} (${ARCH})..."

    local base="https://github.com/${REPO}/releases/download/v${VERSION}/${ARCHIVE}"
    local urls=(
        "https://ghfast.top/${base}"
        "https://ghproxy.net/${base}"
        "$base"
    )

    local downloaded=false
    for url in "${urls[@]}"; do
        info "尝试下载: $url"
        if curl -fsSL --connect-timeout 15 "$url" -o "${TMP_DIR}/${ARCHIVE}"; then
            downloaded=true
            break
        fi
    done

    if [ "$downloaded" = false ]; then
        error "下载失败，请检查网络连接或手动从 GitHub Releases 下载"
    fi
    success "下载完成"
}

verify_checksum() {
    local base="https://github.com/${REPO}/releases/download/v${VERSION}/checksums.txt"
    local sum_file="${TMP_DIR}/checksums.txt"
    if ! command -v sha256sum >/dev/null 2>&1; then
        warn "未找到 sha256sum，跳过校验"
        return
    fi
    for url in "https://ghfast.top/${base}" "$base"; do
        if curl -fsSL --connect-timeout 10 "$url" -o "$sum_file"; then
            local expected
            expected="$(grep -E "[[:space:]]\*?${ARCHIVE}$" "$sum_file" | awk '{print $1}' | head -n1)"
            if [ -n "$expected" ]; then
                local actual
                actual="$(sha256sum "${TMP_DIR}/${ARCHIVE}" | awk '{print $1}')"
                if [ "$expected" != "$actual" ]; then
                    error "SHA256 校验失败: 期望 $expected，实际 $actual"
                fi
                success "SHA256 校验通过"
                return
            fi
        fi
    done
    warn "未获取到校验文件，跳过校验"
}

install_binary() {
    info "解压并安装到 ${INSTALL_DIR}/ProxyMan..."
    tar -xzf "${TMP_DIR}/${ARCHIVE}" -C "$TMP_DIR"

    if [ ! -f "${TMP_DIR}/${BIN_NAME}" ]; then
        error "压缩包内未找到可执行文件: ${BIN_NAME}"
    fi

    if [ -w "$INSTALL_DIR" ]; then
        install -m 0755 "${TMP_DIR}/${BIN_NAME}" "${INSTALL_DIR}/ProxyMan"
    else
        sudo install -m 0755 "${TMP_DIR}/${BIN_NAME}" "${INSTALL_DIR}/ProxyMan"
    fi
    success "安装完成"
}

setup_config() {
    mkdir -p "$CONFIG_DIR/engines/v2ray" "$CONFIG_DIR/engines/clash"
    success "配置目录已就绪: $CONFIG_DIR"
}

verify_installation() {
    if command -v ProxyMan >/dev/null 2>&1; then
        success "ProxyMan 已安装: $(ProxyMan --version)"
    else
        warn "请确认 ${INSTALL_DIR} 已加入 PATH"
    fi
}

main() {
    check_system
    download_binary
    verify_checksum
    install_binary
    setup_config
    verify_installation
    echo ""
    echo "常用命令:"
    echo "  ProxyMan install clash"
    echo "  ProxyMan import \"<节点或订阅链接>\" --store"
    echo "  ProxyMan probe"
    echo "  ProxyMan apply clash china-split"
    echo "  ProxyMan start clash"
    echo "  ProxyMan status"
}

main "$@"
