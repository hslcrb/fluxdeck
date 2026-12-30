#!/bin/sh
set -eu
mkdir -p public
cp docs/index.html docs/mark.svg DEVLOG.md public/
git archive --format=zip --prefix=fluxdeck/ HEAD > public/source.zip
printf '/fluxdeck.exe https://github.com/hslcrb/fluxdeck/releases/latest/download/fluxdeck.exe 302\n/SHA256SUMS.txt https://github.com/hslcrb/fluxdeck/releases/latest/download/SHA256SUMS.txt 302\n' > public/_redirects
