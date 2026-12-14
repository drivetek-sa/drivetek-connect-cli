#!/bin/sh

# Install the Drivetek Connect CLI (drivetek-connect) from the GitHub releases
# of t1nk333r/drivetek-connect-cli, checked against the release's SHA256SUMS.
# Usage: curl -fsSL https://raw.githubusercontent.com/t1nk333r/drivetek-connect-cli/drivetek/get-cli.sh | sh
#
# Options (pass after `sh -s --`, e.g. `... | sh -s -- --version 1.5`):
#   --version <version>  Install a specific release (1.5 or dtc-cli-1.5)
#                        instead of the latest. Can also be set with
#                        DRIVETEK_CONNECT_CLI_VERSION.
#   --path <file>        Install to this exact path.

set -e

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# GitHub repository info. Releases are tagged dtc-cli-X.Y.
REPO="t1nk333r/drivetek-connect-cli"
TAG_PREFIX="dtc-cli-"
CHECKSUMS_ASSET="SHA256SUMS"

# Output helpers
print_status() {
    printf '%b[INFO]%b %s\n' "${GREEN}" "${NC}" "$1"
}

# Warnings and errors go to stderr so they still show up when printed from
# inside a $(...) command substitution.
print_warning() {
    printf '%b[WARN]%b %s\n' "${YELLOW}" "${NC}" "$1" >&2
}

print_error() {
    printf '%b[ERROR]%b %s\n' "${RED}" "${NC}" "$1" >&2
}

# Temporary download directory, removed on exit. A fresh mktemp directory
# avoids clobbering (or following a symlink planted at) a fixed /tmp path.
TMP_DIR=""
cleanup() {
    if [ -n "$TMP_DIR" ]; then
        rm -rf "$TMP_DIR"
    fi
}
trap cleanup EXIT
trap 'exit 1' INT TERM

# Download a URL to a file with curl or wget.
fetch() {
    if command -v curl >/dev/null 2>&1; then
        curl -fsSL "$1" -o "$2"
    else
        wget -q "$1" -O "$2"
    fi
}

# The tag of the latest release, from where GitHub's /releases/latest
# redirects (a plain redirect, not a rate-limited API call).
latest_tag() {
    latest_url="https://github.com/${REPO}/releases/latest"
    if command -v curl >/dev/null 2>&1; then
        effective=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$latest_url" 2>/dev/null || true)
    else
        effective=$(wget -q -S --spider --max-redirect=0 "$latest_url" 2>&1 |
            sed -n 's/^ *[Ll]ocation: *//p' | tr -d '\r' | tail -n 1)
    fi
    case "$effective" in
        */releases/tag/${TAG_PREFIX}*) printf '%s' "${effective##*/releases/tag/}" ;;
        *) return 1 ;;
    esac
}

# sha256 of a file, with whichever tool this system has.
sha256_of() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{print $1}'
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | awk '{print $1}'
    elif command -v sha256 >/dev/null 2>&1; then
        sha256 -q "$1"
    elif command -v openssl >/dev/null 2>&1; then
        openssl dgst -sha256 "$1" | awk '{print $NF}'
    else
        return 1
    fi
}

# Check a downloaded file against the release's SHA256SUMS. Exits unless
# the checksum is listed and matches: nothing unverified is installed.
verify_checksum() {
    checksum_file="$1"
    checksum_asset="$2"
    sums_file="${TMP_DIR}/${CHECKSUMS_ASSET}"

    if ! fetch "${BASE_URL}/${CHECKSUMS_ASSET}" "$sums_file" || [ ! -s "$sums_file" ]; then
        print_error "Failed to download ${BASE_URL}/${CHECKSUMS_ASSET}. Nothing was installed."
        exit 1
    fi

    checksum_expected=$(awk -v f="$checksum_asset" '$2 == f || $2 == "*" f { print tolower($1); exit }' "$sums_file")
    if [ -z "$checksum_expected" ]; then
        print_error "${CHECKSUMS_ASSET} of ${TAG} does not list ${checksum_asset}. Nothing was installed."
        exit 1
    fi

    checksum_actual=$(sha256_of "$checksum_file" || true)
    if [ -z "$checksum_actual" ]; then
        print_error "No sha256 tool found (sha256sum, shasum, sha256 or openssl); cannot verify the download."
        exit 1
    fi

    if [ "$checksum_actual" != "$checksum_expected" ]; then
        print_error "Checksum mismatch for ${checksum_asset}!"
        print_error "  expected: ${checksum_expected}"
        print_error "  got:      ${checksum_actual}"
        print_error "The download may be corrupted or tampered with. Nothing was installed."
        exit 1
    fi

    print_status "Checksum verified (sha256 ${checksum_expected})"
}

# Detect OS and architecture
detect_platform() {
    os=""
    arch=""
    case "$(uname -s)" in
        Linux*) os="linux" ;;
        Darwin*) os="darwin" ;;
        MINGW*|MSYS*|CYGWIN*) os="windows" ;;
        FreeBSD*) os="freebsd" ;;
        *) print_error "Unsupported OS: $(uname -s)"; exit 1 ;;
    esac

    case "$(uname -m)" in
        x86_64|amd64) arch="amd64" ;;
        arm64|aarch64) arch="arm64" ;;
        armv6l)
            if [ "$os" = "linux" ]; then
                arch="arm32v6"
            else
                arch="arm64"
            fi
            ;;
        armv7l)
            if [ "$os" = "linux" ]; then
                arch="arm32"
            else
                arch="arm64"
            fi
            ;;
        riscv64)
            if [ "$os" = "linux" ]; then
                arch="riscv64"
            else
                print_error "RISC-V only supported on Linux"
                exit 1
            fi
            ;;
        *) print_error "Unsupported architecture: $(uname -m)"; exit 1 ;;
    esac

    printf '%s_%s' "$os" "$arch"
}

# Determine installation directory (default fallback)
get_install_dir() {
    case "$PLATFORM" in
        *windows*)
            echo "$HOME/bin"
            ;;
        *)
            # Prefer /usr/local/bin for system-wide installation
            echo "/usr/local/bin"
            ;;
    esac
}

# Parse command line arguments into CUSTOM_PATH and REQUESTED_VERSION.
parse_args() {
    while [ $# -gt 0 ]; do
        case "$1" in
            --path)
                if [ -z "$2" ]; then
                    print_error "--path requires a value"
                    exit 1
                fi
                CUSTOM_PATH="$2"
                shift
                ;;
            --path=*)
                CUSTOM_PATH="${1#--path=}"
                ;;
            --version)
                if [ -z "$2" ]; then
                    print_error "--version requires a value"
                    exit 1
                fi
                REQUESTED_VERSION="$2"
                shift
                ;;
            --version=*)
                REQUESTED_VERSION="${1#--version=}"
                ;;
            *)
                print_warning "Ignoring unknown argument: $1"
                ;;
        esac
        shift
    done
}

# Set TAG, VERSION and BASE_URL for the release to install: the requested
# version, else the latest release.
resolve_release() {
    if [ -n "$REQUESTED_VERSION" ]; then
        VERSION=$(printf '%s' "$REQUESTED_VERSION" | sed "s/^${TAG_PREFIX}//; s/^v//")
        case "$VERSION" in
            ""|*[!0-9A-Za-z.+-]*)
                print_error "Invalid version: ${REQUESTED_VERSION}"
                exit 1
                ;;
        esac
        TAG="${TAG_PREFIX}${VERSION}"
        print_status "Requested version: ${VERSION}"
    else
        if ! TAG=$(latest_tag); then
            print_error "Could not find the latest release of ${REPO}."
            exit 1
        fi
        VERSION="${TAG#"$TAG_PREFIX"}"
        print_status "Latest version: ${VERSION}"
    fi
    BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"
}

# Returns 0 if the directory is an entry in $PATH.
dir_in_path() {
    case ":${PATH}:" in
        *":$1:"*) return 0 ;;
        *) return 1 ;;
    esac
}

# Detect an existing drivetek-connect binary location.
# Tries unprivileged which first, then sudo which (for binaries only visible to root).
# Returns the full path of the binary, or empty string if not found.
detect_existing_binary() {
    existing=""

    # Try unprivileged which first
    existing=$(command -v drivetek-connect 2>/dev/null || true)
    if [ -n "$existing" ]; then
        printf '%s' "$existing"
        return
    fi

    # Try sudo which — some installations land in paths only root can see in $PATH
    if command -v sudo >/dev/null 2>&1; then
        existing=$(sudo which drivetek-connect 2>/dev/null || true)
        if [ -n "$existing" ]; then
            printf '%s' "$existing"
            return
        fi
    fi
}

# Check if we need sudo for installation
needs_sudo() {
    install_dir="$1"
    if [ -w "$install_dir" ] 2>/dev/null; then
        return 1  # No sudo needed
    else
        return 0  # Sudo needed
    fi
}

# Get the appropriate command prefix (sudo or empty)
get_sudo_cmd() {
    install_dir="$1"
    if needs_sudo "$install_dir"; then
        if command -v sudo >/dev/null 2>&1; then
            echo "sudo"
        else
            print_error "Cannot write to ${install_dir} and sudo is not available."
            print_error "Please run this script as root or install sudo."
            exit 1
        fi
    else
        echo ""
    fi
}

# "<uid> <octal mode>" of a path, without following a symlink.
owner_and_mode() {
    case "$(uname -s)" in
        Darwin*|FreeBSD*) stat -f '%u %OLp' "$1" 2>/dev/null ;;
        *) stat -c '%u %a' "$1" 2>/dev/null ;;
    esac
}

# Returns 0 if the folder exists, belongs to root and is not writable by
# its group or others.
root_only_dir() {
    [ -d "$1" ] && [ ! -L "$1" ] || return 1
    om=$(owner_and_mode "$1") || return 1
    om_uid=${om%% *}
    om_mode=${om##* }
    [ "$om_uid" = "0" ] || return 1
    # The last two octal digits are the group's and others' bits; 2 is write.
    om_group=$(printf '%s' "$om_mode" | sed 's/.*\(.\)\(.\)$/\1/')
    om_other=$(printf '%s' "$om_mode" | sed 's/.*\(.\)$/\1/')
    case "$om_group$om_other" in
        *[2367]*) return 1 ;;
    esac
    return 0
}

# On macOS with Homebrew on Intel, /usr/local/bin belongs to the user, so a
# copy there would be theirs to change and `service install` refuses it.
# Prints the folder to install a root-owned copy in instead (linked from
# /usr/local/bin): the first of these whose existing folders above it all
# belong to root and are not writable by group or others.
macos_root_install_dir() {
    for candidate in /usr/local/libexec/drivetek-connect /opt/drivetek-connect/bin; do
        ok=1
        p=$(dirname "$candidate")
        while [ "$p" != "/" ]; do
            if [ -e "$p" ] && ! root_only_dir "$p"; then
                ok=""
                break
            fi
            p=$(dirname "$p")
        done
        if [ -n "$ok" ] && { [ ! -e "$candidate" ] || root_only_dir "$candidate"; }; then
            printf '%s' "$candidate"
            return 0
        fi
    done
    return 1
}

# Restore the default SELinux context on an installed binary.
# The binary is downloaded to /tmp, so it carries a temp-file label
# (e.g. user_tmp_t) that mv preserves; on SELinux-enforcing hosts systemd
# then refuses to execute it (status=203/EXEC).
restore_selinux_context() {
    target="$1"
    sudo_cmd="$2"

    [ -e /sys/fs/selinux/enforce ] || return 0

    restorecon_bin=$(command -v restorecon 2>/dev/null || true)
    if [ -z "$restorecon_bin" ]; then
        for candidate in /usr/sbin/restorecon /sbin/restorecon; do
            if [ -x "$candidate" ]; then
                restorecon_bin="$candidate"
                break
            fi
        done
    fi

    if [ -z "$restorecon_bin" ]; then
        print_warning "SELinux is enabled but restorecon was not found."
        print_warning "If the service fails to start, run: restorecon -v ${target}"
        return 0
    fi

    print_status "Restoring SELinux context on ${target}"
    if ! $sudo_cmd "$restorecon_bin" "$target"; then
        print_warning "Failed to restore SELinux context on ${target}."
        print_warning "If the service fails to start, run: restorecon -v ${target}"
    fi
}

# Download and install drivetek-connect
install_cli() {
    platform="$1"
    install_dir="$2"
    sudo_cmd="$3"
    custom_path="$4"
    asset_name="drivetek-connect_${platform}"
    final_name="drivetek-connect"

    case "$platform" in
        *windows*)
            asset_name="${asset_name}.exe"
            final_name="drivetek-connect.exe"
            ;;
    esac

    download_url="${BASE_URL}/${asset_name}"
    temp_file="${TMP_DIR}/${final_name}"

    # If a custom path is provided, use it directly; otherwise use install_dir/final_name
    if [ -n "$custom_path" ]; then
        final_path="$custom_path"
        install_dir=$(dirname "$final_path")
    else
        final_path="${install_dir}/${final_name}"
    fi

    print_status "Downloading ${download_url}"

    fetch "$download_url" "$temp_file" || download_failed=1
    if [ -n "${download_failed:-}" ] || [ ! -s "$temp_file" ]; then
        print_error "Failed to download ${download_url}"
        print_error "Check that release ${TAG} has a ${asset_name} asset."
        exit 1
    fi

    verify_checksum "$temp_file" "$asset_name"

    # macOS, /usr/local/bin not root's (Homebrew on Intel makes it the
    # user's): install a root-owned copy elsewhere and link it in, so
    # `service install` can use it (it registers the link's target).
    link_path=""
    case "$platform" in
        darwin*)
            if [ -z "$EXPLICIT_PATH" ] && [ "$install_dir" = "/usr/local/bin" ] && ! root_only_dir /usr/local/bin; then
                if root_dir=$(macos_root_install_dir); then
                    link_path="$final_path"
                    install_dir="$root_dir"
                    final_path="${root_dir}/${final_name}"
                    if [ "$(id -u)" != "0" ]; then
                        if ! command -v sudo >/dev/null 2>&1; then
                            print_error "/usr/local/bin is not root's, and installing a root-owned copy in ${root_dir} needs sudo."
                            exit 1
                        fi
                        sudo_cmd="sudo"
                    fi
                    print_status "/usr/local/bin belongs to $(stat -f '%Su' /usr/local/bin 2>/dev/null || printf 'another user'), not root: installing a root-owned copy in ${root_dir}, linked from ${link_path}"
                else
                    print_warning "/usr/local/bin is not root's and no root-owned folder was found for a copy; installing to /usr/local/bin."
                fi
            fi
            ;;
    esac

    # Installing as root (with sudo, or run as root): copy it in owned by
    # root, mode 0755. The downloaded file belongs to whoever ran the script,
    # and a service (`drivetek-connect service install`) runs this binary as
    # root, so a user-owned copy would let that user's code run as root. The
    # services refuse to use one.
    as_root=""
    case "$platform" in
        *windows*) ;;
        *) if [ -n "$sudo_cmd" ] || [ "$(id -u)" = "0" ]; then as_root=1; fi ;;
    esac
    if [ -n "$as_root" ]; then
        case "$platform" in
            darwin*|freebsd*) root_group="wheel" ;;
            *) root_group="root" ;;
        esac
        if [ -n "$sudo_cmd" ]; then
            print_status "Using sudo to install to ${install_dir}"
        fi
        if [ -n "$link_path" ]; then
            # Each missing folder root:wheel 0755, like the file; existing
            # ones (checked by macos_root_install_dir) are left as they are.
            for d in "$(dirname "$(dirname "$install_dir")")" "$(dirname "$install_dir")" "$install_dir"; do
                [ -d "$d" ] || $sudo_cmd install -d -m 0755 -o root -g "$root_group" "$d"
            done
        else
            $sudo_cmd mkdir -p "$install_dir"
        fi
        $sudo_cmd install -m 0755 -o root -g "$root_group" "$temp_file" "$final_path"
        if [ -n "$link_path" ]; then
            # Replaces an older copy at the link's place (as the folder's
            # owner, no sudo needed).
            rm -f "$link_path"
            ln -s "$final_path" "$link_path"
            print_status "Linked ${link_path} -> ${final_path}"
            final_path="$link_path"
            install_dir=$(dirname "$link_path")
        fi
    else
        chmod 0755 "$temp_file"
        mkdir -p "$install_dir"
        mv "$temp_file" "$final_path"
        case "$platform" in
            *windows*)
                print_warning "${final_path} is for your user only. \`drivetek-connect up\` (which runs the tunnel as a"
                print_warning "temporary service) and \`drivetek-connect service install\` need the copy that"
                print_warning "drivetek-connect_windows_installer.msi installs in Program Files; use this one for"
                print_warning "everything else (login, status, ssh), or install the MSI instead."
                ;;
            *)
                print_warning "${final_path} belongs to you, not root: \`drivetek-connect service install\` refuses it."
                print_warning "For a service, install system-wide with: curl -fsSL https://raw.githubusercontent.com/${REPO}/drivetek/get-cli.sh | sudo sh"
                ;;
        esac
    fi

    restore_selinux_context "$final_path" "$sudo_cmd"

    print_status "drivetek-connect installed to ${final_path}"

    # Check if install directory is in PATH
    if ! dir_in_path "$install_dir"; then
        print_warning "Install directory ${install_dir} is not in your PATH."
        print_warning "Add it with:"
        print_warning "  export PATH=\"${install_dir}:\$PATH\""
    fi
}

# Verify installation
verify_installation() {
    install_dir="$1"
    exe_suffix=""

    case "$PLATFORM" in
        *windows*) exe_suffix=".exe" ;;
    esac

    cli_path="${install_dir}/drivetek-connect${exe_suffix}"

    if [ -x "$cli_path" ]; then
        print_status "Installation successful!"
        print_status "drivetek-connect version: $("$cli_path" version 2>/dev/null || printf 'unknown')"
        return 0
    else
        print_error "Installation failed. Binary not found or not executable."
        return 1
    fi
}

# Main function
main() {
    CUSTOM_PATH=""
    REQUESTED_VERSION="${DRIVETEK_CONNECT_CLI_VERSION:-}"
    # --path explicitly overrides everything
    parse_args "$@"
    EXPLICIT_PATH="$CUSTOM_PATH"

    if ! command -v curl >/dev/null 2>&1 && ! command -v wget >/dev/null 2>&1; then
        print_error "Neither curl nor wget is available."
        exit 1
    fi

    if [ -n "$CUSTOM_PATH" ]; then
        print_status "Installing drivetek-connect to ${CUSTOM_PATH}..."
    else
        print_status "Installing drivetek-connect..."
    fi

    resolve_release

    TMP_DIR=$(mktemp -d "${TMPDIR:-/tmp}/drivetek-connect-cli.XXXXXX")

    PLATFORM=$(detect_platform)
    print_status "Detected platform: ${PLATFORM}"

    if [ -n "$CUSTOM_PATH" ]; then
        # --path wins; derive INSTALL_DIR from it
        INSTALL_DIR=$(dirname "$CUSTOM_PATH")
    else
        # Try to find an existing installation so we update the right place
        EXISTING_BINARY=$(detect_existing_binary)
        if [ -n "$EXISTING_BINARY" ]; then
            print_status "Found existing drivetek-connect binary at ${EXISTING_BINARY}"
            CUSTOM_PATH="$EXISTING_BINARY"
            INSTALL_DIR=$(dirname "$EXISTING_BINARY")
            print_status "Will update existing installation at ${INSTALL_DIR}"
        else
            INSTALL_DIR=$(get_install_dir)
        fi
    fi

    print_status "Install directory: ${INSTALL_DIR}"

    # Check if we need sudo
    SUDO_CMD=$(get_sudo_cmd "$INSTALL_DIR")
    if [ -n "$SUDO_CMD" ]; then
        print_status "Root privileges required for installation to ${INSTALL_DIR}"
    fi

    install_cli "$PLATFORM" "$INSTALL_DIR" "$SUDO_CMD" "$CUSTOM_PATH"

    if [ -n "$CUSTOM_PATH" ]; then
        if [ -x "$CUSTOM_PATH" ]; then
            print_status "Installation successful!"
            print_status "drivetek-connect version: $("$CUSTOM_PATH" version 2>/dev/null || printf 'unknown')"
            print_status "drivetek-connect is ready to use!"
        else
            print_error "Installation failed. Binary not found or not executable at ${CUSTOM_PATH}."
            exit 1
        fi
    elif verify_installation "$INSTALL_DIR"; then
        print_status "drivetek-connect is ready to use!"
        print_status "Run 'drivetek-connect --help' to get started."
    else
        exit 1
    fi
}

main "$@"
