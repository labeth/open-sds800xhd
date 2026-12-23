# Unit check for the touch interface

**For whoever has an SDS800X HD and wants to.** The people who build this firmware have none. No check is planned and nothing waits for one: the touch layout is proven in the simulator only, is off by default, and does without everything this check could allow. A result is welcome; it is the only thing that can change that.

A small program, `hdcheck`, that you run once on your scope. It answers the open questions of DESIGN.md section 13 (U1 to U10) and checks the zoom split. It has run only in the simulator, never on a scope.

**Time:** about 30 minutes with you at the scope; ten of them are waiting (U8). `-auto` takes a few minutes and asks nothing, but skips the touch and text checks.

## What it does to the scope

- It stops the vendor application and starts the hardware as our app does. The scope is not usable as a scope until you switch it off and on.
- It stores no setting and installs nothing. It writes one result file, to a USB stick, or without one to `/usr/bin/siglent/usr/open/log/` on the scope.
- Besides our app's own start-up it changes only documented display registers. The list, with sources, is in the result. U10 only reads, with our app's own readout. It puts them back after each check and at the end. A second process does it if the program dies or hangs.

## Before you start

- Do steps 1 to 3 of "First contact" in `SAFETY.txt` first, above all the backup.
- You need a root shell on the scope: the serial console. A telnet session is cut when the program starts, which is why the command below runs in the background.
- If our firmware is installed, hold **Acquire** while you switch on. The vendor firmware starts. Otherwise the program refuses to run.
- Have ready: a probe, a ruler in millimetres, a USB stick (FAT).

## Run it

1. Build it: `make hdcheck` in `open-sds800xhd`. Copy `build/hdcheck` to the stick.
2. Put the stick in the scope. In the shell, mount it if it is not (`/dev/sda1` may have another name):

       mkdir -p /tmp/usb; grep /dev/sd /proc/mounts || mount /dev/sda1 /tmp/usb

3. Start it from where the stick is mounted:

       cd /tmp && /tmp/usb/hdcheck </dev/null >/tmp/hdcheck.txt 2>&1 &

4. Follow the screen. Connect the probe (1x) to channel 1 and the probe compensation output, then press **Ready**. Answer with the buttons, or with Run/Stop, Single and Menu if touch does not work.
5. At the end the screen lists the results. Photograph it, wait ten seconds, switch off, take the stick out, switch on.

Only some checks: add for example `-only U1,U2,U3`. These three decide the layout; do them first if time is short.

## What you are asked

| Check | You do | Result |
|---|---|---|
| U1 place of the trace | compare the trace with our grid | pass or fail, position in px |
| U2 804 columns | the same in the narrow grid; watch the change for flicker | pass or fail, width in px |
| U3 cover | look for a trace through the blue field | pass or fail |
| Z zoom split | look between the pink lines | pass or fail, rows |
| U6 software traces | nothing; the screen is redrawn with made-up traces, first with the acquisition stopped, then with it running | share of one core at 25 pictures per second (50 % at most, proposed) and the slow pictures (under 40 ms); a four-channel scope is needed for a full yes |
| U10 long records | nothing; it reads one 10 M record several times | milliseconds per MB, as it is and reduced; milliseconds for one picture; whether the scope's own compressor loses a pulse one sample wide; whether the reduced picture is the record's own ("yes" lets a later version use it; until then the app reads as it does today) |
| U4 touch panel | ten fingers, then lift all; circles; rest; two crossing; three fingers, lift the first one first; three moving fingers, lift one while the marks stand still | contacts, reports per second, jitter, numbers that changed, contacts that never ended, queue overflows and whether the slots could be read again |
| U7 drag | drag the bar | milliseconds from report to picture |
| U5 text | read five lines at 60 cm; measure two bars | smallest size read, px per mm across and down (two figures are on record: 6.65 and 4.61 across) |
| U9 small marks | two tasks without a hint; best done by someone who has not read the design | found or not, seconds |
| U8 resting hand | work normally for ten minutes | contacts, and how many could drag |

"NOT ANSWERED" is a useful result: it means that the scope's own picture and your answer did not settle it.

## The trigger types

Not part of `hdcheck`. The interface offers every type, and most of them have only run in the simulator. With the open firmware's normal interface, channel 1 on the probe compensation output, 500 µs/div, level at half height, Trigger Mode **Normal**:

| Type | Expected |
|---|---|
| Edge, rising and falling | stands still on that edge |
| Pulse width: longer than 100 µs; then shorter than 100 µs | triggers; then does not |
| Interval, its limit set on the web page: longer than 100 µs; then shorter | triggers; then does not |
| Slope, Window, Runt, Nth edge, Dropout | note whether it triggers and where the T stands |
| Pattern, Qualified, Delay | the scope fills in the channel that the trigger watched, high, or another channel as the qualifier. Note whether it triggers |
| Setup/hold, Video, I²C, SPI, UART, CAN, LIN | choosing them must not stop or hang the scope. A signal is needed for more |

After each type go back to Edge: it must trigger again. Write down the type, "triggers", "does not" or "refused", and photograph what is odd.

## If something goes wrong

- The picture hangs: wait two minutes; the second process ends it. Or switch off and on.
- "The open firmware runs": see "Before you start".
- No picture after switching on: `SAFETY.txt`, the ways back.

## What to send back

- `open-captures/hdcheck-<time>.zip` from the stick (with it `hdcheck-stopped.txt`, if there is one),
- the photograph of the last screen, and a photograph of U1 and U2,
- anything you saw that no question asked about.

The file holds the model, hardware and firmware version and the pictures. It does not hold the serial number.

## Cannot be checked safely

The program does not try these, because the specs do not vouch for the write: moving the waveform plane; any width but 804 and 1000; the upper window's pixel (`0x0C7`) with zoom on; the mixer's transparency setting; the trace colours; the touch controller's own settings. The delay of the glass and of the panel's scan is not in U7's figure: only a high-speed camera shows it.
