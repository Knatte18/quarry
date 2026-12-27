#!/bin/sh
# roundtrip-checkouts.sh runs the internal/engine tests that need a real checkout of another repository,
# each checkout at its pinned commit, and exits with go test's status.
#
# It keeps one clone per repository under ${QUARRY_CHECKOUT_CACHE:-$HOME/.cache/quarry/checkouts},
# clones it when absent, fetches only when the pinned commit is missing, and checks the commit out detached.
# It discards every change and untracked file in those clones, ignored files included,
# so it marks each clone it makes and refuses to run over a repository without that mark.
# Arguments are passed on to go test after its own.
#
# The C#, Python, TypeScript and Rust pins live here, and nowhere else.
# The Loomyard pin is read from loomyardPin in internal/engine/loomyard_test.go,
# since the test itself fails on a checkout at any other commit.
# A test over the Loomyard checkout is selected by "_Loomyard" in its name; one named otherwise is listed in the filter.

set -eu

repo_root=$(cd "$(dirname "$0")/.." && pwd)
cache=${QUARRY_CHECKOUT_CACHE:-$HOME/.cache/quarry/checkouts}
# go test runs in the package directory, so the paths it is given must be absolute.
mkdir -p "$cache"
cache=$(CDPATH='' cd "$cache" && pwd)

csharp_url=https://github.com/JamesNK/Newtonsoft.Json.git
csharp_pin=52fa3aef1f2cadcd3a3f874251eddc98d3efbbaa
python_url=https://github.com/psf/requests.git
python_pin=f361ead047be5cb873174218582f7d8b9fcd9f49
typescript_url=https://github.com/excalidraw/excalidraw.git
typescript_pin=d9c9e1cedb295af1f2357394464c486fd66be23f
rust_url=https://github.com/BurntSushi/ripgrep.git
rust_pin=3e85c6c148fdce38a99ceeb9d2780dc7b03b4a4f
loomyard_url=https://github.com/Knatte18/loomyard.git
loomyard_pin=$(sed -n 's/^const loomyardPin = "\([0-9a-f]*\)"$/\1/p' "$repo_root/internal/engine/loomyard_test.go")
if [ -z "$loomyard_pin" ]; then
	echo "roundtrip-checkouts: no loomyardPin found in internal/engine/loomyard_test.go" >&2
	exit 1
fi

# checkout_pinned_commit leaves the clone at $cache/$1 of URL $2 detached at commit $3,
# fetching only when the commit is missing.
# A full commit id is fetched by itself; an abbreviated one can only be found by fetching every branch and tag.
checkout_pinned_commit() {
	dir=$cache/$1
	if [ ! -d "$dir/.git" ]; then
		git clone --quiet --no-checkout -c quarry.roundtripclone=true "$2" "$dir" >&2
	elif [ "$(git -C "$dir" config --local quarry.roundtripclone)" != true ]; then
		echo "roundtrip-checkouts: $dir is not a clone this script made; move it or change QUARRY_CHECKOUT_CACHE" >&2
		exit 1
	fi
	if ! git -C "$dir" rev-parse --quiet --verify "$3^{commit}" >/dev/null; then
		if [ ${#3} -eq 40 ]; then
			git -C "$dir" fetch --quiet origin "$3" >&2
		else
			git -C "$dir" fetch --quiet --tags origin '+refs/heads/*:refs/remotes/origin/*' >&2
		fi
	fi
	git -C "$dir" checkout --quiet --force --detach "$3" >&2
	git -C "$dir" clean -ffdxq >&2
}

checkout_pinned_commit loomyard "$loomyard_url" "$loomyard_pin"
checkout_pinned_commit newtonsoft.json "$csharp_url" "$csharp_pin"
checkout_pinned_commit requests "$python_url" "$python_pin"
checkout_pinned_commit excalidraw "$typescript_url" "$typescript_pin"
checkout_pinned_commit ripgrep "$rust_url" "$rust_pin"

cd "$repo_root"
exec env \
	LADDER_LOOMYARD_REPO="$cache/loomyard" \
	QUARRY_CSHARP_REPO="$cache/newtonsoft.json" \
	QUARRY_PYTHON_REPO="$cache/requests" \
	QUARRY_TYPESCRIPT_REPO="$cache/excalidraw" \
	QUARRY_RUST_REPO="$cache/ripgrep" \
	go test -json -count=1 ./internal/engine \
	-run '_Loomyard|^TestResolve_TwentyGlyphsUnder150ms$|^TestRoundTrip_(CSharp|Python|TypeScript|Rust)Checkout$' \
	"$@"
