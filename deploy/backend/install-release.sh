#!/usr/bin/env bash
set -euo pipefail

root=/opt/goget/backend
release=${1:-}
services=(auth ads search onlineconf gateway)

if (( EUID != 0 )) || (( $# != 1 )) || [[ ! $release =~ ^[0-9a-f]{40}$ ]]; then
    echo "Usage: sudo $0 COMMIT_SHA < release.tar.gz" >&2
    exit 2
fi

target="$root/releases/$release"
staging=$(mktemp -d "$root/releases/.incoming.XXXXXXXX")
trap 'rm -rf -- "$staging"' EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

archive="$staging/release.tar.gz"
cat > "$archive"
mkdir "$staging/bin"
for service in "${services[@]}"; do
    binary="$staging/bin/$service"
    # Stream only the named member, with its path and mode set by this script.
    tar -xOzf "$archive" -- "$service" > "$binary"
    if [[ ! -s $binary ]]; then
        echo "Empty binary: $service" >&2
        exit 1
    fi
    chmod 0755 "$binary"
done
chmod 0755 "$staging/bin"

if [[ -e $target || -L $target ]]; then
    if [[ ! -d $target || -L $target ]]; then
        echo "Invalid existing release directory: $target" >&2
        exit 1
    fi
    for service in "${services[@]}"; do
        if ! cmp -s -- "$staging/bin/$service" "$target/$service"; then
            echo "Existing release $release differs from the submitted build" >&2
            exit 1
        fi
    done
else
    mv -T -- "$staging/bin" "$target"
fi

rm -rf -- "$staging"
trap - EXIT HUP INT TERM
exec "$root/bin/activate.sh" "$release"
