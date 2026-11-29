#!/bin/sh
# What Docker Desktop's published-port path adds to latency, against the
# reference stand. One stand container answers immediately; LeetTest runs at
# RATE calls a second twice per repeat — over the Docker network (the stand's
# IP) and through the published port (host.docker.internal:PORT, the Docker
# Desktop proxy). Both generators are the same Linux binary in a four-core
# container, so the path is the only difference. Four cores, not one: with one
# core the generator's own scheduling tail decides p99 and the run is invalid
# (generator_late) — the number would describe the generator, not the path.
# Nothing is asserted: it is a measurement.
#
# Needs Docker Desktop (the published-port path is its proxy) and Go on the
# host. Run from the repository root:
#
#   sh test/measure/numbers/port-forward.sh
#
# Takes about REPEATS x 2 x (RUN_FOR + 10) seconds. The numbers printed on the
# authors' machine, with its config, are in docs/measurements.md.
set -eu

RATE=${RATE:-1000}
RUN_FOR=${RUN_FOR:-20}
REPEATS=${REPEATS:-3}
PORT=${PORT:-50051}
IMAGE=${IMAGE:-debian:stable-slim}
JQ_IMAGE=${JQ_IMAGE:-ghcr.io/jqlang/jq:1.7.1}

# Git Bash on Windows: keep it from rewriting the container paths (/m/...).
export MSYS_NO_PATHCONV=1

NET=leetpf-net
STAND=leetpf-stand
BIN=$(mktemp -d)
WORK=$(mktemp -d)
cleanup() {
	docker rm -f "$STAND" >/dev/null 2>&1 || true
	docker network rm "$NET" >/dev/null 2>&1 || true
	rm -rf "$BIN" "$WORK"
}
trap cleanup EXIT

# The mount path as docker -v wants it on this host. The build outputs use it
# too: MSYS_NO_PATHCONV keeps /tmp/... from being rewritten, and Windows Go
# would read that as C:\tmp\... instead of the shell's temp directory.
case "$(uname -s)" in
MINGW* | MSYS*) BIN_MOUNT=$(cygpath -m "$BIN") ;;
*) BIN_MOUNT=$BIN ;;
esac

echo "building the stand and leettest (linux/amd64)" >&2
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$BIN_MOUNT/stand" ./test/stand/cmd/stand
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$BIN_MOUNT/leettest" ./cmd/leettest

docker network create "$NET" >/dev/null
docker run -d --name "$STAND" --network "$NET" --cpus 4 -p "$PORT:50051" \
	-v "$BIN_MOUNT/stand:/stand:ro" "$IMAGE" /stand -addr 0.0.0.0:50051 >/dev/null

n=0
while ! docker logs "$STAND" 2>&1 | grep -q "^stand on "; do
	n=$((n + 1))
	if [ "$n" -gt 200 ]; then
		echo "the stand did not start" >&2
		exit 1
	fi
	sleep 0.1
done

# The stand's IP, not its name: the embedded DNS can lag a freshly started
# container, and compare-perf addresses the stand by IP for the same reason.
STAND_IP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$STAND")

# json FILE QUERY... runs jq in a container, so the host needs no jq.
json() { f=$1; shift; docker run --rm -i "$JQ_IMAGE" "$@" <"$f"; }

# run LABEL IP PORT writes the config, runs one generator and prints its p99.
run() {
	cat >"$BIN/leettest.yaml" <<EOF
app:
  target:
    ip: $2
    port: $3
  tls: false
  connections: 1

load:
  warmup: 5s
  calls:
    - method: grpc.health.v1.Health/Check
      rps: $RATE
      duration: ${RUN_FOR}s
EOF
	status=0
	docker run --rm --network "$NET" --cpus 4 -e GOMAXPROCS=4 -v "$BIN_MOUNT:/m:ro" "$IMAGE" \
		/m/leettest -c /m/leettest.yaml -output json -plain \
		>"$WORK/$1.json" 2>"$WORK/$1.err" || status=$?
	if ! json "$WORK/$1.json" -e '.methods[0].latency.p99.ns' >/dev/null 2>&1; then
		echo "$1: no report; stderr:" >&2
		cat "$WORK/$1.err" >&2
		return 1
	fi
	ns=$(json "$WORK/$1.json" '.methods[0].latency.p99.ns')
	outcome=$(json "$WORK/$1.json" -r '.outcome')
	printf '%-10s p99 %9.3f ms   outcome %s (exit %d)\n' "$1" \
		"$(awk -v x="$ns" 'BEGIN { printf "%.3f", x / 1e6 }')" "$outcome" "$status"
}

echo "stand: $IMAGE, 4 cores, answers immediately; generators: 4 cores each, one connection"
echo "rate $RATE, ${RUN_FOR}s per run, warmup 5s, $REPEATS repeats, published port $PORT"
docker version --format 'docker server {{.Server.Version}}'
echo
r=1
while [ "$r" -le "$REPEATS" ]; do
	if [ $((r % 2)) -eq 1 ]; then
		run "network$r" "$STAND_IP" 50051
		run "forward$r" host.docker.internal "$PORT"
	else
		run "forward$r" host.docker.internal "$PORT"
		run "network$r" "$STAND_IP" 50051
	fi
	r=$((r + 1))
done
