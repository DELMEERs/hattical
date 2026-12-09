#!/usr/bin/env bash
# Package hattical Linux release artifacts:
#   - Static pure-Go CLI binaries, tarballs, .deb, and .rpm across 7 Linux architectures
#   - Full-stack Desktop GUI (WebKitGTK 4.1 and WebKitGTK 4.0) + CLI tarballs, .deb, and .rpm for amd64 & arm64
#   - Unified SHA256SUMS manifest
#
# Environment variables:
#   RELEASE_TAG           Required release tag (e.g. v2.0.0)
#   PACKAGE_SCOPE         all (default) | cli | desktop | checksums
#   TARGET_ARCH           Optional override for desktop scope (amd64 | arm64; defaults to host uname -m)
#   RELEASE_DIR           Output directory (default: $PWD/release-assets)
#   USE_DOCKER_BOOKWORM   auto (default) | 1 | 0 — build GUI against Debian 12 (glibc 2.36) for broad distro compatibility

set -euo pipefail

tag=${RELEASE_TAG:?Set RELEASE_TAG to an existing release tag (e.g. v2.0.0)}
if [[ ! $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  printf 'Invalid release tag: %s\n' "$tag" >&2
  exit 1
fi
ver="${tag#v}"
scope="${PACKAGE_SCOPE:-all}"
release_dir="${RELEASE_DIR:-$PWD/release-assets}"
mkdir -p "$release_dir"

staging=$(mktemp -d)
trap 'rm -rf -- "$staging"' EXIT

cli_ldflags="-s -w -X github.com/DELMEERs/hattical/internal/cli.Version=${ver}"

host_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    *)
      printf 'Unsupported desktop build host architecture: %s\n' "$(uname -m)" >&2
      exit 1
      ;;
  esac
}

deb_arch_for() {
  case "$1" in
    amd64)   echo "amd64" ;;
    arm64)   echo "arm64" ;;
    armv7)   echo "armhf" ;;
    386)     echo "i386" ;;
    riscv64) echo "riscv64" ;;
    ppc64le) echo "ppc64el" ;;
    s390x)   echo "s390x" ;;
    *) printf 'Unknown arch: %s\n' "$1" >&2; exit 1 ;;
  esac
}

rpm_arch_for() {
  case "$1" in
    amd64)   echo "x86_64" ;;
    arm64)   echo "aarch64" ;;
    armv7)   echo "armv7hl" ;;
    386)     echo "i686" ;;
    riscv64) echo "riscv64" ;;
    ppc64le) echo "ppc64le" ;;
    s390x)   echo "s390x" ;;
    *) printf 'Unknown arch: %s\n' "$1" >&2; exit 1 ;;
  esac
}

copy_legal_docs() {
  local dest="$1"
  mkdir -p "$dest"
  cp LICENSE THIRD_PARTY_NOTICES.md "$dest/"
  cp -r licenses "$dest/"
}

write_desktop_file() {
  local dest_file="$1"
  mkdir -p "$(dirname "$dest_file")"
  cat > "$dest_file" <<'EOF'
[Desktop Entry]
Type=Application
Name=hattical
Comment=Open-source system and software intelligence platform
Exec=/usr/bin/hattical
Terminal=false
Categories=Development;Security;System;
StartupWMClass=hattical
EOF
}

build_deb_pkg() {
  if ! command -v dpkg-deb >/dev/null 2>&1; then
    printf 'Skipping .deb build (dpkg-deb not installed on host)\n' >&2
    return 0
  fi
  local pkg_name="$1"
  local deb_arch="$2"
  local depends="$3"
  local conflicts="$4"
  local provides="$5"
  local description="$6"
  local root_dir="$7"
  local out_deb="$8"

  mkdir -p "$root_dir/DEBIAN"
  {
    printf 'Package: %s\n' "$pkg_name"
    printf 'Version: %s\n' "$ver"
    printf 'Section: utils\n'
    printf 'Priority: optional\n'
    printf 'Architecture: %s\n' "$deb_arch"
    printf 'Maintainer: hattical contributors <https://github.com/DELMEERs/hattical>\n'
    printf 'Homepage: https://github.com/DELMEERs/hattical\n'
    if [[ -n "$depends" ]]; then
      printf 'Depends: %s\n' "$depends"
    fi
    if [[ -n "$conflicts" ]]; then
      printf 'Conflicts: %s\n' "$conflicts"
    fi
    if [[ -n "$provides" ]]; then
      printf 'Provides: %s\n' "$provides"
    fi
    printf 'Description: %s\n' "$description"
    printf ' Open-source system and software intelligence platform for Linux.\n'
  } > "$root_dir/DEBIAN/control"

  chmod 0755 "$root_dir/DEBIAN"
  chmod 0644 "$root_dir/DEBIAN/control"
  dpkg-deb --build --root-owner-group "$root_dir" "$out_deb" >/dev/null
}

build_rpm_pkg() {
  if ! command -v rpmbuild >/dev/null 2>&1; then
    printf 'Skipping .rpm build (rpmbuild not installed on host)\n' >&2
    return 0
  fi
  local pkg_name="$1"
  local rpm_arch="$2"
  local requires="$3"
  local conflicts="$4"
  local provides="$5"
  local summary="$6"
  local stage_root="$7"
  local files_list="$8"

  local rpm_top="$staging/rpm-${pkg_name}-${rpm_arch}"
  local rpm_tmp="$rpm_top/tmp"
  mkdir -p "$rpm_top/BUILD" "$rpm_top/RPMS" "$rpm_top/SOURCES" "$rpm_top/SPECS" "$rpm_top/SRPMS" "$rpm_tmp"

  local spec="$rpm_top/SPECS/${pkg_name}.spec"
  {
    printf '%%global debug_package %%{nil}\n'
    printf '%%global __os_install_post %%{nil}\n'
    printf '%%global _build_id_links none\n'
    printf '%%global _binaries_in_noarch_packages_terminate_build 0\n'
    printf 'Name: %s\n' "$pkg_name"
    printf 'Version: %s\n' "$ver"
    printf 'Release: 1\n'
    printf 'Summary: %s\n' "$summary"
    printf 'License: MIT\n'
    printf 'URL: https://github.com/DELMEERs/hattical\n'
    printf 'AutoReqProv: no\n'
    if [[ -n "$requires" ]]; then
      printf 'Requires: %s\n' "$requires"
    fi
    if [[ -n "$conflicts" ]]; then
      printf 'Conflicts: %s\n' "$conflicts"
    fi
    if [[ -n "$provides" ]]; then
      printf 'Provides: %s\n' "$provides"
    fi
    printf '\n%%description\n'
    printf 'Open-source system and software intelligence platform for Linux.\n'
    printf '\n%%install\n'
    printf 'mkdir -p %%{buildroot}\n'
    printf 'cp -a %s/* %%{buildroot}/\n' "$stage_root"
    printf '\n%%files\n'
    printf '%b\n' "$files_list"
  } > "$spec"

  rpmbuild --define "_topdir $rpm_top" --define "_tmppath $rpm_tmp" --target "${rpm_arch}-linux" -bb "$spec" >/dev/null
  find "$rpm_top/RPMS" -name "*.rpm" -exec cp -f {} "$release_dir/" \;
}

build_cli_for_arch() {
  local arch="$1"
  local goarch="$arch"
  local goarm=""
  if [[ "$arch" == "armv7" ]]; then
    goarch="arm"
    goarm="7"
  fi

  local out_bin="$staging/cli-${arch}/hat"
  mkdir -p "$(dirname "$out_bin")"
  GOOS=linux GOARCH="$goarch" GOARM="$goarm" CGO_ENABLED=0 \
    go build -trimpath -ldflags "$cli_ldflags" -o "$out_bin" ./cmd/hat

  if [[ "$arch" == "$(host_arch)" ]]; then
    test "$("$out_bin" version)" = "hattical ${ver}"
  fi

  # 1. Raw standalone static binary
  cp -f "$out_bin" "$release_dir/hat-linux-${arch}"
  chmod 0755 "$release_dir/hat-linux-${arch}"

  # 2. Slim CLI tarball
  local tar_dir="$staging/tar-cli-${arch}"
  mkdir -p "$tar_dir"
  install -m 0755 "$out_bin" "$tar_dir/hat"
  copy_legal_docs "$tar_dir"
  tar -C "$tar_dir" -czf "$release_dir/hattical-cli-${tag}-linux-${arch}.tar.gz" .

  # 3. Native package staging tree (/usr/bin/hat + /usr/share/doc/hattical)
  local pkg_stage="$staging/pkg-cli-${arch}"
  mkdir -p "$pkg_stage/usr/bin" "$pkg_stage/usr/share/doc/hattical"
  install -m 0755 "$out_bin" "$pkg_stage/usr/bin/hat"
  copy_legal_docs "$pkg_stage/usr/share/doc/hattical"

  local deb_arch rpm_arch
  deb_arch="$(deb_arch_for "$arch")"
  rpm_arch="$(rpm_arch_for "$arch")"

  build_deb_pkg \
    "hattical-cli" \
    "$deb_arch" \
    "" \
    "hattical, hattical-webkit40" \
    "hat" \
    "hattical CLI (hat) — zero-dependency static binary" \
    "$pkg_stage" \
    "$release_dir/hattical-cli_${ver}_${deb_arch}.deb"

  rm -rf "$pkg_stage/DEBIAN"

  build_rpm_pkg \
    "hattical-cli" \
    "$rpm_arch" \
    "" \
    "hattical, hattical-webkit40" \
    "hat" \
    "hattical CLI (hat) — zero-dependency static binary" \
    "$pkg_stage" \
    "/usr/bin/hat\n/usr/share/doc/hattical"
}

package_cli_matrix() {
  for arch in amd64 arm64 armv7 386 riscv64 ppc64le s390x; do
    printf '==> Packaging static CLI for linux/%s\n' "$arch"
    build_cli_for_arch "$arch"
  done
}

build_desktop_variant_docker() {
  local image="$1"
  local webkit_pkg="$2"
  local build_tags="$3"
  local out_file="$4"

  local goroot gomodcache
  goroot="$(go env GOROOT)"
  gomodcache="$(go env GOMODCACHE)"
  local uid gid
  uid="$(id -u)"
  gid="$(id -g)"
  local out_dir
  out_dir="$(dirname "$out_file")"
  local out_name
  out_name="$(basename "$out_file")"
  mkdir -p "$out_dir"

  docker run --rm \
    -v "${goroot}:/usr/local/go:ro" \
    -v "${gomodcache}:/gomodcache:ro" \
    -v "${PWD}:/src:ro" \
    -v "${out_dir}:/out" \
    -e PATH="/usr/local/go/bin:/usr/sbin:/usr/bin:/sbin:/bin" \
    -e HOME="/tmp" \
    -e GOCACHE="/tmp/gocache" \
    -e GOPATH="/tmp/gopath" \
    -e GOMODCACHE="/gomodcache" \
    -e CGO_ENABLED=1 \
    -e DEBIAN_FRONTEND=noninteractive \
    "$image" \
    sh -euxc "
      apt-get update -qq
      apt-get install -y -qq --no-install-recommends ca-certificates gcc libc6-dev pkg-config libgtk-3-dev ${webkit_pkg}
      cd /src
      go build -buildvcs=false -mod=readonly -trimpath -ldflags '-s -w' -tags '${build_tags}' -o '/out/${out_name}' ./cmd/hattical
      chown ${uid}:${gid} '/out/${out_name}'
    "
}

package_full_variant() {
  local arch="$1"
  local variant_suffix="$2"   # "" for webkit41 default, "-webkit40" for legacy webkit40
  local gui_bin="$3"
  local cli_bin="$4"
  local deb_depends="$5"
  local rpm_requires="$6"
  local pkg_name="$7"
  local conflicts="$8"

  local tar_dir="$staging/tar-full-${arch}${variant_suffix}"
  mkdir -p "$tar_dir"
  install -m 0755 "$cli_bin" "$tar_dir/hat"
  install -m 0755 "$gui_bin" "$tar_dir/hattical"
  copy_legal_docs "$tar_dir"
  tar -C "$tar_dir" -czf "$release_dir/hattical-${tag}-linux-${arch}${variant_suffix}.tar.gz" .

  local deb_arch rpm_arch
  deb_arch="$(deb_arch_for "$arch")"
  rpm_arch="$(rpm_arch_for "$arch")"

  local pkg_stage="$staging/pkg-full-${arch}${variant_suffix}"
  mkdir -p "$pkg_stage/usr/bin" "$pkg_stage/usr/share/doc/hattical"
  install -m 0755 "$cli_bin" "$pkg_stage/usr/bin/hat"
  install -m 0755 "$gui_bin" "$pkg_stage/usr/bin/hattical"
  write_desktop_file "$pkg_stage/usr/share/applications/hattical.desktop"
  copy_legal_docs "$pkg_stage/usr/share/doc/hattical"

  local deb_file="$release_dir/${pkg_name}_${ver}_${deb_arch}.deb"
  build_deb_pkg \
    "$pkg_name" \
    "$deb_arch" \
    "$deb_depends" \
    "$conflicts" \
    "hattical, hat" \
    "hattical desktop application and hat CLI" \
    "$pkg_stage" \
    "$deb_file"

  rm -rf "$pkg_stage/DEBIAN"

  build_rpm_pkg \
    "$pkg_name" \
    "$rpm_arch" \
    "$rpm_requires" \
    "$conflicts" \
    "hattical, hat" \
    "hattical desktop application and hat CLI" \
    "$pkg_stage" \
    "/usr/bin/hat\n/usr/bin/hattical\n/usr/share/applications/hattical.desktop\n/usr/share/doc/hattical"
}

package_desktop_host() {
  local arch="${TARGET_ARCH:-$(host_arch)}"
  printf '==> Packaging full desktop + CLI bundles for linux/%s\n' "$arch"

  local cli_bin="$staging/desktop-${arch}/hat"
  mkdir -p "$(dirname "$cli_bin")"
  GOOS=linux GOARCH="$arch" CGO_ENABLED=0 \
    go build -trimpath -ldflags "$cli_ldflags" -o "$cli_bin" ./cmd/hat
  test "$("$cli_bin" version)" = "hattical ${ver}"

  local gui_wk41="$staging/desktop-${arch}/hattical-webkit41"
  local gui_wk40="$staging/desktop-${arch}/hattical-webkit40"

  local used_docker=0
  if [[ "${USE_DOCKER_BOOKWORM:-auto}" != "0" ]] && command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
    go mod download
    local bookworm_img="mirror.gcr.io/library/debian:bookworm"
    if ! docker pull "$bookworm_img" >/dev/null 2>&1; then
      bookworm_img="debian:bookworm"
      docker pull "$bookworm_img" >/dev/null 2>&1 || bookworm_img=""
    fi
    if [[ -n "$bookworm_img" ]]; then
      printf '==> Building WebKitGTK 4.1 & 4.0 desktop binaries in %s (glibc 2.36 baseline)\n' "$bookworm_img"
      build_desktop_variant_docker "$bookworm_img" "libwebkit2gtk-4.1-dev" "desktop,production,webkit2_41" "$gui_wk41"
      build_desktop_variant_docker "$bookworm_img" "libwebkit2gtk-4.0-dev" "desktop,production" "$gui_wk40"
      used_docker=1
    fi
  fi

  if [[ "$used_docker" -eq 0 ]]; then
    printf '==> Building desktop binary directly on host\n'
    if pkg-config --exists webkit2gtk-4.1; then
      GOOS=linux GOARCH="$arch" CGO_ENABLED=1 \
        go build -trimpath -ldflags "-s -w" -tags desktop,production,webkit2_41 -o "$gui_wk41" ./cmd/hattical
    fi
    if pkg-config --exists webkit2gtk-4.0; then
      GOOS=linux GOARCH="$arch" CGO_ENABLED=1 \
        go build -trimpath -ldflags "-s -w" -tags desktop,production -o "$gui_wk40" ./cmd/hattical
    fi
  fi

  if [[ -f "$gui_wk41" ]]; then
    package_full_variant \
      "$arch" \
      "" \
      "$gui_wk41" \
      "$cli_bin" \
      "libgtk-3-0t64 | libgtk-3-0, libwebkit2gtk-4.1-0" \
      "libgtk-3.so.0()(64bit), libwebkit2gtk-4.1.so.0()(64bit)" \
      "hattical" \
      "hattical-cli, hattical-webkit40"
  else
    printf 'Error: WebKitGTK 4.1 desktop binary was not produced for %s\n' "$arch" >&2
    exit 1
  fi

  if [[ -f "$gui_wk40" ]]; then
    package_full_variant \
      "$arch" \
      "-webkit40" \
      "$gui_wk40" \
      "$cli_bin" \
      "libgtk-3-0, libwebkit2gtk-4.0-37" \
      "libgtk-3.so.0()(64bit), libwebkit2gtk-4.0.so.37()(64bit)" \
      "hattical-webkit40" \
      "hattical, hattical-cli"
  fi
}

generate_checksums() {
  (
    cd "$release_dir"
    rm -f SHA256SUMS
    mapfile -t files < <(find . -maxdepth 1 -type f ! -name 'SHA256SUMS' -printf '%f\n' | LC_ALL=C sort)
    if [[ "${#files[@]}" -eq 0 ]]; then
      printf 'No release files found in %s\n' "$release_dir" >&2
      exit 1
    fi
    sha256sum "${files[@]}" > SHA256SUMS
  )
}

case "$scope" in
  cli)
    package_cli_matrix
    ;;
  desktop)
    package_desktop_host
    ;;
  checksums)
    generate_checksums
    ;;
  all)
    package_cli_matrix
    package_desktop_host
    generate_checksums
    ;;
  *)
    printf 'Unknown PACKAGE_SCOPE: %s (expected all, cli, desktop, or checksums)\n' "$scope" >&2
    exit 1
    ;;
esac
