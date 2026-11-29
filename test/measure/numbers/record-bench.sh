#!/bin/sh
# What one Latencies.Record costs, the number pitfalls.md quotes. The pkg/metrics
# benchmarks run as a Linux binary in a container with one core, so the cost is
# the hot path's on the platform the generator is meant for, not on the host.
# BenchmarkLatenciesRecord is one writer; BenchmarkLatenciesRecordParallel puts
# eight writers on the same mutex (GOMAXPROCS=1, so they share the one core).
# Nothing is asserted: it is a measurement.
#
# Needs Docker and Go on the host. Run from the repository root:
#
#   sh test/measure/numbers/record-bench.sh
#
# BENCHTIME (default 2s) and COUNT (default 3) set how long each benchmark runs
# and how many times; the printed ns/op is what the docs cite. The numbers
# printed on the authors' machine, with its config, are in docs/measurements.md.
set -eu

IMAGE=${IMAGE:-debian:stable-slim}
BENCHTIME=${BENCHTIME:-2s}
COUNT=${COUNT:-3}

# Git Bash on Windows: keep it from rewriting the container paths (/m/...).
export MSYS_NO_PATHCONV=1

BIN=$(mktemp -d)
cleanup() { rm -rf "$BIN"; }
trap cleanup EXIT

# The mount path as docker -v wants it on this host; Windows Go would read
# /tmp/... as C:\tmp\... instead of the shell's temp directory.
case "$(uname -s)" in
MINGW* | MSYS*) BIN_MOUNT=$(cygpath -m "$BIN") ;;
*) BIN_MOUNT=$BIN ;;
esac

echo "building the pkg/metrics test binary (linux/amd64)" >&2
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go test -c -o "$BIN_MOUNT/metrics.test" ./pkg/metrics

echo "image $IMAGE, container --cpus 1, GOMAXPROCS=1, benchtime $BENCHTIME, count $COUNT"
docker version --format 'docker server {{.Server.Version}}'
echo
docker run --rm --cpus 1 -e GOMAXPROCS=1 -v "$BIN_MOUNT:/m:ro" "$IMAGE" \
	/m/metrics.test -test.run NONE -test.bench LatenciesRecord -test.benchmem \
	-test.benchtime "$BENCHTIME" -test.count "$COUNT"
