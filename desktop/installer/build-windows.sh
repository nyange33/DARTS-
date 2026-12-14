#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
(cd frontend && npm install && npm run build)
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build \
  -tags production \
  -ldflags "-H windowsgui -s -w" \
  -o installer/potok.exe .
makensis -INPUTCHARSET UTF8 installer/potok.nsi
echo "installer/Potok-Setup.exe"
