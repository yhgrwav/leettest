#!/bin/sh
# Measures LeetTest and ghz (synchronous mode, its default) against the reference
# stand holding every answer a constant D, at one rate, and prints one table.
# By default nothing is asserted: it is a measurement. With ACCURACY_ASSERT=1 it
# is the accuracy gate: after the table it checks each (D, repeat) pair, LeetTest
# within ACCURACY_TOLERANCE_MS (2) of ghz at p50, p90 and p99 and LeetTest's count
# within one call of the stand's, lists every miss and exits 1 on any. Run from the repository root; `make
# accuracy` runs it in a golang container, which has the Linux Go toolchain the
# three binaries need. It takes (number of delays) x REPEATS x 2 x (RUN_FOR plus a
# few seconds): 6 to 7 minutes with the defaults.
#
# Every run gets a fresh stand. The stand's own count of arrivals, from its exit
# summary, is the exact number of calls that reached the server; the tool's own
# count is beside it. The order of the two tools alternates with the repeat, so
# neither always runs first.
set -eu

GHZ_VERSION=${GHZ_VERSION:-v0.121.0}
DELAYS=${DELAYS:-"20ms 100ms"}
REPEATS=${REPEATS:-3}
RATE=${RATE:-100}
RUN_FOR=${RUN_FOR:-30}
# ghz's own default; it is written out. At 100 calls a second and 100 ms a call
# about 10 calls are in flight, so 50 workers never limit the rate.
GHZ_C=${GHZ_C:-50}
ACCURACY_ASSERT=${ACCURACY_ASSERT:-}
ACCURACY_TOLERANCE_MS=${ACCURACY_TOLERANCE_MS:-2}

PORT=50051
METHOD=grpc.health.v1.Health/Check
BIN=$(mktemp -d)
WORK=$(mktemp -d)
trap 'rm -rf "$BIN" "$WORK"' EXIT

if ! command -v jq >/dev/null 2>&1; then
	export DEBIAN_FRONTEND=noninteractive
	apt-get -qq update >/dev/null
	apt-get -qq install -y jq >/dev/null
fi

echo "building ghz $GHZ_VERSION, the stand and leettest" >&2
GOBIN=$BIN CGO_ENABLED=0 go install "github.com/bojand/ghz/cmd/ghz@$GHZ_VERSION"
# The mounted checkout belongs to another user, so git refuses its status: no VCS stamp.
CGO_ENABLED=0 go build -buildvcs=false -o "$BIN/stand" ./test/stand/cmd/stand
CGO_ENABLED=0 go build -buildvcs=false -o "$BIN/leettest" ./cmd/leettest

# ms prints nanoseconds as milliseconds with two decimals.
ms() { awk -v ns="$1" 'BEGIN { printf "%.2f", ns / 1e6 }'; }

# stand_start D starts a stand and waits for it to listen; its pid is in $STAND.
stand_start() {
	rm -f "$WORK/arrivals" "$WORK/stand.out" "$WORK/stand.err"
	"$BIN/stand" -addr 127.0.0.1:$PORT -delay "$1" -arrivals "$WORK/arrivals" \
		>"$WORK/stand.out" 2>"$WORK/stand.err" &
	STAND=$!
	n=0
	while ! grep -q "^stand on" "$WORK/stand.err"; do
		n=$((n + 1))
		if [ "$n" -gt 200 ]; then
			echo "the stand did not start" >&2
			exit 1
		fi
		sleep 0.1
	done
}

# Reap the stand in the shell that started it, then read the finished summary.
stand_stop() {
	signal_status=0
	kill -INT "$STAND" || signal_status=$?
	wait "$STAND" || {
		stand_status=$?
		echo "the stand exited with status $stand_status" >&2
		return "$stand_status"
	}
	[ "$signal_status" -eq 0 ] || return "$signal_status"
	arrived=$(sed -n 's/^arrivals \([0-9]*\), answered \([0-9]*\)$/\1/p' "$WORK/stand.out")
}

run_ghz() {
	"$BIN/ghz" --insecure --call "$METHOD" -d '{}' --rps "$RATE" -z "${RUN_FOR}s" -t 5s \
		--duration-stop wait --connections 1 -c "$GHZ_C" -O json -o "$WORK/ghz.json" \
		127.0.0.1:$PORT >/dev/null 2>"$WORK/ghz.err" || {
		cat "$WORK/ghz.err" >&2
		return 1
	}
	count=$(jq '.count' "$WORK/ghz.json")
	for p in 50 90 99; do
		v=$(jq ".latencyDistribution[] | select(.percentage == $p) | .latency" "$WORK/ghz.json")
		eval "p$p=\$(ms \$v)"
	done
}

run_leettest() {
	cat >"$WORK/leettest.yaml" <<EOF
app:
  target:
    ip: 127.0.0.1
    port: $PORT
  tls: false
  connections: 1

load:
  calls:
    - method: $METHOD
      rps: $RATE
      duration: ${RUN_FOR}s
      timeout: 5s
EOF
	# A run that ends invalid exits non-zero and still prints its numbers.
	status=0
	"$BIN/leettest" -c "$WORK/leettest.yaml" -output json >"$WORK/leettest.json" 2>"$WORK/leettest.err" || status=$?
	if ! jq -e '.methods[0].latency.p50.us' "$WORK/leettest.json" >/dev/null 2>&1; then
		cat "$WORK/leettest.err" >&2
		return 1
	fi
	count=$(jq '.methods[0].sent' "$WORK/leettest.json")
	for p in 50 90 99; do
		us=$(jq ".methods[0].latency.p$p.us" "$WORK/leettest.json")
		eval "p$p=\$(ms \$((us * 1000)))"
	done
	outcome=$(jq -r '.outcome' "$WORK/leettest.json")
	note="exit $status, $outcome"
}

row() { # tool D repeat count p50 p90 p99 arrived note
	printf '%-9s %-6s %-6s %6s %9s %9s %9s %9s  %s\n' "$@"
}

measure() { # tool D repeat
	stand_start "$2"
	count=0 p50=0 p90=0 p99=0 note=""
	ok=1
	if [ "$1" = ghz ]; then run_ghz || ok=0; else run_leettest || ok=0; fi
	stand_stop
	if [ "$ok" = 0 ]; then
		row "$1" "$2" "$3" - - - - "${arrived:-?}" "the run failed"
		echo "$1 $2 $3 failed" >>"$WORK/measured"
		return
	fi
	row "$1" "$2" "$3" "$count" "$p50" "$p90" "$p99" "${arrived:-?}" "$note"
	echo "$1 $2 $3 ok $count $p50 $p90 $p99 ${arrived:-?}" >>"$WORK/measured"
}

echo "ghz $GHZ_VERSION, stand delay D, $RATE calls/s for ${RUN_FOR}s, one connection, ghz -c $GHZ_C" >&2
echo
row tool D repeat count p50_ms p90_ms p99_ms at_stand note
for d in $DELAYS; do
	r=1
	while [ "$r" -le "$REPEATS" ]; do
		if [ $((r % 2)) -eq 1 ]; then
			measure ghz "$d" "$r"
			measure leettest "$d" "$r"
		else
			measure leettest "$d" "$r"
			measure ghz "$d" "$r"
		fi
		r=$((r + 1))
	done
done

# The gate: every pair measured, LeetTest beside ghz within the tolerance, and
# LeetTest's count the stand's to one call (a call in flight at the end).
if [ -n "$ACCURACY_ASSERT" ]; then
	if ! awk -v tol="$ACCURACY_TOLERANCE_MS" '
		{ key = $2 " repeat " $3; seen[key] = 1 }
		$4 == "failed" { miss[++n] = $1 " " key ": the run failed"; next }
		$1 == "ghz" { g50[key] = $6; g90[key] = $7; g99[key] = $8; next }
		{
			l50[key] = $6; l90[key] = $7; l99[key] = $8
			if ($9 == "?" || $5 - $9 > 1 || $9 - $5 > 1)
				miss[++n] = "leettest " key ": count " $5 ", the stand " $9
		}
		function off(a, b) { d = a - b; return d < 0 ? -d : d }
		END {
			for (key in seen) {
				if (!(key in g50) || !(key in l50)) continue
				if (off(l50[key], g50[key]) > tol) miss[++n] = key ": p50 leettest " l50[key] " ghz " g50[key]
				if (off(l90[key], g90[key]) > tol) miss[++n] = key ": p90 leettest " l90[key] " ghz " g90[key]
				if (off(l99[key], g99[key]) > tol) miss[++n] = key ": p99 leettest " l99[key] " ghz " g99[key]
			}
			for (i = 1; i <= n; i++) print "accuracy gate: " miss[i] > "/dev/stderr"
			exit n > 0
		}' "$WORK/measured"; then
		echo "accuracy gate: failed, tolerance ${ACCURACY_TOLERANCE_MS} ms" >&2
		exit 1
	fi
	echo "accuracy gate: passed, tolerance ${ACCURACY_TOLERANCE_MS} ms" >&2
fi
