#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-or-later
# Cross-build gate: build go-commander for every target Go supports.
#
# usage: scripts/crossbuild.sh [packages...]      (default: ./...)
#        TARGETS="linux/arm plan9/386" scripts/crossbuild.sh
#
# Every target from `go tool dist list` is built with CGO_ENABLED=0.
#
#   link     the packages are built, the binaries linked, and `go vet` is run.
#   compile  Go cannot link these targets without a platform SDK (Android NDK,
#            Xcode), and with cgo off it refuses to load a main package or to
#            run vet for them at all. So only the non-main packages are
#            compiled, which is what proves the code builds there.
#
# Exit status is 0 only if every target passes.
set -u

COMPILE_ONLY="android/386 android/amd64 android/arm ios/amd64 ios/arm64"

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root" || exit 1

if [ "$#" -eq 0 ]; then
    set -- ./...
fi

out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT INT TERM

# The non-main packages, found with the host's settings: the set of packages
# is the same for every target, only the files inside them differ.
libs=$(go list -f '{{if ne .Name "main"}}{{.ImportPath}}{{end}}' "$@") || exit 1

total=0
linked=0
compiled=0
failed=0
failures=""

for target in ${TARGETS:-$(go tool dist list)}; do
    goos=${target%/*}
    goarch=${target#*/}
    total=$((total + 1))

    mode=link
    case " $COMPILE_ONLY " in
        *" $target "*) mode=compile ;;
    esac

    bin="$out/$goos-$goarch"
    mkdir -p "$bin"
    log="$out/$goos-$goarch.log"

    if [ "$mode" = link ]; then
        GOOS=$goos GOARCH=$goarch CGO_ENABLED=0 go build -o "$bin/" "$@" >"$log" 2>&1 &&
            GOOS=$goos GOARCH=$goarch CGO_ENABLED=0 go vet "$@" >"$log" 2>&1
        status=$?
    else
        # shellcheck disable=SC2086
        GOOS=$goos GOARCH=$goarch CGO_ENABLED=0 go build $libs >"$log" 2>&1
        status=$?
    fi

    if [ "$status" -eq 0 ]; then
        size=""
        for f in "$bin"/gocmd "$bin"/gocmd.exe; do
            if [ -f "$f" ]; then
                size=$(($(wc -c <"$f") / 1024))K
            fi
        done
        printf 'ok    %-18s %-8s %s\n' "$target" "$mode" "$size"
        if [ "$mode" = link ]; then
            linked=$((linked + 1))
        else
            compiled=$((compiled + 1))
        fi
    else
        printf 'FAIL  %-18s %-8s\n' "$target" "$mode"
        sed 's/^/        /' "$log" | head -20
        failed=$((failed + 1))
        failures="$failures $target"
    fi
    rm -rf "$bin"
done

echo
echo "$total targets: $linked linked, $compiled compile-only, $failed failed"
if [ "$failed" -ne 0 ]; then
    echo "failed:$failures"
    exit 1
fi
