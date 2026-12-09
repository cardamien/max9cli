#!/bin/zsh
# Build max9cli.server (macOS universal .mxo) and run its stand-alone core tests.
# Usage: ./build.sh [mac|test|all]   (default all). Outputs land in build/; the .mxo is copied to ../agent/.
# Max SDK: Cycling '74's max-sdk-base. M9C_SDK_BASE points at a checkout; otherwise vendor/max-sdk-base here,
# fetched from GitHub on first build at the pinned commit SDK_COMMIT (gitignored). Either way the checkout
# must be at SDK_COMMIT, or the build stops.
set -euo pipefail

HERE=${0:A:h}
VERSION=0.3.2
SDK_COMMIT=c03a2922a2a8ff149165a1e2ea134e9321d6e202
SDK_BASE=${M9C_SDK_BASE:-$HERE/vendor/max-sdk-base}
if [[ ! -d $SDK_BASE/c74support ]]; then
	echo "fetching max-sdk-base $SDK_COMMIT into $SDK_BASE"
	git init -q "$SDK_BASE"
	git -C "$SDK_BASE" fetch -q --depth 1 https://github.com/Cycling74/max-sdk-base.git $SDK_COMMIT
	git -C "$SDK_BASE" checkout -q FETCH_HEAD
fi
SDK_HEAD=$(git -C "$SDK_BASE" rev-parse HEAD 2>/dev/null || true)
if [[ $SDK_HEAD != $SDK_COMMIT ]]; then
	echo "max-sdk-base at $SDK_BASE is at '${SDK_HEAD:-not a git checkout}', expected $SDK_COMMIT" >&2
	exit 1
fi
SDK=$SDK_BASE/c74support
OUT=$HERE/build
AGENT=${HERE:h}/agent
WARN=(-Wall -Wextra -Wno-cast-function-type-mismatch -Werror=implicit-function-declaration)
mkdir -p $OUT

build_test() {
	clang -std=c11 -g -O1 $WARN -fsanitize=address,undefined -fno-omit-frame-pointer -D_DARWIN_C_SOURCE \
		-o $OUT/core_test $HERE/test/core_test.c $HERE/source/core.c
	mkdir -p $OUT/testrun
	M9C_TEST_DIR=$OUT/testrun $OUT/core_test
	# max9cli.server.c's request chunking, compiled against stand-in Max headers (test/maxstub)
	clang -std=c11 -g -O1 $WARN -Wno-unused-function -Wno-unused-parameter -Wno-unused-value \
		-fsanitize=address,undefined -fno-omit-frame-pointer -D_DARWIN_C_SOURCE -I$HERE/test/maxstub \
		-o $OUT/request_test $HERE/test/request_test.c $HERE/source/core.c
	$OUT/request_test
}

build_mac() {
	local bundle=$OUT/max9cli.server.mxo arch=(-arch arm64 -arch x86_64 -mmacosx-version-min=11.0)
	rm -rf $bundle
	mkdir -p $bundle/Contents/MacOS
	clang -std=c11 -O2 $WARN $arch -D_DARWIN_C_SOURCE -I$SDK/max-includes -bundle \
		$(cat $SDK/max-includes/c74_linker_flags.txt) \
		-o "$bundle/Contents/MacOS/max9cli.server" $HERE/source/max9cli.server.c $HERE/source/core.c
	cat > $bundle/Contents/Info.plist <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>max9cli.server</string>
<key>CFBundleIdentifier</key><string>com.cardamien.max9cli.server</string>
<key>CFBundleName</key><string>max9cli.server</string>
<key>CFBundlePackageType</key><string>iLaX</string>
<key>CFBundleVersion</key><string>$VERSION</string>
<key>CFBundleShortVersionString</key><string>$VERSION</string>
</dict></plist>
EOF
	printf 'iLaX????' > $bundle/Contents/PkgInfo
	codesign --force --sign - $bundle 2>/dev/null
	rm -rf $AGENT/max9cli.server.mxo && cp -R $bundle $AGENT/
	echo "mac:   $bundle -> $AGENT/max9cli.server.mxo"
}

case ${1:-all} in
	mac) build_mac ;;
	test) build_test ;;
	all) build_test && build_mac ;;
	*) echo "usage: $0 [mac|test|all]" >&2; exit 2 ;;
esac
