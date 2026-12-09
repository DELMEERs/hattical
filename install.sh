#!/usr/bin/env sh
# hattical Linux installer / updater / uninstaller
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --cli
#   curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --uninstall

set -eu

REPO="${HATTICAL_REPO:-DELMEERs/hattical}"
VERSION="${HATTICAL_VERSION:-}"
MODE=""
ACTION=""
UNINSTALL_SCOPE=""
BIN_DIR="${HATTICAL_INSTALL_DIR:-}"
BIN_DIR_EXPLICIT=0
[ -n "$BIN_DIR" ] && BIN_DIR_EXPLICIT=1
SYSTEM_INSTALL=0
NO_DESKTOP=0
ASSUME_YES=0
PURGE=0

# Detected state
HAS_CLI=0
HAS_GUI=0
HAS_DESKTOP=0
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

Usage:
  install.sh [OPTIONS]

When run interactively:
  - If hattical is not installed: lets you pick Full stack, CLI only, or GUI only.
  - If hattical is already installed: lets you Update/Reinstall or Uninstall
    (completely with local data/DB, program only, CLI only, or GUI only).

Options:
  --full              Install/update both GUI desktop app (hattical) and CLI (hat)
  --cli               Install/update CLI only (hat)
  --gui               Install/update GUI desktop app only (hattical)
  --mode MODE         Set install mode: full, cli, or gui
  --update            Update currently installed components (or install full if none)
  --version TAG       Install a specific release tag (e.g. v1.0.0)
  --bin-dir DIR       Install binaries into DIR (default: ~/.local/bin)
  --system            Install/manage system-wide in /usr/local/bin (uses sudo if needed)
  --no-desktop        Do not create a .desktop application menu entry
  --uninstall [SCOPE] Uninstall hattical. Optional SCOPE:
                        program (default: binaries + desktop entry, keeps DB/data)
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
  curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --update
  curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --uninstall
  curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --purge -y
EOF
}

parse_args() {
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --full)
        ACTION="install"
        MODE="full"
        ;;
      --cli)
        ACTION="install"
        MODE="cli"
        ;;
      --gui)
        ACTION="install"
        MODE="gui"
        ;;
      --mode)
        [ "$#" -ge 2 ] || die "Missing value for --mode"
        ACTION="install"
        MODE="$2"
        shift
        ;;
      --mode=*)
        ACTION="install"
        MODE="${1#--mode=}"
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

  if [ -n "$UNINSTALL_SCOPE" ]; then
    case "$UNINSTALL_SCOPE" in
      program|all) UNINSTALL_SCOPE="program" ;;
      purge)       PURGE=1 ;;
      cli|gui)     ;;
      *) die "Invalid uninstall scope '$UNINSTALL_SCOPE'. Expected one of: program, purge, cli, gui" ;;
    esac
  fi
}

resolve_paths() {
  # User data / config / cache paths (always under the current user's XDG dirs)
  USER_DATA_DIR="${XDG_DATA_HOME:-${HOME}/.local/share}/hattical"
  USER_CONFIG_DIR="${XDG_CONFIG_HOME:-${HOME}/.config}/hattical"
  USER_CACHE_DIR="${XDG_CACHE_HOME:-${HOME}/.cache}/hattical"

  # If user didn't specify --bin-dir or --system, auto-detect existing system-wide install
  if [ "$SYSTEM_INSTALL" -eq 0 ] && [ "$BIN_DIR_EXPLICIT" -eq 0 ] && [ "$(id -u)" -ne 0 ]; then
    user_bin="${HOME}/.local/bin"
    if [ ! -e "${user_bin}/hat" ] && [ ! -e "${user_bin}/hattical" ]; then
      if [ -e "/usr/local/bin/hat" ] || [ -e "/usr/local/bin/hattical" ]; then
        SYSTEM_INSTALL=1
      fi
    fi
  fi

  if [ "$SYSTEM_INSTALL" -eq 1 ] || [ "$(id -u)" -eq 0 ]; then
    if [ -z "$BIN_DIR" ]; then
      BIN_DIR="/usr/local/bin"
    fi
    SHARE_DIR="/usr/local/share"
    DESKTOP_DIR="/usr/local/share/applications"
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
  IS_INSTALLED=0
  INSTALLED_VERSION=""
  INSTALLED_MODE=""

  [ -e "${BIN_DIR}/hat" ] && HAS_CLI=1
  [ -e "${BIN_DIR}/hattical" ] && HAS_GUI=1
  [ -e "${DESKTOP_DIR}/hattical.desktop" ] && HAS_DESKTOP=1

  if [ "$HAS_CLI" -eq 1 ] || [ "$HAS_GUI" -eq 1 ] || [ "$HAS_DESKTOP" -eq 1 ]; then
    IS_INSTALLED=1
  fi

  if [ "$HAS_CLI" -eq 1 ] && [ -x "${BIN_DIR}/hat" ]; then
    INSTALLED_VERSION=$("${BIN_DIR}/hat" version 2>/dev/null || true)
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
  [ -z "$parts" ] && [ "$HAS_DESKTOP" -eq 1 ] && parts="desktop entry only"
  printf '%s' "$parts"
}

run_privileged() {
  if [ "$SYSTEM_INSTALL" -eq 1 ] && [ "$(id -u)" -ne 0 ]; then
    if command -v sudo >/dev/null 2>&1; then
      sudo "$@"
    else
      die "Root privileges required for system directory (${BIN_DIR}), but 'sudo' was not found."
    fi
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

  # Prefer redirect resolution to avoid GitHub API rate limits
  if [ "$DOWNLOADER" = "curl" ]; then
    effective_url=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$latest_url" 2>/dev/null || true)
    case "$effective_url" in
      */releases/tag/*)
        tag="${effective_url##*/releases/tag/}"
        tag="${tag%%\?*}"
        ;;
    esac
  fi

  # Fallback to GitHub Releases API
  if [ -z "$tag" ]; then
    api_url="https://api.github.com/repos/${REPO}/releases/latest"
    if [ "$DOWNLOADER" = "curl" ]; then
      api_body=$(curl -fsSL "$api_url" 2>/dev/null || true)
    else
      api_body=$(wget -qO- "$api_url" 2>/dev/null || true)
    fi
    tag=$(printf '%s\n' "$api_body" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
  fi

  [ -n "$tag" ] || die "Could not determine the latest release version from https://github.com/${REPO}/releases. You can pass --version vX.Y.Z explicitly."
  printf '%s' "$tag"
}

check_platform() {
  os=$(uname -s)
  arch=$(uname -m)

  if [ "$os" != "Linux" ]; then
    die "This installer supports Linux only (detected: $os). Download builds manually at https://github.com/${REPO}/releases"
  fi

  case "$arch" in
    x86_64|amd64)
      ARCH="amd64"
      ;;
    *)
      die "Unsupported architecture: $arch. Prebuilt Linux releases currently support x86_64 (amd64) only. You can build from source with Go."
      ;;
  esac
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

prompt_mode() {
  if [ -n "$MODE" ]; then
    return 0
  fi

  default_mode="${INSTALLED_MODE:-full}"
  case "$default_mode" in
    full) default_num="1" ;;
    cli)  default_num="2" ;;
    gui)  default_num="3" ;;
    *)    default_mode="full"; default_num="1" ;;
  esac

  if ! can_prompt; then
    MODE="$default_mode"
    return 0
  fi

  tag_full=""
  tag_cli=""
  tag_gui=""
  if [ "$IS_INSTALLED" -eq 1 ]; then
    [ "$default_mode" = "full" ] && tag_full=" ${C_GREEN}[current / default]${C_RESET}"
    [ "$default_mode" = "cli" ]  && tag_cli=" ${C_GREEN}[current / default]${C_RESET}"
    [ "$default_mode" = "gui" ]  && tag_gui=" ${C_GREEN}[current / default]${C_RESET}"
    printf '\n%sSelect components to install / update:%s\n\n' "$C_BOLD" "$C_RESET"
  else
    tag_full=" ${C_GREEN}[default]${C_RESET}"
    printf '\n%sWhat would you like to install?%s\n\n' "$C_BOLD" "$C_RESET"
  fi

  printf '  %s1)%s Full stack  %s— Desktop GUI (hattical) + CLI (hat)%s%s\n' \
    "$C_CYAN$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET" "$tag_full"
  printf '  %s2)%s CLI only    %s— hat (no GTK/WebKit dependencies)%s%s\n' \
    "$C_CYAN$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET" "$tag_cli"
  printf '  %s3)%s GUI only    %s— hattical desktop application%s%s\n' \
    "$C_CYAN$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET" "$tag_gui"
  printf '\n'

  while :; do
    printf '%sSelect an option [1-3] (default: %s): %s' "$C_BOLD" "$default_num" "$C_RESET"
    if ! IFS= read -r choice < /dev/tty; then
      choice="$default_num"
    fi
    [ -z "$choice" ] && choice="$default_num"
    case "$choice" in
      1|full|FULL)
        MODE="full"
        break
        ;;
      2|cli|CLI)
        MODE="cli"
        break
        ;;
      3|gui|GUI)
        MODE="gui"
        break
        ;;
      *)
        warn "Please enter 1, 2, or 3."
        ;;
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
  printf '  %s1)%s Uninstall completely (purge)  %s— binaries, desktop entry, AND local data/database%s\n' \
    "$C_RED$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET"
  printf '  %s2)%s Uninstall program only        %s— binaries & desktop entry (keep local DB/snapshots)%s %s[default]%s\n' \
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
      1|purge|complete)
        UNINSTALL_SCOPE="purge"
        PURGE=1
        break
        ;;
      ""|2|program|all)
        UNINSTALL_SCOPE="program"
        break
        ;;
      3|cli|CLI)
        UNINSTALL_SCOPE="cli"
        break
        ;;
      4|gui|GUI)
        UNINSTALL_SCOPE="gui"
        break
        ;;
      5|cancel|q|quit)
        info "Cancelled."
        exit 0
        ;;
      *)
        warn "Please enter a number from 1 to 5."
        ;;
    esac
  done
}

confirm_purge() {
  if ! can_prompt; then
    return 0
  fi

  printf '\n%sWarning:%s Complete removal will permanently delete:\n' "$C_YELLOW$C_BOLD" "$C_RESET"
  printf '  - Installed binaries in %s\n' "$BIN_DIR"
  printf '  - Desktop entry & license docs\n'
  printf '  - Local database and snapshots: %s\n' "$USER_DATA_DIR"
  [ -d "$USER_CONFIG_DIR" ] && printf '  - Config directory: %s\n' "$USER_CONFIG_DIR"
  [ -d "$USER_CACHE_DIR" ]  && printf '  - Cache directory: %s\n' "$USER_CACHE_DIR"
  printf '\n%sContinue with complete removal? [y/N]: %s' "$C_RED$C_BOLD" "$C_RESET"

  if ! IFS= read -r answer < /dev/tty; then
    answer="n"
  fi
  case "$answer" in
    y|Y|yes|YES)
      return 0
      ;;
    *)
      info "Cancelled."
      exit 0
      ;;
  esac
}

verify_checksum() {
  archive_path="$1"
  archive_name="$2"
  sums_path="$3"

  expected=$(awk -v name="$archive_name" '$2 == name || $2 == "*" name { print $1; exit }' "$sums_path")
  [ -n "$expected" ] || die "Checksum entry for '$archive_name' not found in SHA256SUMS."

  if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum "$archive_path" | awk '{ print $1 }')
  elif command -v shasum >/dev/null 2>&1; then
    actual=$(shasum -a 256 "$archive_path" | awk '{ print $1 }')
  else
    warn "Neither 'sha256sum' nor 'shasum' found; skipping SHA-256 verification."
    return 0
  fi

  if [ "$expected" != "$actual" ]; then
    die "SHA-256 checksum mismatch for $archive_name! Expected: $expected, got: $actual"
  fi
  ok "SHA-256 checksum verified"
}

check_gui_deps() {
  if ! command -v ldconfig >/dev/null 2>&1; then
    return 0
  fi

  libs=$(ldconfig -p 2>/dev/null || true)
  missing=""
  case "$libs" in
    *libgtk-3.so*) ;;
    *) missing="libgtk-3" ;;
  esac
  case "$libs" in
    *libwebkit2gtk-4.1.so*) ;;
    *)
      if [ -n "$missing" ]; then
        missing="$missing, libwebkit2gtk-4.1"
      else
        missing="libwebkit2gtk-4.1"
      fi
      ;;
  esac

  if [ -n "$missing" ]; then
    warn "Missing GUI runtime libraries: $missing"
    printf '   Install them with your package manager to run hattical desktop:\n' >&2
    printf '     Debian/Ubuntu: sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0\n' >&2
    printf '     Fedora:        sudo dnf install gtk3 webkit2gtk4.1\n' >&2
    printf '     Arch Linux:    sudo pacman -S gtk3 webkit2gtk-4.1\n' >&2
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
    *":${BIN_DIR}:"*)
      return 0
      ;;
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

  if [ "$UNINSTALL_SCOPE" = "cli" ] || [ "$UNINSTALL_SCOPE" = "program" ] || [ "$UNINSTALL_SCOPE" = "purge" ]; then
    if [ -e "${BIN_DIR}/hat" ]; then
      run_privileged rm -f "${BIN_DIR}/hat"
      ok "Removed CLI: ${BIN_DIR}/hat"
      removed=1
    elif [ "$UNINSTALL_SCOPE" = "cli" ]; then
      warn "CLI (${BIN_DIR}/hat) is not installed."
    fi
  fi

  if [ "$UNINSTALL_SCOPE" = "gui" ] || [ "$UNINSTALL_SCOPE" = "program" ] || [ "$UNINSTALL_SCOPE" = "purge" ]; then
    if [ -e "${BIN_DIR}/hattical" ]; then
      run_privileged rm -f "${BIN_DIR}/hattical"
      ok "Removed GUI: ${BIN_DIR}/hattical"
      removed=1
    elif [ "$UNINSTALL_SCOPE" = "gui" ]; then
      warn "GUI (${BIN_DIR}/hattical) is not installed."
    fi

    if [ -e "${DESKTOP_DIR}/hattical.desktop" ]; then
      run_privileged rm -f "${DESKTOP_DIR}/hattical.desktop"
      ok "Removed desktop entry: ${DESKTOP_DIR}/hattical.desktop"
      removed=1
      if command -v update-desktop-database >/dev/null 2>&1; then
        run_privileged update-desktop-database "$DESKTOP_DIR" >/dev/null 2>&1 || true
      fi
    fi
  fi

  # Remove license/docs only when no binaries remain
  if [ ! -e "${BIN_DIR}/hat" ] && [ ! -e "${BIN_DIR}/hattical" ]; then
    if [ -d "$DOC_DIR" ]; then
      run_privileged rm -rf "$DOC_DIR"
      ok "Removed docs: ${DOC_DIR}"
      removed=1
    fi
  fi

  # Purge local user data, config, and cache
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

do_install() {
  check_platform
  detect_downloader
  need_cmd tar
  need_cmd install

  if [ "$ACTION" = "update" ] && [ -z "$MODE" ]; then
    MODE="${INSTALLED_MODE:-full}"
  fi
  prompt_mode

  if [ -z "$VERSION" ]; then
    info "Checking latest release for ${REPO}..."
    VERSION=$(fetch_latest_version)
  fi

  case "$VERSION" in
    v*) ;;
    *) VERSION="v${VERSION}" ;;
  esac

  info "Selected version: ${C_BOLD}${VERSION}${C_RESET} (mode: ${C_BOLD}${MODE}${C_RESET})"

  TMP_DIR=$(mktemp -d)
  trap 'rm -rf -- "$TMP_DIR"' EXIT INT TERM

  archive_name="hattical-${VERSION}-linux-${ARCH}.tar.gz"
  base_url="https://github.com/${REPO}/releases/download/${VERSION}"
  archive_path="${TMP_DIR}/${archive_name}"
  sums_path="${TMP_DIR}/SHA256SUMS"

  info "Downloading ${archive_name}..."
  download_file "${base_url}/${archive_name}" "$archive_path" \
    || die "Failed to download ${base_url}/${archive_name}"

  info "Verifying integrity..."
  download_file "${base_url}/SHA256SUMS" "$sums_path" \
    || die "Failed to download ${base_url}/SHA256SUMS"
  verify_checksum "$archive_path" "$archive_name" "$sums_path"

  extract_dir="${TMP_DIR}/extract"
  mkdir -p "$extract_dir"
  tar -xzf "$archive_path" -C "$extract_dir"

  run_privileged mkdir -p "$BIN_DIR"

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

  # Install license and third-party notices into doc dir (separate from user DB dir)
  run_privileged mkdir -p "$DOC_DIR"
  [ -f "${extract_dir}/LICENSE" ] && run_privileged install -m 0644 "${extract_dir}/LICENSE" "${DOC_DIR}/LICENSE"
  [ -f "${extract_dir}/THIRD_PARTY_NOTICES.md" ] && run_privileged install -m 0644 "${extract_dir}/THIRD_PARTY_NOTICES.md" "${DOC_DIR}/THIRD_PARTY_NOTICES.md"
  if [ -d "${extract_dir}/licenses" ]; then
    run_privileged rm -rf "${DOC_DIR}/licenses"
    run_privileged cp -r "${extract_dir}/licenses" "${DOC_DIR}/licenses"
  fi

  check_path

  printf '\n%sInstallation complete!%s\n' "$C_GREEN$C_BOLD" "$C_RESET"
  if [ "$MODE" = "full" ] || [ "$MODE" = "cli" ]; then
    installed_ver=$("${BIN_DIR}/hat" version 2>/dev/null || true)
    [ -n "$installed_ver" ] && printf '  Version: %s\n' "$installed_ver"
    printf '  Run CLI: %shat doctor%s\n' "$C_BOLD" "$C_RESET"
  fi
  if [ "$MODE" = "full" ] || [ "$MODE" = "gui" ]; then
    printf '  Run GUI: %shattical%s (or launch from your application menu)\n' "$C_BOLD" "$C_RESET"
  fi
}

main() {
  parse_args "$@"
  resolve_paths
  detect_existing

  printf '%s%s' "$C_CYAN$C_BOLD" "hattical installer"
  printf '%s %s(Linux x86_64)%s\n' "$C_RESET" "$C_DIM" "$C_RESET"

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
