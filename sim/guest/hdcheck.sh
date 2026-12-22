#!/bin/sh
# Runs the owner's check program (app/cmd/hdcheck) in place of the vendor
# application: the automatic part to its end, then once more and killed
# inside check U6, while the waveform plane is hidden, which the program's
# guardian must undo.
echo "hdcheck auto start" > /dev/simd_mark
/sim/fw/hdcheck -auto -quick
echo "hdcheck auto exit $?" > /dev/simd_mark
echo "hdcheck kill start" > /dev/simd_mark
/sim/fw/hdcheck -auto -quick -only U6 2> /tmp/hdcheck.err &
g=$!
n=0
while [ $n -lt 90 ] && ! grep -q 'check U6, plane hidden' /tmp/hdcheck.err; do
	sleep 1
	n=$((n + 1))
done
sleep 1
for p in /proc/[0-9]*; do
	if tr '\0' ' ' < "$p/cmdline" 2>/dev/null | grep -q 'hdcheck -worker'; then
		echo "hdcheck worker killed" > /dev/simd_mark
		kill -9 "${p#/proc/}"
	fi
done
wait "$g"
echo "hdcheck kill exit $?" > /dev/simd_mark
cat /tmp/hdcheck.err
