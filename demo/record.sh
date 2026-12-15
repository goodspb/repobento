#!/usr/bin/env bash
# Records demo/demo.gif with vhs and ffmpeg (brew install vhs ffmpeg).
# Everything runs in fake home directories under a temporary folder. The
# terminal part comes from demo.tape; vs-code.png, a screenshot of Bob's
# workspace opened in VS Code, is appended as the final scene.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
export DEMO_ROOT=$work/home

mkdir -p "$work/bin"
go build -o "$work/bin/rbo" "$here/../cmd/rbo"
export PATH=$work/bin:$PATH

"$here/setup.sh"
(cd "$work" && vhs "$here/demo.tape")

# Place the screenshot (transparent corners) on the terminal theme's background,
# hold it for four seconds, then build one shared palette for the GIF.
ffmpeg -v error -y -i "$work/terminal.mp4" -loop 1 -t 4 -i "$here/vs-code.png" -filter_complex "
  [0:v]fps=20,setsar=1[term];
  [1:v]scale=1020:-2[shot];
  color=c=0x1e1e2e:s=1100x780:d=4[bg];
  [bg][shot]overlay=(W-w)/2:(H-h)/2,fps=20,setsar=1[code];
  [term][code]concat=n=2:v=1,split[a][b];
  [a]palettegen=stats_mode=full[p];
  [b][p]paletteuse=dither=none" "$here/demo.gif"

echo "Wrote $here/demo.gif"
