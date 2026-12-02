#!/bin/bash
# regen.sh <framework> <outdir> — regenerate + tidy + sqlc + build both modules,
# printing a compact error report. Designed for the fix-compile loop.
set -u
export PATH=$PATH:~/golang/go/bin:~/go/bin
FW="$1"
OUT="$2"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT" || exit 1

# flip the framework in m.yaml
python3 - "$FW" <<'EOF'
import sys, re
fw = sys.argv[1]
p = "m.yaml"
s = open(p).read()
s2 = re.sub(r"^(  framework:).*$", r"\1 " + fw, s, count=1, flags=re.M)
open(p, "w").write(s2)
EOF

echo "── regenerating ($FW) ──"
go build -o bin/yaml-gen ./cmd/generator || exit 1
rm -rf "$OUT"
./bin/yaml-gen --config m.yaml --generate --output "$OUT" --tidy >/dev/null 2>&1 || { echo "GENERATION FAILED"; ./bin/yaml-gen --config m.yaml --generate --output "$OUT" --post-gen=false 2>&1 | tail -5; exit 1; }

cd "$OUT" || exit 1
( cd shared 2>/dev/null && go mod tidy >/dev/null 2>&1 )
( cd backend 2>/dev/null && go mod tidy >/dev/null 2>&1 )

echo "── shared build ($FW) ──"
( cd shared 2>/dev/null && go build ./... 2>&1 | head -40 )
echo "── backend build ($FW) ──"
( cd backend 2>/dev/null && go build ./... 2>&1 | head -60 )
echo "── done ($FW) ──"
