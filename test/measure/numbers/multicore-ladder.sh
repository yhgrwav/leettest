#!/bin/sh
# Per-core capacity ladder: the held rate at 8 and 12 generator cores, by the
# compare-perf row 1 methodology (test/measure/numbers/rps-1core-2026-11-30.txt).
# Each step runs multicore.sh at one rate for one core count, 3 repeats, stand
# 8 cores answering immediately (control 12), connections CONN, timeout 1s,
# cap = ceil(rate x (timeout + 0.1)) + 2 (multicore.sh computes it), 20s. A run
# holds when it is complete (valid) and at least 99.9% of the planned calls of
# the window (first 2s and last whole second skipped) reached the stand; a step
# holds when at least 2 of its 3 runs hold. The per-second smoothness (no second
# below 99%) is recorded too but not used for the verdict: at stand saturation
# it is noise-sensitive and inverts the table (8 > 12). The ladder climbs x1.25
# from an anchor and
# stops at the first step that does not hold; the last held step is the core
# count's capacity. 1 and 4 cores are not re-measured: their held rates
# (35550 and 86750) are cited from rps-1core-2026-11-30.txt. After the ladders,
# a control repeats 12 cores at its highest held rate with the stand on 8
# cores instead of 4: if it still holds, the stand was not the limit.
# Nothing is asserted: it is a measurement.
#
# Needs Docker and Go on the host. Run from the repository root:
#
#   sh test/measure/numbers/multicore-ladder.sh
#
# CONN (default 4) sets connections; D2 (multicore-diag-D2-2026-11-30.txt)
# chose it. Takes about 12 minutes. The numbers printed on the authors'
# machine are in docs/measurements.md and docs/ru/limitations.md.
set -eu

CONN=${CONN:-4}
TIMEOUT_S=${TIMEOUT_S:-1}
REPEATS=3
STAND_CORES=${STAND_CORES:-8}
CTRL_STAND_CORES=${CTRL_STAND_CORES:-12}
HERE=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
WORK=$(mktemp -d)
cleanup() { rm -rf "$WORK"; }
trap cleanup EXIT

# held_count FILE CORE RATE -> "held total" over the curve runs (not ctrl).
# A run holds when it is complete (valid) and delivered >= 99.9% of the rate.
held_count() {
	awk -v c="$2" -v rate="$3" '
		$1 == "run" && $2 ~ ("^c" c "-r") {
			d = 0; o = ""
			for (i = 1; i <= NF; i++) {
				if ($i ~ /^delivered=/) { split($i, a, "="); d = a[2] + 0 }
				if ($i ~ /^outcome=/) { split($i, a, "="); o = a[2] }
			}
			n++
			if (o == "complete" && d >= 0.999 * rate) h++
		}
		END { printf "%d %d", h + 0, n + 0 }' "$1"
}

# ladder CORE ANCHOR... — climb x1.25 (rounded to 50) from the anchors, stop at
# the first not-held step, extend up to 2 extra steps while the last one holds.
ladder() {
	c=$1
	shift
	highest=0
	extra=0
	rates="$*"
	while :; do
		rate=$(echo "$rates" | awk '{ print $1 }')
		[ -n "$rate" ] || break
		rates=$(echo "$rates" | awk '{ $1 = ""; sub(/^ /, ""); print }')
		f=$WORK/c$c-$rate.txt
		RATE=$rate CONNECTIONS=$CONN TIMEOUT_S=$TIMEOUT_S CORES="$c" REPEATS=$REPEATS \
			STAND_CORES=$STAND_CORES CTRL_STAND_CORES=0 \
			sh "$HERE/multicore.sh" >"$f" 2>&1
		cat "$f"
		set -- $(held_count "$f" "$c" "$rate")
		h=$1 n=$2
		echo "step cores=$c rate=$rate held=$h/$n"
		if [ "$h" -ge 2 ]; then
			highest=$rate
			# out of listed rates: extend x1.25 while it holds, at most 2 extra
			if [ -z "$(echo "$rates" | tr -d ' ')" ]; then
				extra=$((extra + 1))
				if [ "$extra" -gt 2 ]; then break; fi
				rates=$(awk -v r="$rate" 'BEGIN { printf "%d", int(r * 1.25 / 50 + 0.5) * 50 }')
			fi
		else
			break
		fi
	done
	echo "highest cores=$c held=$highest"
	eval "HELD_$c=$highest"
}

echo "multicore ladder: connections $CONN, timeout ${TIMEOUT_S}s, stand $STAND_CORES cores, ${REPEATS} repeats, 20s per run, cap=ceil(rate*(timeout+0.1))+2"
echo "held rule: run complete (valid) and >=99.9% of planned window arrivals; step holds at >=2/3"
echo

# Both ladders anchored at 86750 (D2 proved 12 cores hold it 3/3; 4 cores hold
# it per rps-1core, so 8 must too). Starting above a collapse region would
# report "held nothing" and lie; the climb still finds each held ceiling.
ladder 8 86750 108400 135550 169400 211750
ladder 12 86750 108400 135550 169400 211750

echo
# Control: 12 cores at its highest held rate, stand 4 then 8 (multicore.sh runs
# the curve at STAND_CORES and the control at CTRL_STAND_CORES).
if [ "${HELD_12:-0}" -gt 0 ]; then
	echo "control: 12 cores at $HELD_12, stand $STAND_CORES vs $CTRL_STAND_CORES"
	RATE=$HELD_12 CONNECTIONS=$CONN TIMEOUT_S=$TIMEOUT_S CORES="12" REPEATS=$REPEATS \
		STAND_CORES=$STAND_CORES CTRL_STAND_CORES=$CTRL_STAND_CORES \
		sh "$HERE/multicore.sh"
else
	echo "control skipped: 12 cores held nothing"
fi

echo
echo "ladder result: 8 cores held ${HELD_8:-0}, 12 cores held ${HELD_12:-0} (1 core 35550 and 4 cores 86750 cited from rps-1core-2026-11-30.txt)"
