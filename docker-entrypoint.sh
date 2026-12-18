#!/bin/sh
set -eu

# A read-only bind of the host root can still expose a usable Docker socket.
if [ "${HOST_ROOT:-}" = /host/root ]; then
    case " $(id -G) " in
        *" 0 "*) echo "Refusing to run Sentinel with group 0. Check JOURNAL_GID." >&2; exit 1 ;;
    esac
    for socket in /run/docker.sock /var/run/docker.sock /host/root/run/docker.sock /host/root/var/run/docker.sock; do
        if [ -S "$socket" ] && [ -w "$socket" ]; then
            echo "Sentinel can access $socket. Check socket permissions and JOURNAL_GID." >&2
            exit 1
        fi
    done
fi

exec "$@"
