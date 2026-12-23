#!/bin/sh
# guest-boot.sh with the touch layout switched on in the app it starts.
export OPEN_DSO_TOUCH_GUI=1
/sim/fw/extra.sh
echo "launch hook returned $?" > /dev/simd_mark 2>/dev/null
while [ ! -e /sim/fw/stop ]; do sleep 1; done
echo "stop asked by the host" > /dev/simd_mark 2>/dev/null
