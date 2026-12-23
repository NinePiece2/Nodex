#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
PROJECT_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)
ENV_FILE=${1:-"$PROJECT_DIR/.env"}
CR=$(printf '\r')

if [ ! -f "$ENV_FILE" ]; then
    printf 'Missing environment file: %s\nCopy .env.example to .env and configure it first.\n' "$ENV_FILE" >&2
    exit 1
fi

while IFS= read -r line || [ -n "$line" ]; do
    line=${line%"$CR"}
    case "$line" in
        ''|'#'*) continue ;;
        *=*) ;;
        *)
            printf 'Invalid .env line (expected KEY=VALUE): %s\n' "$line" >&2
            exit 1
            ;;
    esac

    key=${line%%=*}
    value=${line#*=}
    case "$key" in
        DEVICE_MAC|DEVICE_IP|DEVICE_NETMASK|DEVICE_HOSTNAME|UNIFI_CONTROLLER_URL|\
        UNIFI_MODEL|UNIFI_MODEL_DISPLAY|UNIFI_VERSION|UNIFI_KEY|STATE_PATH|\
        SNMP_COMMUNITY|SNMP_TIMEOUT|\
        UPLINK_PORT|CHECKIN_INTERVAL|FULL_REPORT_INTERVAL|HTTP_TIMEOUT|DEBUG_LOGS)
            ;;
        SSH_USER|SSH_PASSWORD|SSH_HOST_KEY_SHA256|SSH_TIMEOUT)
            printf 'Ignoring obsolete %s; SSH polling has been removed.\n' "$key" >&2
            continue
            ;;
        *)
            printf 'Unsupported .env key: %s\n' "$key" >&2
            exit 1
            ;;
    esac

    case "$value" in
        \"*\") value=${value#\"}; value=${value%\"} ;;
        \'*\') value=${value#\'}; value=${value%\'} ;;
    esac
    export "$key=$value"
done < "$ENV_FILE"

cd "$PROJECT_DIR"
: "${STATE_PATH:=$PROJECT_DIR/.local/state.json}"
export STATE_PATH

go run ./cmd/adapter
