#!/usr/bin/env bash
set -euo pipefail

GO_VERSION="1.27.4"
GO_ARCHIVE="go${GO_VERSION}.linux-amd64.tar.gz"
GO_URL="https://go.dev/dl/${GO_ARCHIVE}"
GO_SHA256="7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840"

if command -v go >/dev/null 2>&1 && go version | grep -Fq "go${GO_VERSION} "; then
  echo "Go ${GO_VERSION} already installed."
  exit 0
fi

tmp_dir="$(mktemp -d)"
trap 'rm -rf "$tmp_dir"' EXIT

curl --fail --location --retry 3 --output "$tmp_dir/$GO_ARCHIVE" "$GO_URL"
echo "${GO_SHA256}  $tmp_dir/$GO_ARCHIVE" | sha256sum --check -

sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf "$tmp_dir/$GO_ARCHIVE"

go version
test "$(go env GOVERSION)" = "go${GO_VERSION}"
echo "Verified Go ${GO_VERSION} installation."
