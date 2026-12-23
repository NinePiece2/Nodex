#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
PROJECT_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)
ENV_FILE="$PROJECT_DIR/.env"
tmp=''
tty_state=''
LC_ALL=C
export LC_ALL
umask 077

cleanup() {
    if [ -n "$tty_state" ]; then
        stty "$tty_state" <&0 || :
    fi
    if [ -n "$tmp" ]; then
        rm -f -- "$tmp"
    fi
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

ask() {
    prompt=$1
    default=$2
    if [ -n "$default" ]; then
        printf '%s [%s]: ' "$prompt" "$default"
    else
        printf '%s: ' "$prompt"
    fi
    if ! IFS= read -r answer; then
        printf '\nSetup cancelled; no configuration was written.\n' >&2
        exit 1
    fi
    if [ -z "$answer" ]; then
        answer=$default
    fi
}

ask_secret() {
    if [ -t 0 ]; then
        tty_state=$(stty -g)
        stty -echo
    fi
    printf '%s: ' "$1"
    if IFS= read -r answer; then
        if [ -n "$tty_state" ]; then
            stty "$tty_state"
            tty_state=''
            printf '\n'
        fi
    else
        printf '\nSetup cancelled; no configuration was written.\n' >&2
        exit 1
    fi
}

valid_text() {
    case "$1" in
        *"'"*|*\\*|' '*|*' ') return 1 ;;
    esac
    if printf '%s' "$1" | grep -q '[^ -~]'; then
        return 1
    fi
    return 0
}

valid_ipv4() {
    printf '%s\n' "$1" | awk -F. '
        NF != 4 { exit 1 }
        {
            for (i = 1; i <= 4; i++) {
                if ($i !~ /^(0|[1-9][0-9]*)$/ || length($i) > 3 || $i + 0 > 255) exit 1
            }
        }'
}

if [ -L "$ENV_FILE" ]; then
    printf 'Refusing to replace a symlink: %s\n' "$ENV_FILE" >&2
    exit 1
fi
had_env=false
if [ -e "$ENV_FILE" ]; then
    if [ ! -f "$ENV_FILE" ]; then
        printf 'Not a regular file: %s\n' "$ENV_FILE" >&2
        exit 1
    fi
    printf 'An .env file already exists. This setup replaces it; existing values are not imported.\n'
    printf 'A private backup will be saved in .local/ before replacement.\n'
    ask 'Continue? (y/N)' 'N'
    case "$answer" in
        y|Y|yes|YES) had_env=true ;;
        *) printf 'Existing configuration left unchanged.\n'; exit 0 ;;
    esac
fi

printf '\nFind the real, stable MAC in the Dell management interface details or on its label.\n'
printf 'Do not generate a different MAC for the adapter.\n'
printf 'The same MAC may be shared by its ports and management interface.\n'
while :; do
    ask 'Switch management MAC (e.g. 00:11:22:33:44:55)' ''
    if printf '%s\n' "$answer" | LC_ALL=C grep -Eq '^([[:xdigit:]]{2}:){5}[[:xdigit:]]{2}$'; then
        device_mac=$answer
        break
    fi
    printf 'Enter six hexadecimal octets separated by colons.\n'
done

while :; do
    ask 'Switch management IPv4 address' ''
    if valid_ipv4 "$answer"; then device_ip=$answer; break; fi
    printf 'Enter a valid IPv4 address.\n'
done
while :; do
    ask 'Switch management IPv4 netmask' '255.255.255.0'
    if valid_ipv4 "$answer"; then device_netmask=$answer; break; fi
    printf 'Enter a valid IPv4 netmask.\n'
done
while :; do
    ask 'Reported device hostname' 'S5048F-ON'
    if valid_text "$answer"; then device_hostname=$answer; break; fi
    printf 'Use printable ASCII without apostrophes, backslashes, or surrounding spaces.\n'
done

printf '\nEnter the UniFi Network controller HTTP inform URL, normally http://<controller>:8080/inform.\n'
while :; do
    ask 'Controller URL' ''
    if valid_text "$answer" && printf '%s\n' "$answer" | LC_ALL=C grep -Eq '^http://(\[[0-9a-fA-F:.]+\]|[a-zA-Z0-9._-]+)(:[0-9]{1,5})?(/[^?#[:space:]]*)?$'; then
        controller_url=$answer
        break
    fi
    printf 'Enter an HTTP URL without credentials, query, fragment, or whitespace.\n'
done

printf '\nFind model and display names at https://tnware.github.io/unifi-controller-api/reference/devices\n'
printf 'Catalogue codes can differ from inform models. ECS-Aggregation uses USWF066.\n'
while :; do
    ask 'UNIFI_MODEL' 'US48PRO'
    if valid_text "$answer"; then unifi_model=$answer; break; fi
    printf 'Use printable ASCII without apostrophes, backslashes, or surrounding spaces.\n'
done
case "$unifi_model" in
    USWF066) display_default='ECS-Aggregation'; version_default='4.0.4.1100' ;;
    US48PRO) display_default='USW-Pro-48-PoE'; version_default='7.6.11.17272' ;;
    *) display_default=''; version_default='' ;;
esac
while :; do
    ask 'UNIFI_MODEL_DISPLAY' "$display_default"
    if [ -n "$answer" ] && valid_text "$answer"; then unifi_display=$answer; break; fi
    printf 'Use printable ASCII without apostrophes, backslashes, or surrounding spaces.\n'
done
printf '\nUNIFI_VERSION is the reported UniFi firmware version, not the Dell firmware.\n'
printf 'Check the real UniFi device version (including its build) or its release notes.\n'
printf 'The USWF066 4.0.4.1100 suggestion is inferred and controller behavior is unverified.\n'
while :; do
    ask 'UNIFI_VERSION' "$version_default"
    if [ -n "$answer" ] && valid_text "$answer"; then unifi_version=$answer; break; fi
    printf 'Use printable ASCII without apostrophes, backslashes, or surrounding spaces.\n'
done

printf '\nUNIFI_KEY is the initial inform key; leave blank for the normal pre-adoption key.\n'
printf 'Existing saved adoption state takes precedence over this setting.\n'
while :; do
    ask_secret 'Custom 32-hex-character UNIFI_KEY (Enter to use default)'
    if [ -z "$answer" ] || printf '%s\n' "$answer" | LC_ALL=C grep -Eq '^[[:xdigit:]]{32}$'; then
        unifi_key=$answer
        break
    fi
    printf 'The key must be empty or exactly 32 hexadecimal characters.\n'
done

printf '\nConfigure a read-only SNMPv2c community on the Dell, restricted to the Nodex source IP.\n'
printf 'See docs/content/configuration.mdx#on-the-switch.\n'
cat <<'EOF'
On the Dell CLI, replace the placeholders with your adapter source IP and private community:
  configure
  ip access-list standard UNIFI-SNMP-RO
   seq 10 permit host <ADAPTER_SOURCE_IP>
   seq 20 deny any
  exit
  snmp-server community <PRIVATE_COMMUNITY> ro UNIFI-SNMP-RO
  end
  write memory
EOF
printf 'SNMPv2c is unencrypted; use a trusted network. Input is hidden when using a terminal.\n'
has_openssl=false
has_base64=false
if command -v openssl >/dev/null 2>&1; then has_openssl=true; fi
if command -v base64 >/dev/null 2>&1 && command -v dd >/dev/null 2>&1 &&
    command -v tr >/dev/null 2>&1 && [ -r /dev/urandom ]; then has_base64=true; fi

generate_community=false
if [ "$has_openssl" = true ] || [ "$has_base64" = true ]; then
    while :; do
        ask 'Generate a random private SNMP community? (y/N)' 'N'
        case "$answer" in
            y|Y|yes|YES) generate_community=true; break ;;
            n|N|no|NO) break ;;
            *) printf 'Enter y or n.\n' ;;
        esac
    done
else
    printf 'No supported community generator is available. Install OpenSSL or base64 (with dd, tr and /dev/urandom).\n'
    printf 'Alternatively, on another trusted system run: openssl rand -hex 10\n'
    printf 'Or run: dd if=/dev/urandom bs=15 count=1 2>/dev/null | base64 | tr "+/" "_-"\n'
    printf 'Check that the result has 20 characters, then enter it below; keep it private.\n'
fi

if [ "$generate_community" = true ]; then
    if [ "$has_openssl" = true ] && [ "$has_base64" = true ]; then
        while :; do
            ask 'Generator (openssl/base64)' 'openssl'
            case "$answer" in
                openssl|base64) generator=$answer; break ;;
                *) printf 'Choose openssl or base64.\n' ;;
            esac
        done
    elif [ "$has_openssl" = true ]; then
        generator=openssl
    else
        generator=base64
    fi
    if [ "$generator" = openssl ]; then
        if ! snmp_community=$(openssl rand -hex 10); then
            printf 'OpenSSL could not generate a community; setup stopped.\n' >&2
            exit 1
        fi
        if ! printf '%s\n' "$snmp_community" | grep -Eq '^[0-9a-fA-F]{20}$'; then
            printf 'OpenSSL returned an invalid community; setup stopped.\n' >&2
            exit 1
        fi
    else
        tmp=$(mktemp "$PROJECT_DIR/.env.setup.XXXXXX")
        if ! dd if=/dev/urandom of="$tmp" bs=15 count=1 2>/dev/null ||
            ! encoded=$(base64 < "$tmp") ||
            ! snmp_community=$(printf '%s' "$encoded" | tr '+/' '_-'); then
            printf 'Base64 community generation failed; setup stopped.\n' >&2
            exit 1
        fi
        if ! printf '%s\n' "$snmp_community" | grep -Eq '^[a-zA-Z0-9_-]{20}$'; then
            printf 'Base64 returned an invalid community; setup stopped.\n' >&2
            exit 1
        fi
    fi
    printf 'Generated using %s. The community will not be displayed; after setup, read it privately from .env and configure the Dell with the same value.\n' "$generator"
else
    while :; do
        ask_secret 'SNMP_COMMUNITY (Enter for synthetic port data)'
        if [ -z "$answer" ]; then
            ask 'Use synthetic data without SNMP? (y/N)' 'N'
            case "$answer" in y|Y|yes|YES) snmp_community=''; break ;; esac
        elif [ "${#answer}" -le 20 ] && valid_text "$answer"; then
            snmp_community=$answer
            break
        else
            printf 'Use at most 20 printable ASCII characters without apostrophes, backslashes, or surrounding spaces.\n'
            printf 'For other existing communities, configure .env manually.\n'
        fi
    done
fi
while :; do
    ask 'SNMP timeout (positive whole seconds, minutes, or hours)' '5s'
    if printf '%s\n' "$answer" | grep -Eq '^[1-9][0-9]*[smh]$' &&
        printf '%s\n' "$answer" | awk '{
            unit = substr($0, length($0))
            number = substr($0, 1, length($0) - 1)
            if (length(number) > 10) exit 1
            limit = unit == "s" ? 9223372036 : unit == "m" ? 153722867 : 2562047
            if (number + 0 > limit) exit 1
        }'; then
        snmp_timeout=$answer
        break
    fi
    printf 'Enter a positive duration such as 5s or 1m.\n'
done

printf '\nUPLINK_PORT is the Dell physical port connected upstream to UniFi (1-54).\n'
printf 'For example, interface 1/51/1 corresponds to port 51.\n'
printf 'Leave it blank if unknown; LLDP alone does not determine the uplink direction.\n'
while :; do
    ask 'UPLINK_PORT (optional)' ''
    case "$answer" in
        '') uplink_port=''; break ;;
        *[!0-9]*) ;;
        *) if [ "$answer" -ge 1 ] 2>/dev/null && [ "$answer" -le 54 ] 2>/dev/null; then uplink_port=$answer; break; fi ;;
    esac
    printf 'Enter a port number from 1 to 54, or leave it blank.\n'
done
while :; do
    ask 'Enable repeated acknowledgement debug logs? (y/N)' 'N'
    case "$answer" in
        y|Y|yes|YES) debug_logs=true; break ;;
        n|N|no|NO) debug_logs=false; break ;;
        *) printf 'Enter y or n.\n' ;;
    esac
done

if [ -z "$tmp" ]; then tmp=$(mktemp "$PROJECT_DIR/.env.setup.XXXXXX"); fi
{
    printf "DEVICE_MAC='%s'\n" "$device_mac"
    printf "DEVICE_IP='%s'\n" "$device_ip"
    printf "DEVICE_NETMASK='%s'\n" "$device_netmask"
    printf "DEVICE_HOSTNAME='%s'\n" "$device_hostname"
    printf "UNIFI_CONTROLLER_URL='%s'\n" "$controller_url"
    printf "UNIFI_MODEL='%s'\n" "$unifi_model"
    printf "UNIFI_MODEL_DISPLAY='%s'\n" "$unifi_display"
    printf "UNIFI_VERSION='%s'\n" "$unifi_version"
    printf "UNIFI_KEY='%s'\n" "$unifi_key"
    printf "SNMP_COMMUNITY='%s'\n" "$snmp_community"
    printf "SNMP_TIMEOUT='%s'\n" "$snmp_timeout"
    printf "UPLINK_PORT='%s'\n" "$uplink_port"
    printf "DEBUG_LOGS='%s'\n" "$debug_logs"
} > "$tmp"

if [ -L "$ENV_FILE" ]; then
    printf 'Refusing to replace a symlink: %s\n' "$ENV_FILE" >&2
    exit 1
fi
if [ "$had_env" = true ]; then
    if [ ! -f "$ENV_FILE" ] || [ -L "$PROJECT_DIR/.local" ]; then
        printf 'Existing configuration or backup directory changed; not replacing .env.\n' >&2
        exit 1
    fi
    mkdir -p "$PROJECT_DIR/.local"
    backup=$(mktemp "$PROJECT_DIR/.local/env-backup.XXXXXX")
    if ! cp "$ENV_FILE" "$backup"; then
        rm -f -- "$backup"
        printf 'Could not back up .env; not replacing it.\n' >&2
        exit 1
    fi
    printf 'Previous configuration saved to %s\n' "$backup"
elif [ -e "$ENV_FILE" ]; then
    printf '.env appeared during setup; not replacing it.\n' >&2
    exit 1
fi
mv "$tmp" "$ENV_FILE"
tmp=''
printf 'Configuration saved to %s with private permissions.\n' "$ENV_FILE"
printf 'Nodex has not been started. Docker and Docker Compose must be installed on the host.\n'
printf 'From %s, start Nodex with: docker compose up -d\n' "$PROJECT_DIR"
