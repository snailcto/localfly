#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
test_dir="$(mktemp -d -t localfly-native-test)"
trap 'rm -rf "$test_dir"' EXIT
xcrun clang -fobjc-arc -mmacosx-version-min=12.0 -isysroot "$(xcrun --sdk macosx --show-sdk-path)" -framework Cocoa -framework QuartzCore -framework Carbon -framework WebKit -framework UniformTypeIdentifiers scripts/test-native-clipboard.m -o "$test_dir/native-tests"
"$test_dir/native-tests"
