#!/bin/sh
# The curve "generator cores -> delivered RPS": one fixed scenario (RATE calls
# a second, RUN_FOR seconds, CONNECTIONS connections, 5s timeout) against the
# reference stand that answers immediately, at each core count in CORES with
# --cpus pinned and GOMAXPROCS matched, REPEATS times. The stand gets
# STAND_CORES cores; after the curve a control repeats the highest core count
# with CTRL_STAND_CORES cores on the stand: if the delivered rate does not
# grow, the stand was not the limit there (the trick of rps-1core-2026-11-30.txt,
# where more tool cores raised the held rate). Nothing is asserted: it is a
# measurement.
#
# Delivered RPS is counted at the stand, not read from the tool: the first 2s
# from the first arrival and the last whole second are skipped, as in
# compare-perf; delivered = arrivals in that window / its seconds. The tool's
# own report (sent, failed, start lag p99, outcome) is recorded beside it.
# A sampler reads docker stats and the generator cgroup's cpu.stat about once
# a second, and the VM's load average before and after each run.
#
# Needs Docker and Go on the host. Run from the repository root:
#
#   sh test/measure/numbers/multicore.sh
#
# Takes about REPEATS x (len(CORES) + 1) x (RUN_FOR + 10) seconds. The numbers
# printed on the authors' machine, with its config, are in
# docs/measurements.md and docs/ru/limitations.md.
set -eu

RATE=${RATE:-200000}
RUN_FOR=${RUN_FOR:-20}
REPEATS=${REPEATS:-3}
CORES=${CORES:-"1 4 8 12"}
STAND_CORES=${STAND_CORES:-8}
CTRL_STAND_CORES=${CTRL_STAND_CORES:-10}
CONNECTIONS=${CONNECTIONS:-4}
TIMEOUT_S=${TIMEOUT_S:-5}
IMAGE=${IMAGE:-debian:stable-slim}
JQ_IMAGE=${JQ_IMAGE:-ghcr.io/jqlang/jq:1.7.1}

# Git Bash on Windows: keep it from rewriting the container paths (/m/...).
export MSYS_NO_PATHCONV=1

NET=leetmc-net
BIN=$(mktemp -d)
WORK=$(mktemp -d)
cleanup() {
	docker ps -aq --filter "name=leetmc-" | xargs -r docker rm -f >/dev/null 2>&1 || true
	docker network rm "$NET" >/dev/null 2>&1 || true
	rm -rf "$BIN" "$WORK"
}
trap cleanup EXIT

# The mount paths as docker -v wants them on this host; Windows Go would read
# /tmp/... as C:\tmp\... instead of the shell's temp directory.
case "$(uname -s)" in
MINGW* | MSYS*)
	BIN_MOUNT=$(cygpath -m "$BIN")
	WORK_MOUNT=$(cygpath -m "$WORK")
	;;
*)
	BIN_MOUNT=$BIN
	WORK_MOUNT=$WORK
	;;
esac

echo "building the stand and leettest (linux/amd64)" >&2
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$BIN_MOUNT/stand" ./test/stand/cmd/stand
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$BIN_MOUNT/leettest" ./cmd/leettest
docker pull -q "$JQ_IMAGE" >/dev/null

# The start check wants ceil(rps x timeout) + 1 + ceil(rps x ReleaseMargin)
# under the cap; ReleaseMargin is 100ms, so the factor is timeout + 0.1.
MAX_IN_FLIGHT=$(awk -v r="$RATE" -v t="$TIMEOUT_S" 'BEGIN { printf "%d", int(r * (t + 0.1) + 0.999999) + 2 }')

docker network create "$NET" >/dev/null

# json FILE QUERY... runs jq in a container, so the host needs no jq.
json() { f=$1; shift; docker run --rm -i "$JQ_IMAGE" "$@" <"$f"; }

# run_one LABEL CORES STAND_CORES — one stand, one generator, one record line.
run_one() {
	label=$1 cores=$2 sc=$3
	d=$WORK/$label
	mkdir -p "$d"
	stand=leetmc-stand-$label
	gen=leetmc-gen-$label

	docker run -d --name "$stand" --network "$NET" --cpus "$sc" \
		-v "$BIN_MOUNT/stand:/stand:ro" -v "$WORK_MOUNT/$label:/data" "$IMAGE" \
		/stand -addr 0.0.0.0:50051 -delay 0s -arrivals /data/arrivals.txt >/dev/null
	n=0
	while ! docker logs "$stand" 2>&1 | grep -q "^stand on "; do
		n=$((n + 1))
		if [ "$n" -gt 200 ]; then
			echo "$label: the stand did not start" >&2
			exit 1
		fi
		sleep 0.1
	done
	# The stand's IP, not its name: the embedded DNS can lag a fresh container.
	ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$stand")

	cat >"$d/leettest.yaml" <<EOF
app:
  target:
    ip: $ip
    port: 50051
  tls: false
  connections: $CONNECTIONS

load:
  calls:
    - method: grpc.health.v1.Health/Check
      rps: $RATE
      duration: ${RUN_FOR}s
      timeout: ${TIMEOUT_S}s
EOF

	docker exec "$stand" cat /proc/loadavg >"$d/host-before.txt" 2>/dev/null || true

	# Sampler: docker stats of both containers and the generator's cgroup
	# cpu.stat, about once a second, until the generator is done.
	(
		while [ ! -f "$d/done" ]; do
			docker stats --no-stream --format '{{.Name}};{{.CPUPerc}}' "$stand" "$gen" \
				>>"$d/docker-stats.csv" 2>/dev/null || true
			docker exec "$gen" cat /sys/fs/cgroup/cpu.stat 2>/dev/null |
				awk -v t="$(date +%s)" '/^nr_periods/ { p = $2 } /^nr_throttled/ { th = $2 } /^throttled_usec/ { u = $2 } END { if (p != "") print t "," p "," th "," u }' \
					>>"$d/cgroup-cpu.csv" || true
			sleep 1
		done
	) &
	sampler=$!

	status=0
	docker run --rm --name "$gen" --network "$NET" --cpus "$cores" -e GOMAXPROCS="$cores" \
		-v "$BIN_MOUNT:/m:ro" -v "$WORK_MOUNT/$label:/data" "$IMAGE" \
		/m/leettest -c /data/leettest.yaml -output json -plain -max-in-flight "$MAX_IN_FLIGHT" \
		>"$d/report.json" 2>"$d/report.err" || status=$?
	touch "$d/done"
	wait "$sampler" 2>/dev/null || true

	docker exec "$stand" cat /proc/loadavg >"$d/host-after.txt" 2>/dev/null || true
	docker stop "$stand" >/dev/null 2>&1 || true
	docker logs "$stand" >"$d/stand.log" 2>&1 || true
	docker rm "$stand" >/dev/null 2>&1 || true

	# The stand's arrivals: total, skipped head, window delivered, lowest second.
	set -- $(awk '
		{ v = $1 + 0; if (v > max) max = v; s = int(v / 1e9); cnt[s]++; n++ }
		END {
			span = int(max / 1e9)
			w = span - 3
			head = cnt[0] + cnt[1]
			if (w < 1) { printf "%d %d 0 0 0", n, head; exit }
			c = 0; low = -1
			for (s = 2; s < span - 1; s++) {
				c += cnt[s]
				if (low < 0 || cnt[s] < low) low = cnt[s]
			}
			printf "%d %d %.0f %d %d", n, head, c / w, low, w
		}' "$d/arrivals.txt" 2>/dev/null || echo "0 0 0 0 0")
	arrivals=$1 head=$2 delivered=$3 lowest=$4 window=$5

	# "|" joins the fields: unlike tab it is not IFS whitespace, so empty
	# fields (no invalid reasons, exact schedule) keep their place.
	if fields=$(json "$d/report.json" -r '[
			.outcome,
			(.invalid_reasons | join(",")),
			(.generator_limit // "-"),
			(.tail_wait_cause // "-"),
			(.sent | tostring), (.failed | tostring), (.not_sent | tostring),
			((.start_lag.p99.ns // 0) | tostring),
			((.methods[0].rps // 0) | tostring),
			(.schedule.exact | tostring),
			(.schedule.not_exact_reasons | join(","))
		] | join("|")' 2>/dev/null); then
		IFS='|' read -r outcome invalid limit tail sent failed notsent lag_ns tool_rps exact sched <<EOF
$fields
EOF
	else
		outcome=no-report invalid=- limit=- tail=- sent=0 failed=0 notsent=0 lag_ns=0 tool_rps=0 exact=- sched=-
		echo "$label: no parseable report; stderr:" >&2
		cat "$d/report.err" >&2
	fi

	stand_cpu=$(awk -F';' -v n="$stand" '$1 == n { gsub(/%/, "", $2); if ($2 + 0 > m) m = $2 + 0 } END { printf "%.1f", m }' "$d/docker-stats.csv" 2>/dev/null || echo 0)
	gen_cpu=$(awk -F';' -v n="$gen" '$1 == n { gsub(/%/, "", $2); if ($2 + 0 > m) m = $2 + 0 } END { printf "%.1f", m }' "$d/docker-stats.csv" 2>/dev/null || echo 0)
	throttled=$(awk -F',' 'NF == 4 { p = $2; th = $3 } END { if (p > 0) printf "%.3f", th / p; else print "0" }' "$d/cgroup-cpu.csv" 2>/dev/null || echo 0)
	load_before=$(awk '{ print $1 }' "$d/host-before.txt" 2>/dev/null || echo "-")
	load_after=$(awk '{ print $1 }' "$d/host-after.txt" 2>/dev/null || echo "-")

	printf 'run %s cores=%s stand=%s requested=%s delivered=%s window_s=%s lowest_s=%s arrivals=%s head=%s sent=%s failed=%s not_sent=%s lag_p99_ms=%s tool_rps=%s outcome=%s invalid=%s limit=%s tail=%s exact=%s sched=%s stand_cpu_max=%s gen_cpu_max=%s throttled=%s load_before=%s load_after=%s exit=%s\n' \
		"$label" "$cores" "$sc" "$RATE" "$delivered" "$window" "$lowest" "$arrivals" "$head" \
		"$sent" "$failed" "$notsent" \
		"$(awk -v x="$lag_ns" 'BEGIN { printf "%.3f", x / 1e6 }')" "$tool_rps" \
		"$outcome" "${invalid:--}" "${limit:--}" "${tail:--}" "$exact" "${sched:--}" \
		"$stand_cpu" "$gen_cpu" "$throttled" "$load_before" "$load_after" "$status"
	printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$label" "$cores" "$sc" "$delivered" "$outcome" "$status" >>"$WORK/results.tsv"
}

echo "multicore curve: rate $RATE, ${RUN_FOR}s per run, $REPEATS repeats, cores [$CORES], stand $STAND_CORES cores (control $CTRL_STAND_CORES), connections $CONNECTIONS, timeout ${TIMEOUT_S}s, max-in-flight $MAX_IN_FLIGHT"
echo "image $IMAGE; delivered counted at the stand, window = after the first 2s and before the last whole second"
docker version --format 'docker server {{.Server.Version}}'
docker info --format 'VM: NCPU={{.NCPU}} MemTotal={{.MemTotal}}'
echo

r=1
while [ "$r" -le "$REPEATS" ]; do
	for c in $CORES; do
		run_one "c$c-r$r" "$c" "$STAND_CORES"
	done
	r=$((r + 1))
done

# CTRL_STAND_CORES=0 skips the control (a ladder step needs only its own runs).
if [ "$CTRL_STAND_CORES" != "0" ]; then
	maxc=${CORES##* }
	r=1
	while [ "$r" -le "$REPEATS" ]; do
		run_one "ctrl-r$r" "$maxc" "$CTRL_STAND_CORES"
		r=$((r + 1))
	done
fi

echo
# Median of the repeats per point, and how many runs stayed complete.
awk -F'\t' '
	{
		k = $2 "-" $3
		v[k] = v[k] " " $4
		n[k]++
		if ($5 == "complete") ok[k]++
		if (!(k in seen)) { seen[k] = 1; order[++m] = k }
	}
	END {
		for (i = 1; i <= m; i++) {
			k = order[i]
			split(v[k], a, " ")
			# insertion sort of the repeats
			cnt = 0
			for (j in a) if (a[j] != "") cnt++
			for (x = 2; x <= cnt; x++) {
				t = a[x] + 0
				y = x - 1
				while (y >= 1 && a[y] + 0 > t) { a[y + 1] = a[y]; y-- }
				a[y + 1] = t
			}
			med = a[int((cnt + 1) / 2)] + 0
			printf "summary cores-stand=%s delivered_median=%.0f complete=%d/%d\n", k, med, ok[k], n[k]
		}
	}' "$WORK/results.tsv"
