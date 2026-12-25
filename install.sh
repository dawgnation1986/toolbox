#!/bin/sh
set -eu

REPO="dawgnation1986/toolbox"
VERSION="${TOOLBOX_VERSION:-latest}"
PREFIX="${TOOLBOX_PREFIX:-/usr/local}"
BASE_URL="${TOOLBOX_BASE_URL:-https://github.com/${REPO}/releases/download}"

say() { printf '%s\n' "$*"; }
fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

command -v curl >/dev/null 2>&1 || fail "缺少 curl，请先安装 curl"
command -v tar >/dev/null 2>&1 || fail "缺少 tar，请先安装 tar"

if [ "$(id -u)" -ne 0 ] && [ -z "${TOOLBOX_PREFIX:-}" ]; then
  fail "请使用 root 权限运行：curl -fsSL https://raw.githubusercontent.com/${REPO}/main/install.sh | sudo bash"
fi

OS="$(uname -s)"
[ "$OS" = "Linux" ] || fail "目前仅支持 Linux（当前系统: $OS）"

MACHINE="$(uname -m)"
case "$MACHINE" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) fail "暂不支持当前架构: $MACHINE（支持 x86_64 / aarch64）" ;;
esac

if [ "$VERSION" = "latest" ]; then
  RELEASE_URL="$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/${REPO}/releases/latest")" \
    || fail "无法获取最新版本，请检查网络"
  VERSION="${RELEASE_URL##*/}"
  [ -n "$VERSION" ] || fail "无法解析最新版本号"
fi
case "$VERSION" in
  v*) ;;
  *) VERSION="v${VERSION}" ;;
esac
VER_NUM="${VERSION#v}"
TARBALL="toolbox_${VER_NUM}_linux_${ARCH}.tar.gz"
URL="${BASE_URL}/${VERSION}/${TARBALL}"

TMPDIR="$(mktemp -d)"
cleanup() { rm -rf "$TMPDIR"; }
trap cleanup EXIT INT TERM

say "正在下载 Miyuku Toolbox ${VERSION} (${ARCH})..."
curl -fsSL "$URL" -o "${TMPDIR}/${TARBALL}" || fail "下载失败: ${URL}"

if curl -fsSL "${BASE_URL}/${VERSION}/checksums.txt" -o "${TMPDIR}/checksums.txt" 2>/dev/null; then
  if command -v sha256sum >/dev/null 2>&1; then
    EXPECTED="$(grep " ${TARBALL}$" "${TMPDIR}/checksums.txt" | awk '{print $1}' | head -n 1 || true)"
    if [ -n "$EXPECTED" ]; then
      ACTUAL="$(sha256sum "${TMPDIR}/${TARBALL}" | awk '{print $1}')"
      [ "$EXPECTED" = "$ACTUAL" ] || fail "安装包 SHA-256 校验失败"
      say "SHA-256 校验通过"
    fi
  fi
fi

tar -xzf "${TMPDIR}/${TARBALL}" -C "$TMPDIR" || fail "解压安装包失败"
[ -f "${TMPDIR}/toolbox" ] || fail "安装包内缺少 toolbox 可执行文件"

mkdir -p "${PREFIX}/bin"
if command -v install >/dev/null 2>&1; then
  install -m 0755 "${TMPDIR}/toolbox" "${PREFIX}/bin/toolbox"
else
  cp "${TMPDIR}/toolbox" "${PREFIX}/bin/toolbox"
  chmod 0755 "${PREFIX}/bin/toolbox"
fi
ln -sf toolbox "${PREFIX}/bin/tb" 2>/dev/null || true

say ""
say "Miyuku Toolbox ${VERSION} 已安装到 ${PREFIX}/bin/toolbox"
"${PREFIX}/bin/toolbox" version || true
say ""
say "面板默认关闭，不会监听任何端口。"
if [ "$PREFIX" = "/usr/local" ]; then
  say "现在运行下面的命令打开终端菜单（也可以输入 sudo tb）："
  say "  sudo toolbox"
  say "在菜单中选择：15) Web 管理面板 → 1) 初始化并开启 Web 面板"
  say "推荐选 1) 一键默认配置开启（0.0.0.0:8848 · 随机密码 · 自动放行端口），再按提示放行云安全组。"
else
  say "运行 ${PREFIX}/bin/toolbox 打开终端菜单，选择 15) Web 管理面板 进行初始化。"
fi
