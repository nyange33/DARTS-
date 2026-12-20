#!/bin/sh
set -eu
root="$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)"
cd "$root"
(cd site && npm install && npm run build)
(cd desktop/frontend && npm install && npm run build)
cd desktop
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build \
  -tags production \
  -ldflags "-H windowsgui -s -w" \
  -o installer/DARTS.exe .
cd installer
makensis -INPUTCHARSET UTF8 potok.nsi
rm -f DARTS.exe potok.exe
mkdir -p dist
cp DARTS-Setup.exe dist/
cp Прочитай.txt dist/
(cd dist && zip -9 ../DARTS-Setup.zip DARTS-Setup.exe Прочитай.txt)
echo "installer/DARTS-Setup.zip"
