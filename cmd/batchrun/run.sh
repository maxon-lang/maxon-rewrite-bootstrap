#!/bin/bash
# A batch of minimaxon's test runs, run on the machine of its target. The gate leaves the batch beside this script as one
# archive, stage.tar: cmd/batchrun's binary, the executables of bin/ and the rows of rows/ (an executable of bin/ and its
# worker count), and stamp.txt. The archive is unpacked into a new directory of this machine's own disk, outside the share (the
# share costs time per file, and Spotlight and XProtect look at every file that lands on it), and every row there runs at least
# twice, with a 10 s deadline each; the directory is removed after. What each printed and how it ended goes, with the batch's
# stamp, into one archive for the Windows side to replay, ../../out/<batch>.tar, and a summary to ../../out/<batch>.txt.
# Run it from anywhere: bash run.sh
set -u
here=$(cd "$(dirname "$0")" && pwd)
batch=$(basename "$here")
out="$(cd "$here/../.." && pwd)/out"
mkdir -p "$out"
summary="$out/$batch.txt"
work=$(mktemp -d "${TMPDIR:-/tmp}/minimaxon-$batch.XXXXXX") || exit 1
trap 'rm -rf "$work"' EXIT
if ! tar -xf "$here/stage.tar" -C "$work"; then
  echo "cannot unpack $here/stage.tar into $work" | tee "$summary"
  exit 1
fi
cd "$work" || exit 1
xattr -cr . 2>/dev/null
{
  echo "== machine"; sw_vers 2>/dev/null; uname -a
  echo "== executables that fail codesign"
  if command -v codesign >/dev/null; then
    for f in bin/*; do codesign -v "$f" >/dev/null 2>&1 || { echo "-- $f"; codesign -vvv "$f" 2>&1 | head -5; }; done
  fi
} > "$summary" 2>&1
./batchrun run -deadline 10s -repeat 2 . >> "$summary" 2>&1
echo "batchrun exit $?" >> "$summary"
{
  echo "== every run: its status, and the head of what a run that did not exit 0 printed"
  for f in out/*.status; do
    id=$(basename "$f" .status)
    echo "## $id: $(tr '\n' ' ' < "$f")"
    if [ "$(head -1 "$f")" != "exit 0" ]; then
      echo "-- stdout"; head -20 "out/$id.stdout"
      echo "-- stderr"; head -20 "out/$id.stderr"
      [ -f "out/$id.log" ] && { echo "-- log"; head -40 "out/$id.log"; }
    fi
  done
} >> "$summary" 2>&1
# Written beside the results and renamed over them, so the gate reads all of a batch's results or none.
tar -cf "$out/$batch.tar.part" stamp.txt out && mv -f "$out/$batch.tar.part" "$out/$batch.tar" || exit 1
echo "done: $summary"
