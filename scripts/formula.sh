#!/bin/sh
# Prints the Homebrew formula for the version in dist/ (run scripts/build.sh first).
#   scripts/formula.sh > ../homebrew-tap/Formula/otto.rb
set -eu
cd "$(dirname "$0")/.."
ver=$(cat dist/latest.txt)
sum() { grep "  otto-$1\$" "dist/$ver/checksums.txt" | cut -d' ' -f1; }
base="https://secondbrain.webevolui.com/cli/$ver"
cat <<EOF
class Otto < Formula
  desc "Otto Second Brain in the terminal: notes, tasks and shared texts"
  homepage "https://secondbrain.webevolui.com/cli.html"
  version "${ver#v}"

  on_macos do
    on_arm do
      url "$base/otto-darwin-arm64"
      sha256 "$(sum darwin-arm64)"
    end
    on_intel do
      url "$base/otto-darwin-amd64"
      sha256 "$(sum darwin-amd64)"
    end
  end

  on_linux do
    on_arm do
      url "$base/otto-linux-arm64"
      sha256 "$(sum linux-arm64)"
    end
    on_intel do
      url "$base/otto-linux-amd64"
      sha256 "$(sum linux-amd64)"
    end
  end

  def install
    bin.install Dir["otto-*"].first => "otto"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/otto version")
  end
end
EOF
