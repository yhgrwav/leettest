#!/bin/sh
# Ground: concurrency — the shell that starts the stand must reap it before
# consuming its summary. Run from the repository root with sh, jq and python3.
set -eu
command -v jq >/dev/null
command -v python3 >/dev/null
fixture=$(mktemp -d)
trap 'rm -rf "$fixture"' EXIT

# Stub builds and all three binaries, not the measurement or its gate. There is
# no socket, real Go invocation or traffic. The stand has a bounded lifetime.
cat >"$fixture/go" <<'PY'
#!/usr/bin/env python3
import json
import os
import shutil
import signal
import sys
import time

tool = os.path.basename(sys.argv[0])
if tool == "go":
    dst = (os.path.join(os.environ["GOBIN"], "ghz") if sys.argv[1] == "install"
           else sys.argv[sys.argv.index("-o") + 1])
    shutil.copy(sys.argv[0], dst)
elif tool == "stand":
    def shutdown(signum, frame):
        time.sleep(0.25)
        print("arrivals 37, answered 35", flush=True)
        sys.exit(int(os.environ["STAND_EXIT"]))

    signal.signal(signal.SIGINT, shutdown)
    signal.alarm(5)
    print("stand on fixture", file=sys.stderr, flush=True)
    if os.getenv("EARLY_EXIT"):
        sys.exit(int(os.environ["STAND_EXIT"]))
    signal.pause()
elif tool == "ghz":
    with open(sys.argv[sys.argv.index("-o") + 1], "w") as out:
        json.dump({"count": 37, "latencyDistribution": [
            {"percentage": p, "latency": 1000000} for p in (50, 90, 99)]}, out)
elif tool == "leettest":
    print(json.dumps({"methods": [{"sent": 37, "latency": {
        p: {"us": 1000} for p in ("p50", "p90", "p99")}}], "outcome": "valid"}))
else:
    sys.exit(2)
PY
chmod +x "$fixture/go"
export PATH="$fixture:$PATH" ACCURACY_ASSERT=1 DELAYS=1ms REPEATS=1

# A successful stand flushes the exact count after taking the signal. Distinct
# answered/arrived counts catch an accidental switch to the wrong field.
failure=0
if ! STAND_EXIT=0 sh test/accuracy/accuracy.sh >"$fixture/good" 2>"$fixture/good.err" ||
   ! awk '$1 == "ghz" || $1 == "leettest" { if ($8 != 37) bad=1; n++ }
          END { exit bad || n != 2 }' "$fixture/good"; then
    cat "$fixture/good" "$fixture/good.err" >&2
    echo "expected both delayed stand counts" >&2
    failure=1
fi

# A failed child can already have printed a perfectly plausible summary.
status=0
STAND_EXIT=23 sh test/accuracy/accuracy.sh >"$fixture/bad" 2>"$fixture/bad.err" || status=$?
if [ "$status" -ne 23 ]; then
    cat "$fixture/bad" "$fixture/bad.err" >&2
    echo "expected stand exit 23, got $status" >&2
    failure=1
fi
# An already-dead stand cannot receive SIGINT, but its own status still wins.
status=0
EARLY_EXIT=1 STAND_EXIT=24 sh test/accuracy/accuracy.sh >"$fixture/early" 2>"$fixture/early.err" || status=$?
if [ "$status" -ne 24 ]; then
    cat "$fixture/early" "$fixture/early.err" >&2
    echo "expected early stand exit 24, got $status" >&2
    failure=1
fi
exit "$failure"
