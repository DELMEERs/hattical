#!/usr/bin/env sh
# hattical smart Linux installer / updater / uninstaller
# Automatically detects Linux distro, CPU architecture (amd64, arm64, armv7,
# 386, riscv64, ppc64le, s390x), libc (glibc / musl), and WebKitGTK ABI (4.1 / 4.0)
# to download and verify the exact matching binary or native package.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --cli
#   curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --pkg
#   curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --uninstall

set -eu

REPO="${HATTICAL_REPO:-DELMEERs/hattical}"
VERSION="${HATTICAL_VERSION:-}"
MODE=""
MODE_EXPLICIT=0
ACTION=""
INSTALL_FORMAT="tarball"   # tarball (default) | deb | rpm | pkg (auto deb/rpm)
WEBKIT_OVERRIDE=""         # "" (auto) | 4.1 | 4.0
UNINSTALL_SCOPE=""
BIN_DIR="${HATTICAL_INSTALL_DIR:-}"
BIN_DIR_EXPLICIT=0
[ -n "$BIN_DIR" ] && BIN_DIR_EXPLICIT=1
SYSTEM_INSTALL=0
NO_DESKTOP=0
ASSUME_YES=0
PURGE=0

# Detected platform & installation state
ARCH=""
DEB_ARCH=""
RPM_ARCH=""
DISTRO_ID="linux"
DISTRO_LIKE=""
DISTRO_NAME="Linux"
DISTRO_VERSION=""
PKG_FAMILY=""
LIBC="unknown"
GLIBC_MAJOR=0
GLIBC_MINOR=0
HAS_GTK3=0
HAS_WEBKIT41=0
HAS_WEBKIT40=0
WEBKIT_VARIANT="webkit41"
GUI_SUPPORTED=0
GUI_UNSUPPORTED_REASON=""

HAS_CLI=0
HAS_GUI=0
HAS_DESKTOP=0
HAS_SYS_PKG=""
IS_INSTALLED=0
INSTALLED_VERSION=""
INSTALLED_MODE=""

# Colors (only when stdout is a TTY and NO_COLOR is unset)
if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
  C_RESET=$(printf '\033[0m')
  C_BOLD=$(printf '\033[1m')
  C_DIM=$(printf '\033[2m')
  C_CYAN=$(printf '\033[36m')
  C_GREEN=$(printf '\033[32m')
  C_YELLOW=$(printf '\033[33m')
  C_RED=$(printf '\033[31m')
else
  C_RESET=""
  C_BOLD=""
  C_DIM=""
  C_CYAN=""
  C_GREEN=""
  C_YELLOW=""
  C_RED=""
fi

info()  { printf '%s==>%s %s\n' "$C_CYAN$C_BOLD" "$C_RESET" "$1"; }
ok()    { printf '%s[ok]%s %s\n' "$C_GREEN$C_BOLD" "$C_RESET" "$1"; }
warn()  { printf '%s[warn]%s %s\n' "$C_YELLOW$C_BOLD" "$C_RESET" "$1" >&2; }
err()   { printf '%s[error]%s %s\n' "$C_RED$C_BOLD" "$C_RESET" "$1" >&2; }
die()   { err "$1"; exit 1; }

usage() {
  cat <<'EOF'
hattical Linux installer, updater, and uninstaller

Automatically detects your Linux distribution, CPU architecture (amd64, arm64,
armv7, 386, riscv64, ppc64le, s390x), libc (glibc / musl), and WebKitGTK runtime
(4.1 vs 4.0) to fetch and SHA-256 verify the exact matching release artifact.

Usage:
  install.sh [OPTIONS]

Options:
  --full              Install/update both GUI desktop app (hattical) and CLI (hat)
  --cli               Install/update zero-dependency static CLI only (hat)
  --gui               Install/update GUI desktop app only (hattical)
  --mode MODE         Set install mode: full, cli, or gui
  --pkg               Install native distro package (.deb or .rpm) via package manager
  --deb               Download and install the matching Debian/Ubuntu .deb package
  --rpm               Download and install the matching Fedora/RHEL/openSUSE .rpm package
  --webkit VER        Force WebKitGTK ABI variant for GUI: 4.1 or 4.0 (default: auto)
  --update            Update currently installed components (or install default if none)
  --version TAG       Install a specific release tag (e.g. v2.0.0)
  --bin-dir DIR       Install binaries into DIR (default: ~/.local/bin)
  --system            Install/manage system-wide in /usr/local/bin (uses sudo if needed)
  --no-desktop        Do not create a .desktop application menu entry
  --uninstall [SCOPE] Uninstall hattical. Optional SCOPE:
                        program (default: binaries/packages + desktop entry, keeps DB)
                        purge   (everything including local DB, config, and cache)
                        cli     (hat binary only)
                        gui     (hattical binary + desktop entry only)
  --purge             Shorthand for --uninstall=purge (complete removal with data)
  -y, --yes           Non-interactive mode (accept defaults / skip confirmations)
  -h, --help          Show this help message

Environment variables:
  HATTICAL_REPO         GitHub repository (default: DELMEERs/hattical)
  HATTICAL_VERSION      Release tag to install (default: latest)
  HATTICAL_INSTALL_DIR  Binary installation directory

Examples:
  curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh
  curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --cli
  curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --pkg
  curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --update
  curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --purge -y
EOF
}

parse_args() {
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --full)
        ACTION="install"
        MODE="full"
        MODE_EXPLICIT=1
        ;;
      --cli)
        ACTION="install"
        MODE="cli"
        MODE_EXPLICIT=1
        ;;
      --gui)
        ACTION="install"
        MODE="gui"
        MODE_EXPLICIT=1
        ;;
      --mode)
        [ "$#" -ge 2 ] || die "Missing value for --mode"
        ACTION="install"
        MODE="$2"
        MODE_EXPLICIT=1
        shift
        ;;
      --mode=*)
        ACTION="install"
        MODE="${1#--mode=}"
        MODE_EXPLICIT=1
        ;;
      --pkg|--native)
        INSTALL_FORMAT="pkg"
        ;;
      --deb)
        INSTALL_FORMAT="deb"
        ;;
      --rpm)
        INSTALL_FORMAT="rpm"
        ;;
      --tarball)
        INSTALL_FORMAT="tarball"
        ;;
      --webkit)
        [ "$#" -ge 2 ] || die "Missing value for --webkit (expected 4.1 or 4.0)"
        WEBKIT_OVERRIDE="$2"
        shift
        ;;
      --webkit=*)
        WEBKIT_OVERRIDE="${1#--webkit=}"
        ;;
      --update)
        ACTION="update"
        ;;
      --version)
        [ "$#" -ge 2 ] || die "Missing value for --version"
        VERSION="$2"
        shift
        ;;
      --version=*)
        VERSION="${1#--version=}"
        ;;
      --bin-dir|--prefix)
        [ "$#" -ge 2 ] || die "Missing value for $1"
        BIN_DIR="$2"
        BIN_DIR_EXPLICIT=1
        shift
        ;;
      --bin-dir=*)
        BIN_DIR="${1#--bin-dir=}"
        BIN_DIR_EXPLICIT=1
        ;;
      --prefix=*)
        BIN_DIR="${1#--prefix=}"
        BIN_DIR_EXPLICIT=1
        ;;
      --system)
        SYSTEM_INSTALL=1
        ;;
      --no-desktop)
        NO_DESKTOP=1
        ;;
      --uninstall)
        ACTION="uninstall"
        if [ "$#" -ge 2 ]; then
          case "$2" in
            program|all|purge|cli|gui)
              UNINSTALL_SCOPE="$2"
              shift
              ;;
          esac
        fi
        ;;
      --uninstall=*)
        ACTION="uninstall"
        UNINSTALL_SCOPE="${1#--uninstall=}"
        ;;
      --purge)
        ACTION="uninstall"
        PURGE=1
        UNINSTALL_SCOPE="purge"
        ;;
      -y|--yes)
        ASSUME_YES=1
        ;;
      -h|--help)
        usage
        exit 0
        ;;
      *)
        die "Unknown option: $1 (use --help for usage)"
        ;;
    esac
    shift
  done

  if [ -n "$MODE" ]; then
    case "$MODE" in
      full|cli|gui) ;;
      *) die "Invalid mode '$MODE'. Expected one of: full, cli, gui" ;;
    esac
  fi

  if [ -n "$WEBKIT_OVERRIDE" ]; then
    case "$WEBKIT_OVERRIDE" in
      4.1|webkit41) WEBKIT_OVERRIDE="webkit41" ;;
      4.0|webkit40) WEBKIT_OVERRIDE="webkit40" ;;
      *) die "Invalid --webkit value '$WEBKIT_OVERRIDE'. Expected 4.1 or 4.0" ;;
    esac
  fi

  if [ -n "$UNINSTALL_SCOPE" ]; then
    case "$UNINSTALL_SCOPE" in
      program|all) UNINSTALL_SCOPE="program" ;;
      purge)       PURGE=1 ;;
      cli|gui)     ;;
      *) die "Invalid uninstall scope '$UNINSTALL_SCOPE'. Expected one of: program, purge, cli, gui" ;;
    esac
  fi
}

detect_linux_env() {
  os=$(uname -s)
  raw_arch=$(uname -m)

  if [ "$os" != "Linux" ]; then
    die "This installer supports Linux only (detected: $os). Download builds at https://github.com/${REPO}/releases"
  fi

  case "$raw_arch" in
    x86_64|amd64)
      ARCH="amd64"; DEB_ARCH="amd64"; RPM_ARCH="x86_64"
      ;;
    aarch64|arm64|armv8*)
      ARCH="arm64"; DEB_ARCH="arm64"; RPM_ARCH="aarch64"
      ;;
    armv7*|armv6*|armhf)
      ARCH="armv7"; DEB_ARCH="armhf"; RPM_ARCH="armv7hl"
      ;;
    i386|i486|i586|i686|x86)
      ARCH="386"; DEB_ARCH="i386"; RPM_ARCH="i686"
      ;;
    riscv64)
      ARCH="riscv64"; DEB_ARCH="riscv64"; RPM_ARCH="riscv64"
      ;;
    ppc64le)
      ARCH="ppc64le"; DEB_ARCH="ppc64el"; RPM_ARCH="ppc64le"
      ;;
    s390x)
      ARCH="s390x"; DEB_ARCH="s390x"; RPM_ARCH="s390x"
      ;;
    *)
      die "Unsupported CPU architecture: $raw_arch. Supported: amd64, arm64, armv7, 386, riscv64, ppc64le, s390x."
      ;;
  esac

  # Parse /etc/os-release for distribution metadata
  os_release=""
  if [ -r /etc/os-release ]; then
    os_release="/etc/os-release"
  elif [ -r /usr/lib/os-release ]; then
    os_release="/usr/lib/os-release"
  fi
  if [ -n "$os_release" ]; then
    DISTRO_ID=$(awk -F= '$1=="ID" { gsub(/^"|"$/, "", $2); print tolower($2) }' "$os_release")
    DISTRO_LIKE=$(awk -F= '$1=="ID_LIKE" { gsub(/^"|"$/, "", $2); print tolower($2) }' "$os_release")
    DISTRO_NAME=$(awk -F= '$1=="PRETTY_NAME" { gsub(/^"|"$/, "", $2); print $2 }' "$os_release")
    DISTRO_VERSION=$(awk -F= '$1=="VERSION_ID" { gsub(/^"|"$/, "", $2); print $2 }' "$os_release")
    [ -z "$DISTRO_NAME" ] && DISTRO_NAME="${DISTRO_ID:-Linux}"
  fi

  case " ${DISTRO_ID} ${DISTRO_LIKE} " in
    *" debian "*|*" ubuntu "*|*" linuxmint "*|*" pop "*|*" kali "*)
      PKG_FAMILY="deb"
      ;;
    *" fedora "*|*" rhel "*|*" centos "*|*" rocky "*|*" almalinux "*|*" suse "*|*" opensuse "*)
      PKG_FAMILY="rpm"
      ;;
    *" arch "*|*" manjaro "*|*" cachyos "*|*" endeavouros "*)
      PKG_FAMILY="pacman"
      ;;
    *" alpine "*)
      PKG_FAMILY="apk"
      ;;
    *)
      if command -v dpkg >/dev/null 2>&1 && command -v apt-get >/dev/null 2>&1; then
        PKG_FAMILY="deb"
      elif command -v rpm >/dev/null 2>&1 && { command -v dnf >/dev/null 2>&1 || command -v zypper >/dev/null 2>&1 || command -v yum >/dev/null 2>&1; }; then
        PKG_FAMILY="rpm"
      fi
      ;;
  esac

  # Detect libc (glibc vs musl) and glibc version
  if ls /lib/ld-musl-*.so* >/dev/null 2>&1; then
    LIBC="musl"
  fi
  if command -v getconf >/dev/null 2>&1; then
    gver=$(getconf GNU_LIBC_VERSION 2>/dev/null || true)
    case "$gver" in
      glibc\ *)
        LIBC="glibc"
        ver_num="${gver#glibc }"
        GLIBC_MAJOR=$(printf '%s' "$ver_num" | awk -F. '{ print $1 + 0 }')
        GLIBC_MINOR=$(printf '%s' "$ver_num" | awk -F. '{ print $2 + 0 }')
        ;;
    esac
  fi
  if [ "$LIBC" = "unknown" ] && command -v ldd >/dev/null 2>&1; then
    ldd_out=$(ldd --version 2>&1 || true)
    case "$ldd_out" in
      *musl*)
        LIBC="musl"
        ;;
      *GLIBC*|*"GNU libc"*)
        LIBC="glibc"
        ver_num=$(printf '%s\n' "$ldd_out" | head -n 1 | sed -n 's/.* \([0-9][0-9]*\.[0-9][0-9]*\).*/\1/p')
        if [ -n "$ver_num" ]; then
          GLIBC_MAJOR=$(printf '%s' "$ver_num" | awk -F. '{ print $1 + 0 }')
          GLIBC_MINOR=$(printf '%s' "$ver_num" | awk -F. '{ print $2 + 0 }')
        fi
        ;;
    esac
  fi

  # Detect GTK3 & WebKitGTK shared libraries via ldconfig and standard library dirs
  ld_cmd=""
  if command -v ldconfig >/dev/null 2>&1; then
    ld_cmd="ldconfig"
  elif [ -x /sbin/ldconfig ]; then
    ld_cmd="/sbin/ldconfig"
  elif [ -x /usr/sbin/ldconfig ]; then
    ld_cmd="/usr/sbin/ldconfig"
  fi

  if [ -n "$ld_cmd" ]; then
    libs=$("$ld_cmd" -p 2>/dev/null || true)
    case "$libs" in *libgtk-3.so*) HAS_GTK3=1 ;; esac
    case "$libs" in *libwebkit2gtk-4.1.so*) HAS_WEBKIT41=1 ;; esac
    case "$libs" in *libwebkit2gtk-4.0.so*) HAS_WEBKIT40=1 ;; esac
  fi

  # Filesystem fallback (covers systems where ldconfig cache isn't readable)
  for d in /usr/lib /usr/lib64 /lib /lib64 \
           /usr/lib/x86_64-linux-gnu /usr/lib/aarch64-linux-gnu \
           /lib/x86_64-linux-gnu /lib/aarch64-linux-gnu; do
    [ -d "$d" ] || continue
    [ "$HAS_GTK3" -eq 0 ] && ls "$d"/libgtk-3.so* >/dev/null 2>&1 && HAS_GTK3=1 || true
    [ "$HAS_WEBKIT41" -eq 0 ] && ls "$d"/libwebkit2gtk-4.1.so* >/dev/null 2>&1 && HAS_WEBKIT41=1 || true
    [ "$HAS_WEBKIT40" -eq 0 ] && ls "$d"/libwebkit2gtk-4.0.so* >/dev/null 2>&1 && HAS_WEBKIT40=1 || true
  done

  if [ -n "$WEBKIT_OVERRIDE" ]; then
    WEBKIT_VARIANT="$WEBKIT_OVERRIDE"
  elif [ "$HAS_WEBKIT41" -eq 1 ]; then
    WEBKIT_VARIANT="webkit41"
  elif [ "$HAS_WEBKIT40" -eq 1 ]; then
    WEBKIT_VARIANT="webkit40"
  else
    # Neither installed yet: pick default matching the distro release
    WEBKIT_VARIANT="webkit41"
    case "${DISTRO_ID}:${DISTRO_VERSION}" in
      ubuntu:20.*|debian:11*|rhel:8*|rhel:9*|rocky:8*|rocky:9*|almalinux:8*|almalinux:9*|centos:8*|centos:9*)
        WEBKIT_VARIANT="webkit40"
        ;;
    esac
  fi

  # Determine whether prebuilt desktop GUI binaries support this host
  GUI_SUPPORTED=1
  if [ "$ARCH" != "amd64" ] && [ "$ARCH" != "arm64" ]; then
    GUI_SUPPORTED=0
    GUI_UNSUPPORTED_REASON="prebuilt desktop GUI targets amd64 and arm64 (detected $ARCH; static CLI is natively supported)"
  elif [ "$LIBC" = "musl" ]; then
    GUI_SUPPORTED=0
    GUI_UNSUPPORTED_REASON="musl libc detected (static CLI is natively supported; GUI requires glibc)"
  elif [ "$LIBC" = "glibc" ] && [ "$GLIBC_MAJOR" -gt 0 ]; then
    if [ "$GLIBC_MAJOR" -lt 2 ] || { [ "$GLIBC_MAJOR" -eq 2 ] && [ "$GLIBC_MINOR" -lt 36 ]; }; then
      GUI_SUPPORTED=0
      GUI_UNSUPPORTED_REASON="glibc ${GLIBC_MAJOR}.${GLIBC_MINOR} < 2.36 (static CLI works on any glibc; GUI requires glibc 2.36+)"
    fi
  fi
}

print_env_banner() {
  libc_label="$LIBC"
  if [ "$LIBC" = "glibc" ] && [ "$GLIBC_MAJOR" -gt 0 ]; then
    libc_label="glibc ${GLIBC_MAJOR}.${GLIBC_MINOR}"
  fi
  wk_label="headless/no-webkit"
  if [ "$HAS_WEBKIT41" -eq 1 ]; then
    wk_label="WebKitGTK 4.1"
  elif [ "$HAS_WEBKIT40" -eq 1 ]; then
    wk_label="WebKitGTK 4.0"
  fi
  printf '%s%s%s\n' "$C_CYAN$C_BOLD" "hattical installer" "$C_RESET"
  printf '  %sDetected:%s %s · %s · %s · %s\n' \
    "$C_DIM" "$C_RESET" "$DISTRO_NAME" "$ARCH" "$libc_label" "$wk_label"
}

resolve_paths() {
  USER_DATA_DIR="${XDG_DATA_HOME:-${HOME}/.local/share}/hattical"
  USER_CONFIG_DIR="${XDG_CONFIG_HOME:-${HOME}/.config}/hattical"
  USER_CACHE_DIR="${XDG_CACHE_HOME:-${HOME}/.cache}/hattical"

  if [ "$SYSTEM_INSTALL" -eq 0 ] && [ "$BIN_DIR_EXPLICIT" -eq 0 ] && [ "$(id -u)" -ne 0 ]; then
    user_bin="${HOME}/.local/bin"
    if [ ! -e "${user_bin}/hat" ] && [ ! -e "${user_bin}/hattical" ]; then
      if [ -e "/usr/bin/hat" ] || [ -e "/usr/bin/hattical" ]; then
        BIN_DIR="/usr/bin"
        SYSTEM_INSTALL=1
      elif [ -e "/usr/local/bin/hat" ] || [ -e "/usr/local/bin/hattical" ]; then
        SYSTEM_INSTALL=1
      fi
    fi
  fi

  if [ "$SYSTEM_INSTALL" -eq 1 ] || [ "$(id -u)" -eq 0 ]; then
    if [ -z "$BIN_DIR" ]; then
      BIN_DIR="/usr/local/bin"
    fi
    if [ "$BIN_DIR" = "/usr/bin" ]; then
      SHARE_DIR="/usr/share"
    else
      SHARE_DIR="/usr/local/share"
    fi
    DESKTOP_DIR="${SHARE_DIR}/applications"
  else
    if [ -z "$BIN_DIR" ]; then
      BIN_DIR="${HOME}/.local/bin"
    fi
    SHARE_DIR="${XDG_DATA_HOME:-${HOME}/.local/share}"
    DESKTOP_DIR="${SHARE_DIR}/applications"
  fi
  DOC_DIR="${SHARE_DIR}/doc/hattical"
}

detect_existing() {
  HAS_CLI=0
  HAS_GUI=0
  HAS_DESKTOP=0
  HAS_SYS_PKG=""
  IS_INSTALLED=0
  INSTALLED_VERSION=""
  INSTALLED_MODE=""

  [ -e "${BIN_DIR}/hat" ] && HAS_CLI=1
  [ -e "${BIN_DIR}/hattical" ] && HAS_GUI=1
  [ -e "${DESKTOP_DIR}/hattical.desktop" ] && HAS_DESKTOP=1

  if command -v dpkg-query >/dev/null 2>&1; then
    for p in hattical hattical-webkit40 hattical-cli; do
      if dpkg-query -W -f='${Status}' "$p" 2>/dev/null | grep -q "install ok installed"; then
        HAS_SYS_PKG="deb:$p"
        break
      fi
    done
  fi
  if [ -z "$HAS_SYS_PKG" ] && command -v rpm >/dev/null 2>&1; then
    for p in hattical hattical-webkit40 hattical-cli; do
      if rpm -q "$p" >/dev/null 2>&1; then
        HAS_SYS_PKG="rpm:$p"
        break
      fi
    done
  fi

  if [ "$HAS_CLI" -eq 1 ] || [ "$HAS_GUI" -eq 1 ] || [ "$HAS_DESKTOP" -eq 1 ] || [ -n "$HAS_SYS_PKG" ]; then
    IS_INSTALLED=1
  fi

  if [ "$HAS_CLI" -eq 1 ] && [ -x "${BIN_DIR}/hat" ]; then
    INSTALLED_VERSION=$("${BIN_DIR}/hat" version 2>/dev/null || true)
  elif command -v hat >/dev/null 2>&1; then
    INSTALLED_VERSION=$(hat version 2>/dev/null || true)
  fi

  if [ "$HAS_CLI" -eq 1 ] && [ "$HAS_GUI" -eq 1 ]; then
    INSTALLED_MODE="full"
  elif [ "$HAS_CLI" -eq 1 ]; then
    INSTALLED_MODE="cli"
  elif [ "$HAS_GUI" -eq 1 ]; then
    INSTALLED_MODE="gui"
  fi
}

describe_installed() {
  parts=""
  [ "$HAS_CLI" -eq 1 ] && parts="CLI (hat)"
  if [ "$HAS_GUI" -eq 1 ]; then
    if [ -n "$parts" ]; then
      parts="${parts}, GUI (hattical)"
    else
      parts="GUI (hattical)"
    fi
  fi
  if [ -n "$HAS_SYS_PKG" ]; then
    parts="${parts:+$parts }[${HAS_SYS_PKG}]"
  fi
  [ -z "$parts" ] && [ "$HAS_DESKTOP" -eq 1 ] && parts="desktop entry only"
  printf '%s' "$parts"
}

need_sudo() {
  if [ "$(id -u)" -eq 0 ]; then
    "$@"
  elif command -v sudo >/dev/null 2>&1; then
    sudo "$@"
  else
    die "Root privileges required, but 'sudo' was not found."
  fi
}

run_privileged() {
  if [ "$SYSTEM_INSTALL" -eq 1 ] && [ "$(id -u)" -ne 0 ]; then
    need_sudo "$@"
  else
    "$@"
  fi
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "Required command '$1' is not installed."
}

detect_downloader() {
  if command -v curl >/dev/null 2>&1; then
    DOWNLOADER="curl"
  elif command -v wget >/dev/null 2>&1; then
    DOWNLOADER="wget"
  else
    die "Neither 'curl' nor 'wget' is installed. Please install one and retry."
  fi
}

download_file() {
  url="$1"
  dest="$2"
  if [ "$DOWNLOADER" = "curl" ]; then
    curl -fsSL --retry 3 --connect-timeout 15 "$url" -o "$dest"
  else
    wget -qO "$dest" "$url"
  fi
}

fetch_latest_version() {
  latest_url="https://github.com/${REPO}/releases/latest"
  tag=""

  if [ "$DOWNLOADER" = "curl" ]; then
    effective_url=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$latest_url" 2>/dev/null || true)
    case "$effective_url" in
      */releases/tag/*)
        tag="${effective_url##*/releases/tag/}"
        tag="${tag%%\?*}"
        ;;
    esac
  fi

  if [ -z "$tag" ]; then
    api_url="https://api.github.com/repos/${REPO}/releases/latest"
    if [ "$DOWNLOADER" = "curl" ]; then
      api_body=$(curl -fsSL "$api_url" 2>/dev/null || true)
    else
      api_body=$(wget -qO- "$api_url" 2>/dev/null || true)
    fi
    tag=$(printf '%s\n' "$api_body" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
  fi

  [ -n "$tag" ] || die "Could not determine the latest release version from https://github.com/${REPO}/releases. Pass --version vX.Y.Z explicitly."
  printf '%s' "$tag"
}

can_prompt() {
  [ "$ASSUME_YES" -eq 0 ] && [ -r /dev/tty ]
}

prompt_existing_action() {
  installed_desc=$(describe_installed)
  printf '\n%sExisting installation detected%s in %s%s%s:\n' "$C_BOLD" "$C_RESET" "$C_CYAN" "$BIN_DIR" "$C_RESET"
  if [ -n "$INSTALLED_VERSION" ]; then
    printf '  Installed: %s%s%s (%s)\n' "$C_BOLD" "$installed_desc" "$C_RESET" "$INSTALLED_VERSION"
  else
    printf '  Installed: %s%s%s\n' "$C_BOLD" "$installed_desc" "$C_RESET"
  fi

  if ! can_prompt; then
    warn "Non-interactive mode: updating existing installation."
    ACTION="update"
    return 0
  fi

  printf '\n%sWhat would you like to do?%s\n\n' "$C_BOLD" "$C_RESET"
  printf '  %s1)%s Update / Reinstall  %s— update to latest release or change components%s %s[default]%s\n' \
    "$C_CYAN$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET" "$C_GREEN" "$C_RESET"
  printf '  %s2)%s Uninstall           %s— remove completely (with data) or selected parts%s\n' \
    "$C_CYAN$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET"
  printf '  %s3)%s Cancel\n\n' "$C_CYAN$C_BOLD" "$C_RESET"

  while :; do
    printf '%sSelect an option [1-3] (default: 1): %s' "$C_BOLD" "$C_RESET"
    if ! IFS= read -r choice < /dev/tty; then
      choice="1"
    fi
    case "$choice" in
      ""|1|update|reinstall)
        ACTION="install"
        break
        ;;
      2|uninstall|remove)
        ACTION="uninstall"
        break
        ;;
      3|cancel|q|quit)
        info "Cancelled."
        exit 0
        ;;
      *)
        warn "Please enter 1, 2, or 3."
        ;;
    esac
  done
}

select_or_prompt_mode() {
  if [ "$GUI_SUPPORTED" -eq 0 ]; then
    if [ "$MODE_EXPLICIT" -eq 1 ] && [ "$MODE" != "cli" ]; then
      die "Cannot install desktop GUI on this host: ${GUI_UNSUPPORTED_REASON}."
    fi
    if [ "$MODE" != "cli" ]; then
      info "Auto-selecting static CLI mode (${GUI_UNSUPPORTED_REASON})."
      MODE="cli"
    fi
    return 0
  fi

  if [ -n "$MODE" ]; then
    return 0
  fi

  # Default to CLI on headless SSH/container environments without GTK/WebKit unless GUI already installed
  auto_default="full"
  if [ -n "$INSTALLED_MODE" ]; then
    auto_default="$INSTALLED_MODE"
  elif [ -z "${DISPLAY:-}" ] && [ -z "${WAYLAND_DISPLAY:-}" ] && [ "$HAS_GTK3" -eq 0 ] && [ "$HAS_WEBKIT41" -eq 0 ] && [ "$HAS_WEBKIT40" -eq 0 ]; then
    auto_default="cli"
  fi

  case "$auto_default" in
    full) default_num="1" ;;
    cli)  default_num="2" ;;
    gui)  default_num="3" ;;
    *)    auto_default="full"; default_num="1" ;;
  esac

  if ! can_prompt; then
    MODE="$auto_default"
    return 0
  fi

  tag_full=""
  tag_cli=""
  tag_gui=""
  [ "$auto_default" = "full" ] && tag_full=" ${C_GREEN}[recommended]${C_RESET}"
  [ "$auto_default" = "cli" ]  && tag_cli=" ${C_GREEN}[recommended]${C_RESET}"
  [ "$auto_default" = "gui" ]  && tag_gui=" ${C_GREEN}[current]${C_RESET}"

  wk_note="WebKitGTK 4.1"
  [ "$WEBKIT_VARIANT" = "webkit40" ] && wk_note="WebKitGTK 4.0"

  printf '\n%sWhat would you like to install?%s\n\n' "$C_BOLD" "$C_RESET"
  printf '  %s1)%s Full stack  %s— Desktop GUI (%s) + CLI (hat)%s%s\n' \
    "$C_CYAN$C_BOLD" "$C_RESET" "$C_DIM" "$wk_note" "$C_RESET" "$tag_full"
  printf '  %s2)%s CLI only    %s— Pure static hat binary (zero dependencies)%s%s\n' \
    "$C_CYAN$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET" "$tag_cli"
  printf '  %s3)%s GUI only    %s— hattical desktop application (%s)%s%s\n' \
    "$C_CYAN$C_BOLD" "$C_RESET" "$C_DIM" "$wk_note" "$C_RESET" "$tag_gui"
  printf '\n'

  while :; do
    printf '%sSelect an option [1-3] (default: %s): %s' "$C_BOLD" "$default_num" "$C_RESET"
    if ! IFS= read -r choice < /dev/tty; then
      choice="$default_num"
    fi
    [ -z "$choice" ] && choice="$default_num"
    case "$choice" in
      1|full|FULL) MODE="full"; break ;;
      2|cli|CLI)   MODE="cli";  break ;;
      3|gui|GUI)   MODE="gui";  break ;;
      *) warn "Please enter 1, 2, or 3." ;;
    esac
  done
}

prompt_uninstall_scope() {
  if [ -n "$UNINSTALL_SCOPE" ]; then
    return 0
  fi
  if ! can_prompt; then
    UNINSTALL_SCOPE="program"
    return 0
  fi

  printf '\n%sWhat would you like to remove?%s\n\n' "$C_BOLD" "$C_RESET"
  printf '  %s1)%s Uninstall completely (purge)  %s— binaries/package, desktop entry, AND local data/database%s\n' \
    "$C_RED$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET"
  printf '  %s2)%s Uninstall program only        %s— binaries/package & desktop entry (keep local DB/snapshots)%s %s[default]%s\n' \
    "$C_CYAN$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET" "$C_GREEN" "$C_RESET"
  printf '  %s3)%s Remove CLI only               %s— remove hat (keep GUI & data)%s\n' \
    "$C_CYAN$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET"
  printf '  %s4)%s Remove GUI only               %s— remove hattical & desktop entry (keep CLI & data)%s\n' \
    "$C_CYAN$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET"
  printf '  %s5)%s Cancel\n\n' "$C_CYAN$C_BOLD" "$C_RESET"

  while :; do
    printf '%sSelect an option [1-5] (default: 2): %s' "$C_BOLD" "$C_RESET"
    if ! IFS= read -r choice < /dev/tty; then
      choice="2"
    fi
    case "$choice" in
      1|purge|complete) UNINSTALL_SCOPE="purge"; PURGE=1; break ;;
      ""|2|program|all) UNINSTALL_SCOPE="program"; break ;;
      3|cli|CLI)        UNINSTALL_SCOPE="cli"; break ;;
      4|gui|GUI)        UNINSTALL_SCOPE="gui"; break ;;
      5|cancel|q|quit)  info "Cancelled."; exit 0 ;;
      *) warn "Please enter a number from 1 to 5." ;;
    esac
  done
}

confirm_purge() {
  if ! can_prompt; then
    return 0
  fi
  printf '\n%sWarning:%s Complete removal will permanently delete:\n' "$C_YELLOW$C_BOLD" "$C_RESET"
  printf '  - Installed binaries/packages\n'
  printf '  - Desktop entry & license docs\n'
  printf '  - Local database and snapshots: %s\n' "$USER_DATA_DIR"
  [ -d "$USER_CONFIG_DIR" ] && printf '  - Config directory: %s\n' "$USER_CONFIG_DIR"
  [ -d "$USER_CACHE_DIR" ]  && printf '  - Cache directory: %s\n' "$USER_CACHE_DIR"
  printf '\n%sContinue with complete removal? [y/N]: %s' "$C_RED$C_BOLD" "$C_RESET"

  if ! IFS= read -r answer < /dev/tty; then
    answer="n"
  fi
  case "$answer" in
    y|Y|yes|YES) return 0 ;;
    *) info "Cancelled."; exit 0 ;;
  esac
}

checksum_exists() {
  asset_name="$1"
  sums_path="$2"
  awk -v name="$asset_name" '$2 == name || $2 == "*" name { found=1; exit } END { exit !found }' "$sums_path"
}

verify_checksum() {
  file_path="$1"
  file_name="$2"
  sums_path="$3"

  expected=$(awk -v name="$file_name" '$2 == name || $2 == "*" name { print $1; exit }' "$sums_path")
  [ -n "$expected" ] || die "Checksum entry for '$file_name' not found in SHA256SUMS."

  if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum "$file_path" | awk '{ print $1 }')
  elif command -v shasum >/dev/null 2>&1; then
    actual=$(shasum -a 256 "$file_path" | awk '{ print $1 }')
  else
    warn "Neither 'sha256sum' nor 'shasum' found; skipping SHA-256 verification."
    return 0
  fi

  if [ "$expected" != "$actual" ]; then
    die "SHA-256 checksum mismatch for $file_name! Expected: $expected, got: $actual"
  fi
  ok "SHA-256 verified ($file_name)"
}

check_gui_deps() {
  missing=""
  [ "$HAS_GTK3" -eq 0 ] && missing="GTK 3"
  if [ "$WEBKIT_VARIANT" = "webkit40" ]; then
    if [ "$HAS_WEBKIT40" -eq 0 ]; then
      missing="${missing:+$missing, }WebKitGTK 4.0"
    fi
  else
    if [ "$HAS_WEBKIT41" -eq 0 ]; then
      missing="${missing:+$missing, }WebKitGTK 4.1"
    fi
  fi

  if [ -n "$missing" ]; then
    warn "Missing GUI runtime libraries: $missing"
    printf '   Install them for %s:\n' "$DISTRO_NAME" >&2
    case "$PKG_FAMILY" in
      deb)
        if [ "$WEBKIT_VARIANT" = "webkit40" ]; then
          printf '     sudo apt install libgtk-3-0 libwebkit2gtk-4.0-37\n' >&2
        else
          printf '     sudo apt install libgtk-3-0t64 libwebkit2gtk-4.1-0 || sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0\n' >&2
        fi
        ;;
      rpm)
        if command -v zypper >/dev/null 2>&1; then
          printf '     sudo zypper install libgtk-3-0 libwebkit2gtk-4_1-0\n' >&2
        elif [ "$WEBKIT_VARIANT" = "webkit40" ]; then
          printf '     sudo dnf install gtk3 webkit2gtk3\n' >&2
        else
          printf '     sudo dnf install gtk3 webkit2gtk4.1\n' >&2
        fi
        ;;
      pacman)
        printf '     sudo pacman -S gtk3 webkit2gtk-4.1\n' >&2
        ;;
      *)
        printf '     Debian/Ubuntu: sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0\n' >&2
        printf '     Fedora:        sudo dnf install gtk3 webkit2gtk4.1\n' >&2
        printf '     Arch Linux:    sudo pacman -S gtk3 webkit2gtk-4.1\n' >&2
        ;;
    esac
  fi
}

install_desktop_entry() {
  desktop_file="${DESKTOP_DIR}/hattical.desktop"
  tmp_desktop="${TMP_DIR}/hattical.desktop"

  cat > "$tmp_desktop" <<EOF
[Desktop Entry]
Type=Application
Name=hattical
Comment=Open-source system and software intelligence platform
Exec=${BIN_DIR}/hattical
Terminal=false
Categories=Development;Security;System;
StartupWMClass=hattical
EOF

  run_privileged mkdir -p "$DESKTOP_DIR"
  run_privileged install -m 0644 "$tmp_desktop" "$desktop_file"

  if command -v update-desktop-database >/dev/null 2>&1; then
    run_privileged update-desktop-database "$DESKTOP_DIR" >/dev/null 2>&1 || true
  fi
  ok "Desktop entry installed: $desktop_file"
}

check_path() {
  case ":${PATH}:" in
    *":${BIN_DIR}:"*) return 0 ;;
  esac

  printf '\n'
  warn "$BIN_DIR is not in your PATH."
  shell_name=$(basename "${SHELL:-sh}")
  case "$shell_name" in
    zsh)  rc_file="~/.zshrc" ;;
    bash) rc_file="~/.bashrc" ;;
    fish)
      printf '   Run: %sfish_add_path %s%s\n' "$C_BOLD" "$BIN_DIR" "$C_RESET"
      return 0
      ;;
    *)    rc_file="~/.profile" ;;
  esac
  printf '   Add it by running:\n'
  printf '     %sexport PATH="%s:$PATH"%s\n' "$C_BOLD" "$BIN_DIR" "$C_RESET"
  printf '   And persist it in %s:\n' "$rc_file"
  printf '     %secho '\''export PATH="%s:$PATH"'\'' >> %s%s\n' "$C_BOLD" "$BIN_DIR" "$rc_file" "$C_RESET"
}

do_uninstall() {
  prompt_uninstall_scope
  if [ "$UNINSTALL_SCOPE" = "purge" ]; then
    confirm_purge
  fi

  info "Removing hattical (${UNINSTALL_SCOPE})..."
  removed=0

  # Remove native deb/rpm package if installed and doing full/program/purge removal
  if [ -n "$HAS_SYS_PKG" ] && { [ "$UNINSTALL_SCOPE" = "program" ] || [ "$UNINSTALL_SCOPE" = "purge" ]; }; then
    pkg_type="${HAS_SYS_PKG%%:*}"
    pkg_name="${HAS_SYS_PKG#*:}"
    if [ "$pkg_type" = "deb" ]; then
      need_sudo dpkg -r "$pkg_name"
      ok "Removed Debian package: $pkg_name"
      removed=1
    elif [ "$pkg_type" = "rpm" ]; then
      need_sudo rpm -e "$pkg_name"
      ok "Removed RPM package: $pkg_name"
      removed=1
    fi
  fi

  if [ "$UNINSTALL_SCOPE" = "cli" ] || [ "$UNINSTALL_SCOPE" = "program" ] || [ "$UNINSTALL_SCOPE" = "purge" ]; then
    for candidate in "${BIN_DIR}/hat" "${HOME}/.local/bin/hat" "/usr/local/bin/hat"; do
      if [ -e "$candidate" ]; then
        if [ -w "$(dirname "$candidate")" ]; then
          rm -f "$candidate"
        else
          need_sudo rm -f "$candidate"
        fi
        ok "Removed CLI: $candidate"
        removed=1
      fi
    done
  fi

  if [ "$UNINSTALL_SCOPE" = "gui" ] || [ "$UNINSTALL_SCOPE" = "program" ] || [ "$UNINSTALL_SCOPE" = "purge" ]; then
    for candidate in "${BIN_DIR}/hattical" "${HOME}/.local/bin/hattical" "/usr/local/bin/hattical"; do
      if [ -e "$candidate" ]; then
        if [ -w "$(dirname "$candidate")" ]; then
          rm -f "$candidate"
        else
          need_sudo rm -f "$candidate"
        fi
        ok "Removed GUI: $candidate"
        removed=1
      fi
    done

    for dfile in "${DESKTOP_DIR}/hattical.desktop" "${HOME}/.local/share/applications/hattical.desktop" "/usr/local/share/applications/hattical.desktop"; do
      if [ -e "$dfile" ]; then
        if [ -w "$(dirname "$dfile")" ]; then
          rm -f "$dfile"
        else
          need_sudo rm -f "$dfile"
        fi
        ok "Removed desktop entry: $dfile"
        removed=1
      fi
    done
  fi

  if [ ! -e "${BIN_DIR}/hat" ] && [ ! -e "${BIN_DIR}/hattical" ]; then
    if [ -d "$DOC_DIR" ]; then
      run_privileged rm -rf "$DOC_DIR"
      ok "Removed docs: ${DOC_DIR}"
      removed=1
    fi
  fi

  if [ "$UNINSTALL_SCOPE" = "purge" ]; then
    for dir in "$USER_DATA_DIR" "$USER_CONFIG_DIR" "$USER_CACHE_DIR"; do
      if [ -d "$dir" ]; then
        rm -rf "$dir"
        ok "Removed user data: ${dir}"
        removed=1
      fi
    done
  fi

  if [ "$removed" -eq 0 ]; then
    warn "Nothing to remove."
  else
    printf '\n%sUninstall complete!%s\n' "$C_GREEN$C_BOLD" "$C_RESET"
    if [ "$UNINSTALL_SCOPE" = "program" ] && [ -d "$USER_DATA_DIR" ]; then
      printf '  Local data preserved at: %s\n' "$USER_DATA_DIR"
      printf '  To delete it too, re-run with %s--purge%s.\n' "$C_BOLD" "$C_RESET"
    fi
  fi
}

install_native_package() {
  pkg_kind="$1"   # deb or rpm
  base_url="$2"
  sums_path="$3"
  ver_clean="${VERSION#v}"

  if [ "$MODE" = "cli" ]; then
    pkg_base="hattical-cli"
  elif [ "$WEBKIT_VARIANT" = "webkit40" ]; then
    pkg_base="hattical-webkit40"
  else
    pkg_base="hattical"
  fi

  if [ "$pkg_kind" = "deb" ]; then
    pkg_file="${pkg_base}_${ver_clean}_${DEB_ARCH}.deb"
  else
    pkg_file="${pkg_base}-${ver_clean}-1.${RPM_ARCH}.rpm"
  fi

  checksum_exists "$pkg_file" "$sums_path" \
    || die "Native package '$pkg_file' is not available in release ${VERSION} (re-run without --pkg/--${pkg_kind} to install via universal archive)."

  pkg_path="${TMP_DIR}/${pkg_file}"
  info "Downloading native ${pkg_kind} package: ${pkg_file}..."
  download_file "${base_url}/${pkg_file}" "$pkg_path" \
    || die "Failed to download ${base_url}/${pkg_file}"
  verify_checksum "$pkg_path" "$pkg_file" "$sums_path"

  info "Installing ${pkg_file} via system package manager..."
  if [ "$pkg_kind" = "deb" ]; then
    if command -v apt-get >/dev/null 2>&1; then
      need_sudo apt-get install -y "$pkg_path"
    else
      need_sudo dpkg -i "$pkg_path"
    fi
  else
    if command -v dnf >/dev/null 2>&1; then
      need_sudo dnf install -y "$pkg_path"
    elif command -v zypper >/dev/null 2>&1; then
      need_sudo zypper --non-interactive install --allow-unsigned-rpm "$pkg_path"
    elif command -v yum >/dev/null 2>&1; then
      need_sudo yum localinstall -y "$pkg_path"
    else
      need_sudo rpm -Uvh --replacepkgs "$pkg_path"
    fi
  fi
  BIN_DIR="/usr/bin"
  ok "Installed system package: ${pkg_file}"
}

do_install() {
  detect_downloader

  if [ "$ACTION" = "update" ] && [ -z "$MODE" ]; then
    MODE="${INSTALLED_MODE:-}"
  fi
  select_or_prompt_mode

  if [ "$INSTALL_FORMAT" = "pkg" ]; then
    case "$PKG_FAMILY" in
      deb) INSTALL_FORMAT="deb" ;;
      rpm) INSTALL_FORMAT="rpm" ;;
      *)
        warn "No .deb/.rpm package manager detected on ${DISTRO_NAME}; using universal tarball installer."
        INSTALL_FORMAT="tarball"
        ;;
    esac
  fi

  if [ -z "$VERSION" ]; then
    info "Checking latest release for ${REPO}..."
    VERSION=$(fetch_latest_version)
  fi
  case "$VERSION" in
    v*) ;;
    *) VERSION="v${VERSION}" ;;
  esac

  variant_desc="$MODE"
  if [ "$MODE" != "cli" ]; then
    variant_desc="${MODE}, ${WEBKIT_VARIANT}"
  fi
  info "Selected: ${C_BOLD}${VERSION}${C_RESET} (${variant_desc}, ${ARCH}, ${INSTALL_FORMAT})"

  TMP_DIR=$(mktemp -d)
  trap 'rm -rf -- "$TMP_DIR"' EXIT INT TERM

  base_url="https://github.com/${REPO}/releases/download/${VERSION}"
  sums_path="${TMP_DIR}/SHA256SUMS"

  info "Fetching release manifest (SHA256SUMS)..."
  download_file "${base_url}/SHA256SUMS" "$sums_path" \
    || die "Failed to download ${base_url}/SHA256SUMS (check that release ${VERSION} has published assets)."

  if [ "$INSTALL_FORMAT" = "deb" ] || [ "$INSTALL_FORMAT" = "rpm" ]; then
    install_native_package "$INSTALL_FORMAT" "$base_url" "$sums_path"
  else
    need_cmd install
    run_privileged mkdir -p "$BIN_DIR"

    # Choose the optimal archive or standalone static binary from SHA256SUMS
    asset_name=""
    is_raw_binary=0

    if [ "$MODE" = "cli" ]; then
      cli_tar="hattical-cli-${VERSION}-linux-${ARCH}.tar.gz"
      raw_bin="hat-linux-${ARCH}"
      full_tar="hattical-${VERSION}-linux-${ARCH}.tar.gz"
      if command -v tar >/dev/null 2>&1 && checksum_exists "$cli_tar" "$sums_path"; then
        asset_name="$cli_tar"
      elif checksum_exists "$raw_bin" "$sums_path"; then
        asset_name="$raw_bin"
        is_raw_binary=1
      elif command -v tar >/dev/null 2>&1 && checksum_exists "$full_tar" "$sums_path"; then
        asset_name="$full_tar"
      else
        die "No matching CLI binary found for linux/${ARCH} in release ${VERSION}."
      fi
    else
      need_cmd tar
      wk40_tar="hattical-${VERSION}-linux-${ARCH}-webkit40.tar.gz"
      std_tar="hattical-${VERSION}-linux-${ARCH}.tar.gz"
      if [ "$WEBKIT_VARIANT" = "webkit40" ] && checksum_exists "$wk40_tar" "$sums_path"; then
        asset_name="$wk40_tar"
      elif checksum_exists "$std_tar" "$sums_path"; then
        asset_name="$std_tar"
      else
        die "No matching desktop archive found for linux/${ARCH} in release ${VERSION}."
      fi
    fi

    asset_path="${TMP_DIR}/${asset_name}"
    info "Downloading ${asset_name}..."
    download_file "${base_url}/${asset_name}" "$asset_path" \
      || die "Failed to download ${base_url}/${asset_name}"
    verify_checksum "$asset_path" "$asset_name" "$sums_path"

    if [ "$is_raw_binary" -eq 1 ]; then
      run_privileged install -m 0755 "$asset_path" "${BIN_DIR}/hat"
      ok "Installed static CLI: ${BIN_DIR}/hat"
    else
      extract_dir="${TMP_DIR}/extract"
      mkdir -p "$extract_dir"
      tar -xzf "$asset_path" -C "$extract_dir"

      if [ "$MODE" = "full" ] || [ "$MODE" = "cli" ]; then
        [ -f "${extract_dir}/hat" ] || die "Archive is missing 'hat' binary."
        run_privileged install -m 0755 "${extract_dir}/hat" "${BIN_DIR}/hat"
        ok "Installed CLI: ${BIN_DIR}/hat"
      fi

      if [ "$MODE" = "full" ] || [ "$MODE" = "gui" ]; then
        [ -f "${extract_dir}/hattical" ] || die "Archive is missing 'hattical' desktop binary."
        run_privileged install -m 0755 "${extract_dir}/hattical" "${BIN_DIR}/hattical"
        ok "Installed GUI: ${BIN_DIR}/hattical"

        if [ "$NO_DESKTOP" -eq 0 ]; then
          install_desktop_entry
        fi
        check_gui_deps
      fi

      run_privileged mkdir -p "$DOC_DIR"
      [ -f "${extract_dir}/LICENSE" ] && run_privileged install -m 0644 "${extract_dir}/LICENSE" "${DOC_DIR}/LICENSE"
      [ -f "${extract_dir}/THIRD_PARTY_NOTICES.md" ] && run_privileged install -m 0644 "${extract_dir}/THIRD_PARTY_NOTICES.md" "${DOC_DIR}/THIRD_PARTY_NOTICES.md"
      if [ -d "${extract_dir}/licenses" ]; then
        run_privileged rm -rf "${DOC_DIR}/licenses"
        run_privileged cp -r "${extract_dir}/licenses" "${DOC_DIR}/licenses"
      fi
    fi

    check_path
  fi

  printf '\n%sInstallation complete!%s\n' "$C_GREEN$C_BOLD" "$C_RESET"
  if [ "$MODE" = "full" ] || [ "$MODE" = "cli" ]; then
    installed_ver=$("${BIN_DIR}/hat" version 2>/dev/null || true)
    [ -n "$installed_ver" ] && printf '  Version: %s\n' "$installed_ver"
    printf '  Run CLI: %shat%s\n' "$C_BOLD" "$C_RESET"
  fi
  if [ "$MODE" = "full" ] || [ "$MODE" = "gui" ]; then
    printf '  Run GUI: %shattical%s (or launch from your application menu)\n' "$C_BOLD" "$C_RESET"
  fi
}

main() {
  parse_args "$@"
  detect_linux_env
  resolve_paths
  detect_existing

  print_env_banner

  if [ -z "$ACTION" ]; then
    if [ "$IS_INSTALLED" -eq 1 ]; then
      prompt_existing_action
    else
      ACTION="install"
    fi
  fi

  case "$ACTION" in
    uninstall)
      do_uninstall
      ;;
    install|update)
      do_install
      ;;
  esac
}

main "$@"
