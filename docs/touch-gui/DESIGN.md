# SDS800X HD touch interface: build specification

Status: **frozen**, round 3. This is what gets built. It replaces the proposals of rounds 1 and 2.
**Amended 2026-12-22 after the first slices: section 18 decides, and sentences it replaces are marked "Superseded". Sections 12 and 13 have an update of their own.** **Amended again 2026-12-23 after the second wave: section 19 decides over section 18, section 20 over 19, and section 21 over those; section 23 decides over all of them.**
Nothing here is product code yet, and nothing has run on a real scope. A statement marked **[unit]** is an assumption about the hardware that only a real scope can prove; section 13 lists the checks.

Pictures: `../shots/hd/overview.png` (labelled sheet), `NN_name.png` (1024x600, native), `NN_name_touch.png` (with 9 mm fingers and the touch targets). In this text "(07)" means the picture whose name starts with 07. Older rounds are in `../shots/hd/round1/` and `round2/`.

The pictures use the real tokens, trace engine, decoder, FFT and measurement code on synthetic signals. Control states (counts, the undo list, refusals) are staged, and the SPI and UART setup pictures show an I2C signal.

**If a picture and this text disagree, this text wins.**

**For the owner, two things to know before building starts:**

1. A drag or a pinch changes settings, with rules against stray contacts and with Undo (REQ-DSO-405, REQ-DSO-407).
2. Opening a drawer now squeezes the ten divisions beside it, so nothing is hidden. That needs one of two things to hold on the scope (section 4). If neither does, the scope falls back to showing eight of the ten divisions.

**No unit check is planned** *(2026-12-23)*. The owner has no SDS800X HD. Everything is proven in the simulator; what only a real scope can show stays unproven, every board fact stays false, and the layout stays off by default. Where this text says "the owner's unit check" or "the owner runs", read: whoever has a unit and wants to. Nothing here waits for it (section 22).

## 1. The idea

1. The signal is the control: tap a trace to select it, then drag or pinch it.
2. Settings open beside the plot, never on it, and all ten divisions stay in sight.
3. There is one drawer, always at the right edge beside the knobs. It holds settings, keypad, pickers and lists.
4. There is one dock along the bottom: each channel's settings and readings in a fixed place.
5. Every gesture also has a visible control, and a knob or key where the scope has one.

## 2. The hardware

- **Screen.** 1024x600, about 6.65 px/mm (derived from a 154x86 mm glass, not measured **[unit]**). 7 mm = 47 px, 9 mm = 60 px. *(Superseded 2026-12-22: section 18, D5.)*
- **Touch.** Goodix GT9xx. Our driver follows up to 10 contacts, without pressure or contact size. Real contact count and report rate: **[unit]**.
- **Two layers.** The FPGA draws traces into a 1000x480 plane; our own picture lies over it and is transparent where the traces show. The plane stands at (19,50) in our code **[unit]**. Its trace colours are fixed.
- **Narrow plane.** The register notes say that the maker's firmware draws the same ten divisions in 804 columns while a side menu is open: index `0x0C4` = 804, then 1000 again when it closes (`specs/07-display-and-rendering.md` 3.1). Our code always writes 1000. **[unit]**
- **Controls.** 33 keys and 6 push knobs, all right of the screen, no soft keys. One vertical pair of knobs serves the selected channel.

### Where each of today's functions goes

| Today (tab) | New place |
|---|---|
| TRIG | Trigger drawer (head's trigger cell); type opens a list; page 2 has the type's limits and holdoff |
| CH1-4 | Channel drawer (dock cell), two pages |
| TIME: T/div, position, roll | Time drawer (head's time cell) |
| TIME: zoom | Tools > Zoom, Zoom key, H-scale push |
| ACQ | Acquire drawer (head's memory cell); segments and super-resolution have pages of their own |
| VIEW: X-Y, persistence, marker | Tools > X-Y, Tools > Display |
| VIEW: FFT, spectrogram, Bode, Sound, source | FFT workspace, View |
| MEAS | Readings drawer (dock cell's right half); Measure workspace |
| CURS | Tools > Cursors, Cursors key |
| MATH/REF: maths, references | Tools > Math, Tools > Reference, then a dock cell |
| MATH/REF: mask | Mask workspace |
| BUS: setup, match, stream, eye, visual | Bus drawer, pages 1 and 2 |
| FILE: setup slots, default setup | Tools > Setups (38), Save/Recall key |
| SYS | Tools > System; Auto setup and Picture stand in Tools itself |

A test walks `uimodel/panel/model_rows.go` and fails on any row without a place.

## 3. Frame

```
y   0  Scope Bus FFT Measure Mask | run | trigger | time | memory | Undo           50 px
y  50  |19| plot 1000 x 480; with a drawer 804 x 480 at x 19 | drawer, x 824-1023 |
y 530  | ch 1 | ch 2 | ch 3 | ch 4 | extra cell, if any | Tools                    70 px
```

**Head, left to right**

- **Tabs**, as wide as their word needs, "Measure" the widest. A small arrow in the active tab means that its drawer is closed; tapping the tab brings it back. Closing a channel's drawer returns to the workspace's own drawer.
- **Run cell.** Mark and word: Running, Stopped, Waiting, Busy. The words are neutral in colour; Stopped and Waiting fill the cell (section 24, J2).
- **Trigger cell.** Source, symbol of the type, level, and below "Edge, Auto" or "Pulse width, Normal". It is drawn from the trigger that is set, never from a copy.
- **Time cell**, 142 px. Time/div, and below always the word: "Delay 0 s", "Delay +235 µs".
- **Memory cell.** Sample rate and memory on text line y 16; under them a strip 18 px high at y 23. The strip is a miniature of the real record with the plot's window on it. In Scope it shows the selected channel only; in Bus two lanes. Where a column covers more than half a period it draws an outline, not a block.
- **Undo.** A corner mark says that it can be held.

**Dock**

- Four fixed channel cells. A channel that is off stays in its place, dimmed, with "Tap to switch on". When an extra cell exists, off channels shrink to about 60 px.
- The left half shows the channel's settings, the right half its readings. A small arrow in the selected cell says that a second tap opens its drawer.
- **There are two layouts, chosen by what cells exist, never by a value.**

| Layout | When | Cell | Readings |
|---|---|---|---|
| Wide | the channels that are on have room for 232 px each | 232 | first and second |
| Narrow | four channels and an extra cell | about 186 | first only, plus V/div |

- Each text has one size per layout, wide enough for a sign, five digits, a prefix and the longest unit. A value never changes its own size or the place of its neighbours.
- The first two measurements of a channel are the ones in its dock cell ("places 1 and 2"). Hold a measurement in the Readings drawer to move it to place 1.
- The extra cell holds the workspace's result: cursor difference (30), maths, reference, bus, mask verdict, marker. A result stands there only, not in the drawer too.
- **Range edge: decided.** The edge of a dock cell is plain channel colour. The gauge moved to the channel drawer, with a name: "Range used 40 %" (03). The warning "Clipped" stays in the dock.

### Text sizes

At 600 mm one pixel is 0.86 arc minutes. The usual guide for reading is 16; normal sight ends at about 5.

| Text | Font | Digit or capital, px | Arc min |
|---|---|---|---|
| First reading per channel; bus bytes | m25 | 18 | 15.5 |
| Focus, first reading | m28 | 20 | 17.2 |
| Measure "Now" | m22 | 16 | 13.7 |
| Second reading; V/div and other set values | m20 | 14 | 12.1 |
| Statistics; packet meaning | m16, 16 px sans | 11 | 9.8 |
| Labels, units, tabs, rulers, notices (smallest allowed) | 14 px sans | 10 | 8.6 |

The pictures still draw the packet meaning at 14 px; build it at 16. Notices stay at 14, because their place is 190 px wide.

Labels and rulers miss the guide. They are read with the hand at the screen: at 350 mm they reach 14.8. Whether that is enough on the glass: **[unit]**.

### Target sizes

| Element | px | mm |
|---|---|---|
| Tab / Undo | 64 x 50 / 60 x 50 | 9.6 / 9.0 x 7.5 |
| Dock cell half | about 112 to 120 x 70 | 17 x 10.5 |
| Drawer row; minus and plus | 200 x 61; 50 x 61 | 30 x 9.2; 7.5 x 9.2 |
| Keypad key | 57 wide, 4 px gaps, inside the drawer's margins | 8.6 |
| Grips: channel, level, cursor, zoom, divider | 60 x 60 | 9 x 9 |
| Bus row / Measure row / peak row | 42 / 40 / 36 high | 6.3 / 6.0 / 5.4 |

Every target is at least 47 px in both directions and no two overlap. Two exceptions: list rows are lower, and grips lie over the plot on purpose. Where grips crowd, the nearest one wins.

## 4. The drawer

The drawer is 200 px wide (x 824 to 1023) with an edge of 4 px over its full height. The edge has its owner's colour: channel, trigger, maths, bus. A drawer without an owner (Time, Acquire, Tools, Undo) has the chosen colour.

### One switch: squeezed or still

`touchui.DrawerFit` has two values. It is worked out in one function, `touchui.LayoutOf`, and nothing else in the code asks which one applies. *(Made exact 2026-12-22: `State.Fit` is a wish and an input, the answer is `Frame.Divisions`; section 18, D1.)*

| | `Squeezed` (default) | `Still` (fallback) |
|---|---|---|
| Plot beside the drawer | all ten divisions in 804 columns | the first 804 columns of the 1000; eight divisions |
| Time/div | unchanged | unchanged |
| Hidden time | none | the last two divisions |
| Cut edge | none | dashed edge with "2 div hidden" and an arrow, 118 x 48 px |
| Memory strip | full window | the smaller window, truthfully |
| Pan | not needed | only when the user taps the mark; tapping again pans back *(2026-12-23: `State.Panned`; section 19, E3)* |
| Reference picture | 03 | `fallback_still` |

**Which one applies.** Only the states whose traces the FPGA draws are affected: Scope and Mask with a drawer open. All other states are drawn by software and are always squeezed. *(Superseded 2026-12-22 for light and colour-blind skins: a drawer beside Scope or Mask is squeezed or still in every skin alike; section 18, D1 and D3.)*

1. Check U2 shows that the FPGA draws ten correct divisions in 804 columns: **squeezed, drawn by the FPGA** (`Board.NarrowPlane`).
2. Otherwise, if check U6 shows that software traces are fast enough: **squeezed, drawn by software** (`Board.FastTraces`). Fast enough means: four channels, at least 25 pictures per second on the scope, and no visible drop when a drawer opens. The 25 is this design's proposal, not a measured limit. *(Made exact 2026-12-22: section 13, "Pass limits".)*
3. Otherwise: **still**.

Both layouts are built and tested in either case. The board reports its two facts once at start; there is no build tag and no user setting.

### Rules for every drawer

- **Pages, never scrolling.** The last row has an arrow back, "Page 2 of 5" with the names of what comes next ("Holdoff, coupling"), and an arrow on; from two pages on (section 25, K6). A tap or a vertical swipe turns the page.
- **Way out.** The cross stands at the left of the title, far from Undo. A sub-page has a back arrow there.
- **Fixed order.** A setting keeps its page and its place for every type.
  - Trigger: type, source, slope or pulse, level, mode, actions. Page 2: the type's limits, "Width measured at", holdoff.
  - Bus: protocol, Auto-detect, lines, speed (if any), threshold, numbers. Page 2: the rest.
  - Channel: scale, range used, position, coupling, probe, "Channel off". Page 2 (36): bandwidth, fine steps, invert, zero position, unit, label.
- **Four kinds of control, four looks.**

| Kind | Look |
|---|---|
| Choice | the chosen one has the chosen colour and a cut corner; nothing else has that corner, except the selected channel's number |
| Switch | a slide symbol and the word On or Off; never a cut corner |
| Action | filled, with a line at its foot |
| Removing action | outlined, with words in the error colour |

- A reading that is switched on has a raised dark fill, a 2 px edge and the cut corner instead of the full chosen fill. Its place, 1 or 2, stands in the corner.
- A control that cannot be used keeps its place, greyed, and its reason is on the screen ("Roll needs 50 ms/div or slower"): once for controls that need the same, and dimmer than what can be used.
- **A touch area is its button** and at most 6 px about it. No two have a place in common, and what stands between two rows belongs to neither.
- **Keypad** (04, 12). The unit keys are Enter. It shows the old value and the limits. The sign key is grey for a scale.
- **Undo drawer** (06). A bar "The settings now" separates undone steps (above) from done ones (below). Tapping a step undoes back to there, that step included.
- **Mask drawer** (25 to 27, 40). Channel, tolerance, what happens on a failure, Pause or Continue, Reset counts, Build new, Clear mask. The verdict is in the dock only.
- **Maths.** Operands are "First" and "Second". Operations read "1 + 2", "1 − 2", "2 − 1", "1 × 2" with the real channel numbers.

## 5. The pictures may never show two values for one thing

An instrument that contradicts itself is not believed again. Each rule is a requirement for the build, with the test that holds it. The prototype checks T1 only.

| # | Rule | Test |
|---|---|---|
| T1 | The memory strip's window is exactly the part of the record that the plot shows, in every state, also with `Still` | over all states: strip window equals plotted window, within one strip column |
| T2 | The trigger marker, time zero and every time in a list belong to the record's trigger. Choosing a packet, a cursor or a zoom window moves none of them | choose each packet of a held record: marker's record time and all list times unchanged |
| T3 | One reading has one source. Dock, Measure table, drawer and web view show the same `touchui.Value`; a smaller place only rounds it | collect all values by `ID` from one view: same capture number, and equal after rounding to the coarser one |
| T4 | A reading belongs to the record that is drawn. While waiting or busy, traces and readings dim together | a reading's capture number equals the drawn one, or it is marked stale |
| T5 | The head shows the trigger that is set: type, symbol, source, level and mode | set each type and mode; compare head, drawer and tag |
| T6 | A mark on the plot points along the axis it measures. Rise time: ticks at 10 % and 90 %, a horizontal leader and the time | for each measurement with a mark: axis of mark equals axis of unit |
| T7 | A trace that is On is visible, with trace, grip and dock cell. That holds for references and maths too | switch each on: all three exist |
| T8 | An undo entry names the values that were really set, and undo gives them back | property test: any steps, undo all, redo all: same settings |
| T9 | A word such as "Passing", "24 captures", "Packet 5 of 10" comes from the same state as what it counts | counts compared with the source lists |
| T10 | An answer that cannot be given says so: "– Hz" with the reason if known, never 0 and never the last value | non-periodic, clipped and empty inputs |
| T11 | When the view is cut, the cut is marked | with `Still` and a drawer: mark present and tappable |

## 6. Never erase the signal

- Rulers, tags and texts on the plot have a 1 px outline in the plot colour and **no filled backing**. The trace stays visible between the letters.
- Every result goes to the dock, not onto the plot. The cursor difference is there: "B − A 3.600 µs, 277.8 kHz" (30).
- There is no magnifier. A cursor snaps to an edge near the finger, and Adjust moves it by one pixel a detent (section 24, J4).
- The value of a drag is outlined text just below the moved ground line (02). The head's notice names the change.
- The mask's flag "Failed here" stands left of the failed column, in empty divisions (27).
- A test draws each state with and without texts and counts the trace pixels that disappear. Allowed: those under letters and their outline.

## 7. Notices

All notices use the memory cell's place in the head, two lines; in Focus, which has no memory cell, they stand on the plot under the head and cover no reading. Only one is shown; a refusal replaces an offer, an offer replaces a report.

| Notice | Example | Ends |
|---|---|---|
| Change by touch | "CH2 position / −3.00 to −6.00 V" | after 4 s, or with the next change |
| Refusal | "Level stops at 15.0 V / The range ends there" | with the next input, or after 4 s |
| Offer | "Trigger is set / Tap to run and wait" | when used, or when its state is gone |
| Offer to write over | "Setup 1 is in use / Tap here to replace it" | when used, when its drawer closes or changes, or after 10 s |
| Picture or setup saved (39) | name of the file | after 4 s |
| Saving failed | "No USB stick / Picture not saved" | with the next input, or after 10 s |
| Progress (40) | "38/64, tap: stop" on the mask's own key; not in the head | when done |
| Source changed, level moved | "Level set to 50 % / 6.00 V was off CH2's range" | after 4 s |

When the trigger source changes, the level is kept if it lies inside the new source's screen range. Otherwise it goes to 50 % and the notice says so.

## 8. Touch, undo, knobs

| Gesture | Effect | Visible control | Knob or key |
|---|---|---|---|
| Tap a trace, grip or dock cell | selects the channel; an off channel switches on | dock cell | CH1-CH4 |
| Tap the selected cell again | opens its settings, or its readings | arrow in the cell | CH key again |
| Drag a grip, or the **selected** trace | position | Position | V-position (push: 0) |
| Pinch that starts on a trace | selects and scales that trace | Scale | V-scale (push: fine) |
| Two fingers sideways / pinch sideways | delay / time/div | Time drawer | H-position / H-scale |
| Drag T at the right / at the top | trigger level / position | Trigger, Time | Level (push: 50 %) / H-position |
| Drag a cursor's flag | moves it | Cursors drawer | Adjust (push: next) |
| Drag a list, or tap a row | next or previous | rows | Navigate arrows |
| Drag the pill on the divider | more trace or more list | pill, 40 x 4 px, on the line | none |
| Slide on an underlined value | changes it | minus, plus | Adjust |
| Hold the plot | "cursor, zoom, trigger here" | Tools | Cursors, Zoom |
| Double tap the plot | Focus on or off | Tools > Focus, Leave | none |
| Hold Undo | the list of steps | corner mark | Quick: undo |

**Rules of the recogniser**

- One finger on empty plot, or on a trace that is not selected, moves nothing.
- *(Added 2026-12-22.)* Two fingers change a setting only if they land together and both move: section 18, D2.
- A drag starts after 13 px. What is below that is a tap, or nothing.
- What remains after these rules: a contact that lands on a grip or on the selected trace *and* moves 13 px. The notice and Undo cover it; "Lock touch" in Tools covers the rest.
- The nearest grip wins. Grips are free of the 10 px dead edge that applies to the plot.
- *(Added 2026-12-23.)* What a finger is on is settled when it lands. Nothing that moves under it later takes it away. A mark that can only be tapped makes room for a grip: section 19, E2.
- Three or more contacts cancel what is under way, restore the value and ignore touch for 300 ms.
- Buttons act on release; sliding off cancels.
- Double tap: 400 ms and 40 px. Hold: 600 ms.
- Snap, when two edges lie together: the selected channel's edge wins. "Snap to edges" in the Cursors drawer switches it off.

**Undo.** One gesture is one step. Turns of one knob within 600 ms are one step.

| Comes back | Does not |
|---|---|
| settings; a cleared mask or reference; Auto setup and Default setup, one step each | captures, statistics and counts, files |

### Knob marks

A small knob with a notch stands on every value that a knob turns now. **It has no letter.** "A" means cursor A and nothing else; references are R1 and R2.

| Mark | Knob |
|---|---|
| knob with arrows up and down | vertical: scale, position; also the Level knob |
| knob with arrows left and right | horizontal: time/div, delay, span, zoom |
| knob without arrows | Adjust |

Adjust's mark stands on one control of the open drawer: a number, a choice, a switch, a key, a link or the page row. A tap on another value moves it there; a push of Adjust moves it to the next control. A turn changes a number or a choice, switches, does what a key does (once a turn), opens a link or turns the page. So nothing needs a finger.

| Where | Vertical | Horizontal | Adjust |
|---|---|---|---|
| Scope, Focus | selected channel | time/div, delay | the marked value in an open drawer, else nothing |
| Bus | selected channel | time/div, delay | packet; with setup open the threshold (UART: speed) |
| FFT | selected channel | span, centre | marker, from peak to peak |
| Measure | selected channel | time/div, delay | chosen row |
| Mask | tested channel | time/div, delay | tolerance |
| Zoom | selected channel | zoom window's scale and place | nothing |
| Cursors | selected channel | time/div, delay | the active cursor; its flag carries the mark |

## 9. Workspaces

| State | Plot | Drawn by |
|---|---|---|
| Scope | 1000x480 | FPGA |
| Scope, Mask with drawer | 804x480 | section 4 |
| Zoom (28) | overview 104 rows, strip 48, zoom 328 | software |
| Bus (17 to 22, 41) | trace 160, bytes 48, list 272 | software |
| Measure (23, 37) | trace 188, table 292 | software |
| FFT (24) | time and spectrum, 804 wide | software |
| Focus (31), Print (32) | 1005x550 | software |
| any state in a light skin | as above | software, because the plane's colours are fixed |
| *(added 2026-12-22)* any state in a Dark room or colour-blind skin | as above | software, for the same reason; the place is that of every other skin (section 18, D3) |

- **Bus.** Packet, bytes and trace are one selection. The chosen packet has its actions in its row, as near the middle as the list's ends allow: a list that is long enough is always full. A finger can look through the list without choosing. On the trace, what lies outside the packet steps back. Buttons say what they match: "Trigger on W 50 00 20", "Trigger on no answer". "Next like this" is always the rightmost; a second trigger choice goes to its left. An acknowledged byte has a tick, a missing answer a red N. "1 error" is a text; "Errors only" is a switch of its own. A condition that the trigger cannot do is a grey button with the reason. If T is off the plot, it stands at the edge with an arrow.
- **Measure.** "Row 3 of 11", "24 captures". Columns: Now, Mean, Minimum, Maximum, Deviation. The chosen row has Remove; "Reset statistics" clears the figures. No limit on rows.
- **Measure, Add** (37). The Readings drawer opens beside the table. The history bar and the keys Remove and "Reset statistics" give way; all five figures stay.
- **FFT.** Peaks are H1, H2 ... for harmonics and S1 for others. The dock gives the marker's relative and absolute level.
- **Mask.** None, building ("38/64, tap: stop"), testing, stopped. The excursion is drawn in the foreground colour on a red column.
- **Cursors.** Flags at the bottom, away from T. Snap is a switch.
- **Zoom.** Minus, factor, plus and Off between the plots, with the drawer's own steppers. The window's drag area is never under 60 px.
- **Focus.** First reading 20 px, run state as a word, knob marks, trigger, time and Undo stay. Peak to peak does not fit; reading 1 can be any measurement. *(2026-12-23: the keys at the right are Leave, Picture, Undo, in this order; picture 31 shows them as Undo, Picture, Leave. Section 19, E1.)*
- **First run** (33). In the empty plot, centred: "No signal yet", "Connect a probe to channel 1, then", and Auto setup, 200x56 px. It goes with the first signal.
- **Old data** (34, 35). While waiting or busy, traces and readings dim together.

## 10. Words

One spelling per thing, on the screen, in the web view and in the code's texts.

| Use | Not |
|---|---|
| Peak-peak (in the dock behind a value: pp) | Pk-pk, P-P |
| Rise time, Minimum, Maximum | Rise (the pictures 23 and 37 still have it on the plot), Least, Most |
| Pulse width | Width (alone) |
| Trigger level; Width measured at | Level (alone) for the second one |
| Reset statistics (Measure), Reset counts (Mask) | Reset 24, Zero counts |
| Pause, Continue | Test on |
| Row 3 of 11; Packet 5 of 10 (always: the chosen one, of all) | 6 of 11 for rows shown |
| Averages (Average mode) | Averages: Average only |
| No answer | NACK, except as the N in the byte lane |
| Page 1 of 2, with an arrow each way | More, Back |
| Auto setup, Default setup | Autoset, Reset |

Numbers use a real minus sign (−), a space before the unit, and a point for decimals.

## 11. Looks

- **Channel colour means the channel, nothing else.** Channel 3 is cyan on this scope, as its hardware draws it. The bus takes the blue.
- **The skin owns its chosen colour**: steel at night, brass in Birch, copper in Copper. It is muted: 26 to 60 % of the foreground's luminance.
- **Everything you can drag** has the same angled outline.
- **All colours are tokens.** No drawing code names a colour.
- Icons have 2 px lines. Trigger types and tools have an icon each (08, 14).

### Tokens to add or change, for the touch layout only

These values passed the floors below. They must not change the small scopes' colours (slice 6 says how).

| Token | Leaf Night | Leaf Day | Leaf Contrast | Birch Night | Copper Night |
|---|---|---|---|---|---|
| `chosen` (new) | 7c92a8 | 44627f | b8cfe4 | b08d57 | c27c4c |
| `chosen-ink` (new) | 060b11 | ffffff | 000000 | 15100c | 120c08 |
| `action` (new) | 2c3e4c | c3d0db | 2e3a44 | 46382a | 44464e |
| `err-text` (new) | ff7468 | b80008 | ff7c68 | ff7c70 | ff8478 |
| `err`, `dec-bad` | fe0c18 | ea0008 | fe0c18 | fe0c18 | fe0c18 |
| `trigger` | ce902a | 681400 | ce902a | ce902a | ce902a |
| `trig-level` | 7a5520 | b08a80 | a3672a | 6a4b1c | 7a5520 |
| `accent` | eef2ff | 10204a | ffffff | f4eef6 | eef2ff |
| `accent-ink` | 060b11 | ffffff | 000000 | 211c18 | 0a0a0a |
| `ref` | aebccb | 66737f | c8d4e0 | c4b9a8 | aeb4bd |

Day also changes the channels, which only software traces can show: channel 1 8a6a00, channel 2 b0128c, channel 3 007aa0, channel 4 1f7a2a, bus 0a5cc0; `slot-empty` 7b8997. The exact list is `hdOver` in `render/hdproto_schemes_test.go`.

The product has 5 schemes, 4 modes and a colour-blind variant of each: 40 skins. **Only the five in the table are designed.** Slice 6 must find values for the other 35 and hold them to the same floors.

### Floors, tested for every skin

Colour distance is the straight distance in OKLab, times 100. Contrast is the WCAG ratio.

| What | At least |
|---|---|
| trigger, error and accent: from each other and from all four channels | distance 20; in Dark room 14 for the trigger, whose amber is near all that is dim |
| hue of the trigger | amber to dark brown in every skin; only Dark room for colour-blind eyes has another, where no amber is far enough from its red and orange channels |
| an old trace on the plot | contrast 3; 4.5 in High contrast |
| a channel's digit on dock and drawer | contrast 4.5 |
| channel from channel | distance 12, and the number is always beside the colour |
| the same, in the colour-blind variants, seen with simulated colour blindness (red, green, blue) | distance 15, and a letter or shape |
| stale value on its ground | contrast 4.5 |
| "Off" and an off channel's digit | contrast 3 |
| dim text in dock and drawer; words in the error colour; trigger on the plot; ink on the chosen and action fills | contrast 4.5 |
| chosen fill on the drawer; error mark on its ground | contrast 3 |
| action fill on the drawer | contrast 1.25, plus the foot line |

**Two floors are lower than the review asked, on purpose:**

- *Channel from channel.* The channel colours are the FPGA's and the family's. Their closest pairs are 17.5 at night, 17.1 in Contrast and 12.9 in Day.
- *Colour-blind.* With the fixed channel colours the closest pair falls to between 1 and 6 when colour blindness is simulated. A set of its own reaches about 16 on dark and 21 on light, so 20 for all pairs cannot be promised. Starting values, dark: channels ffff23, 4b92fe, e8b8e3, 22938f, trigger ea4400, error ffa453, accent ffffff. Light: 8f422c, 0739ff, 410984, 389ec9, trigger 470900, error db7e00, accent 000000. **These sets need software-drawn traces.**

### Is the signal the brightest thing?

Counted by `tools/saturation.py`: *coloured* pixels (spread of R, G, B at least 90), and *bright* pixels (luminance above 0.3, white included). "Else" is head, dock, drawer, tags and lists. A ratio above 1 means the plot wins.

| Picture | Coloured: plot / else | Ratio | Bright: plot / else | Ratio |
|---|---|---|---|---|
| Scope at rest | 18,530 / 6,285 | 2.95 | 18,262 / 13,136 | 1.39 |
| Channel drawer | 16,131 / 9,229 | 1.75 | 15,963 / 19,722 | 0.81 |
| Readings drawer | 16,131 / 8,661 | 1.86 | 15,963 / 19,806 | 0.81 |
| Trigger drawer | 16,131 / 8,896 | 1.81 | 15,963 / 19,018 | 0.84 |
| Time drawer | 16,131 / 6,285 | 2.57 | 15,963 / 16,433 | 0.97 |
| Bus | 7,578 / 4,879 | 1.55 | 6,993 / 26,204 | 0.27 |
| Bus, error packet | 4,058 / 4,912 | 0.83 | 3,124 / 24,252 | 0.13 |
| Measure | 9,493 / 8,552 | 1.11 | 9,545 / 30,062 | 0.32 |
| FFT | 7,354 / 5,599 | 1.31 | 9,286 / 17,368 | 0.53 |
| Mask, failed | 11,594 / 5,418 | 2.14 | 7,734 / 13,868 | 0.56 |
| Zoom | 15,468 / 6,285 | 2.46 | 16,704 / 14,532 | 1.15 |
| Cursors, drawer open | 15,875 / 6,473 | 2.45 | 17,840 / 15,632 | 1.14 |
| Cursors, drawer closed | 18,260 / 6,285 | 2.91 | 19,933 / 12,289 | 1.62 |
| Focus | 22,143 / 2,195 | 10.09 | 21,837 / 7,684 | 2.84 |
| Busy | 882 / 6,285 | 0.14 | 1,104 / 10,532 | 0.10 |
| Refusal | 2,043 / 7,707 | 0.27 | 1,721 / 16,447 | 0.10 |
| Channel drawer, Day | 15,602 / 8,039 | 1.94 | - | - |
| Channel drawer, Contrast | 16,168 / 9,273 | 1.74 | 16,066 / 28,915 | 0.56 |
| Channel drawer, Birch | 15,752 / 9,197 | 1.71 | 15,052 / 19,285 | 0.78 |
| Channel drawer, Copper | 14,870 / 13,628 | 1.09 | 15,998 / 20,619 | 0.78 |

What the numbers say:

- In **colour**, the plot wins in every state in this table except the error packet, Busy and the refusal.
- In **bright pixels**, the plot wins in Scope without a drawer, Zoom, cursors and Focus. **With a settings drawer open it does not**: 0.81 in the channel drawer. Round 2 had 0.61 there, so the muted chosen state closed about half of the gap. What remains is mostly white text, which has to be read.
- In Bus, Measure, FFT and Mask, text outweighs trace too. In Bus and Measure the list is the content.
- In Busy and in a refusal the traces are old and dimmed on purpose.
- In Day the background itself is bright, so the bright count means nothing there.

## 12. Build plan

Builders are fresh agents who know only this document and the repositories.

### Ground rules

- **Base.** Branch from the newest integrated line. On 2026-12-22 that was `release-main-candidate` in `open-dso-core`; ask the coordinator for the current one. **Superseded 2026-12-22: branch from `hd-touch` in both repositories.** Do **not** branch from `hd-touch-gui`: it is older than the skins and holds only the prototype. `cml-dl-gui-bugfix` has further fixes to the same areas.
- **Prototype.** `render/hdproto_*_test.go` on `hd-touch-gui` shows how each part was drawn. Read it, copy ideas, do not ship it: it is throwaway code behind the build tag `hdproto`.
- **New files only.** Each slice owns the files listed for it. Existing files are changed only where the table says so. That keeps slices from colliding.
- **No switch.** Since slice 15 the layout is the interface of this scope (section 23).
- **Small scopes stay as they are.** All `Layout.Shell` goldens stay byte for byte. Every slice runs `go test -p 1 ./render ./uimodel/... ./design`.
- **Requirements first.** Slice A writes them all, so the model files have one author. Functions carry `// TRLC-LINKS: <id>`, files their `// ENGMODEL-OWNER-UNIT`.

### Interfaces between the slices

Slice A puts these in the repository as given. They compile. A change to them goes through the coordinator.

**Superseded 2026-12-22 as the text of the contracts.** The three blocks below are what slice A started from. What holds now is in the repository on branch `hd-touch`: `uimodel/touchui/types.go` and `view.go`, `uimodel/gesture/types.go`, `uimodel/history/types.go`. Section 18, D2 and D4, and section 19 say what changed.

```go
package touchui // core/uimodel/touchui: plain data and one pure function

import "image"

// DrawerFit is THE layout switch: how the plot makes room for a drawer.
type DrawerFit uint8

const (
	Squeezed DrawerFit = iota // default: ten divisions in 804 columns
	Still                     // fallback: eight of the ten stay where they are
)

// Drawing says who draws the traces.
type Drawing uint8

const (
	ByFPGA Drawing = iota
	BySoftware
)

// Board is what this scope can do; scopeapp fills it once at start.
type Board struct {
	NarrowPlane bool // the FPGA draws ten divisions in 804 columns (check U2)
	FastTraces  bool // software traces are quick enough (check U6)
}

// State is all the layout may depend on. No measured value is in it.
type State struct {
	Workspace           uint8 // wsview.WS
	Drawer, Focus, Zoom bool
	Extra               bool    // a cell beside the channels
	On                  [4]bool // channels
	SplitRow            int     // where the divider was dragged; 0: default
	LightPlot           bool    // a skin the FPGA's fixed colours do not suit
	Fit                 DrawerFit
	Board               Board
}

// Frame is where everything stands. Renderer, hit test and board read it.
type Frame struct {
	Head, Plot, Drawer, Dock image.Rectangle
	Overview                 image.Rectangle // zoom, FFT's time strip; empty: none
	Lane, List               image.Rectangle // bytes; packets or measurements
	Divisions                int             // time divisions in sight: 10, or 8
	Traces                   Drawing
	Cells                    []image.Rectangle // dock: CH1-CH4, extra, Tools
	Wide                     bool              // dock cells with two readings
}

// Value is one reading or setting. Everything that shows it shows this one;
// a place with less room rounds it, and measures nothing itself.
type Value struct {
	ID     string // "meas.1.pkpk", "trig.level"
	V      float64
	Unit   string
	Digits int
	Seq    uint64 // the capture it was measured on
	Why    string // why there is none ("not periodic"); "": there is one
	Stale  bool
}

// Knob is which knob turns a value now.
type Knob uint8

const (
	NoKnob Knob = iota
	Vertical
	Horizontal
	Adjust
)

// Control is one row of a drawer.
type Control struct {
	Row     string // the setting's id in uimodel/panel's rows ("ch1.scale")
	Kind    ControlKind
	Label   string
	Value   Value
	Options []string
	On      int // chosen option, switch state
	Knob    Knob
	Off     string // why it cannot be used now; "": it can
}

// ControlKind is how a row is drawn and used.
type ControlKind uint8

const (
	Stepper ControlKind = iota
	Choice
	Switch
	Action
	Remove // takes something away: outlined, error words
	Link
	Gauge
	Text
	More // the page row
)

// Drawer is an open drawer, one page of it.
type Drawer struct {
	ID, Title, Badge, Colour string // Colour: a token's name
	Sub                      bool   // back arrow in place of the cross
	Page, Pages              int
	Rows                     []Control
}

// Notice stands in the memory strip's place in the head.
type Notice struct {
	ID           string // one of section 7's table
	Line1, Line2 string
	Refusal      bool
	Act          string // what a tap runs; "": nothing
}

// View is one picture's worth of state, built by the panel and drawn by render.
type View struct {
	State   State
	Trigger Trigger
	Window  [2]float64 // the part of the record the plot shows, 0 to 1
	Drawer  *Drawer
	Notice  *Notice
	Dock    [4][2]Value // places 1 and 2 of each channel
	Knobs   map[string]Knob
	Undo    string // the step Undo takes back; "": nothing
}

// Trigger is the trigger that is set, for the head, the tags and the drawer.
type Trigger struct {
	Type, Mode, Icon string
	Source           int
	Level            Value
	AtS              float64 // its place in the record; a selection never moves it
}
```

```go
package gesture // core/uimodel/gesture: no import of panel, render or hal

import (
	"image"
	"time"
)

// Contact is one report of one finger.
type Contact struct {
	ID   int
	At   image.Point
	Down bool
	T    time.Time
}

// Target is a place a finger can hit; the renderer lists them as it draws.
type Target struct {
	R    image.Rectangle
	ID   string // "ch1", "ground.2", "less:ch1.scale"
	Grip bool   // lies over the plot: nearest wins, free of the edge rule
}

type Kind uint8

const (
	Press Kind = iota // the target lights up, nothing happens
	Tap
	DoubleTap
	Hold
	DragStart
	Drag
	DragEnd
	PinchStart
	Pinch
	PinchEnd
	Cancel // take back what this gesture did
)

// Event says what the fingers did; what it means is the controller's.
type Event struct {
	Kind             Kind
	Target           string // where the first finger went down
	At, Start        image.Point
	SpreadX, SpreadY float64 // a pinch: now over start, 1 unchanged
	T                time.Time
}

// Recogniser turns contacts into events. Clock-free: time comes with the
// contacts and with Tick, which a Hold needs.
type Recogniser interface {
	Contact(c Contact, targets []Target, out []Event) []Event // appends, never allocates
	Tick(now time.Time, out []Event) []Event
}
```

```go
package history // core/uimodel/history: pure

import "time"

// Step is one change: a gesture, a turn of a knob, Auto setup.
type Step struct {
	Name, From, To string // "CH2 position", "-3.00", "-6.00 V"
	At             time.Time
	Undo, Redo     func() // the controller's: set every row of the step
}

// History is what Undo's list shows.
type History interface {
	Add(s Step) // joins the last step: same name, within 600 ms
	Undo() (Step, bool)
	Redo() (Step, bool)
	BackTo(i int) int // undoes steps 0..i, the newest being 0
	Steps() (done, undone []Step)
}
```

The one layout function (slice 3) and the renderer's two entries (slice 7):

```go
func LayoutOf(s State) Frame                                                  // touchui: pure, no allocation after the first call
func RenderHD(sf Canvas, f *sample.Frame, v *touchui.View, live bool)          // render
func TargetsHD(m *Metrics, v *touchui.View, out []gesture.Target) []gesture.Target // render: same drawing on a canvas without pixels
```

**Flow.** Panel reader → `hal.InputEvent` → recogniser (4) → controller (10) → settings and history (5) → view (9) → layout (3) → renderer (7, 8, 12, 13) → board (11).

### Requirements that slice A adds

The touch layout has REQ-DSO-401 to 418. They were 325 to 342 until 2026-12-23, when main took numbers from that range. Reports written before that use the old ones: add 76.

| Id | Text |
|---|---|
| REQ-DSO-401 | On a scope with a touch screen and no F-keys the instrument shall show a head, a plot, a dock and at most one drawer at the right edge, each at the place given by one layout function. |
| REQ-DSO-402 | An open drawer shall not cover the plot. The ten time divisions shall be shown beside it; where the scope can do that neither by hardware nor by software fast enough, eight shall be shown and the cut marked. |
| REQ-DSO-403 | The instrument shall show one value for one thing: rules T2 to T10 of the touch design. |
| REQ-DSO-404 | The memory strip's window shall be the part of the record that the plot shows, in every state. |
| REQ-DSO-405 | A gesture on the plot shall change a setting only if it is a drag of at least 13 px that starts on a grip or on the selected trace, or a gesture with two fingers. Any other single contact shall change no setting. |
| REQ-DSO-406 | Three or more contacts shall cancel the gesture under way and restore the value that it changed. |
| REQ-DSO-407 | Every change of a setting by touch, knob or key shall be one named step that can be undone and redone. |
| REQ-DSO-408 | Every value that a knob turns now shall carry that knob's mark. |
| REQ-DSO-409 | Every skin of the touch layout shall meet the contrast and colour distance floors of the touch design. |
| REQ-DSO-410 | The size and place of a reading shall not depend on its value. |
| REQ-DSO-411 | Text and marks on the plot shall have no filled backing. |
| REQ-DSO-412 | Every function of the settings sheets shall have a place in the touch layout. |
| REQ-DSO-413 | A chosen packet, its bytes and its trace shall be one selection, from which a trigger can be set that names what it matches. |
| REQ-DSO-414 | The measurement table shall have no limit on rows, and adding a measurement shall keep the table in sight. |
| REQ-DSO-415 | The core shall decode a stream in pieces of at most 8,192 edges, report itself alive between pieces, and mark what it had to leave out. |
| REQ-DSO-416 | A steady touch picture shall allocate at most once per frame; layout, hit test and gesture recognition shall not allocate. |
| REQ-DSO-417 | A notice shall stand in the head's notice place and end as the touch design states. |
| REQ-DSO-418 | The web view of a touch scope shall offer the same drawers, names and values as its screen. |
| REQ-HD-017 | The scope shall be able to draw its ten time divisions in 804 columns, and return to 1000. |
| REQ-HD-018 | The waveform plane and our own picture shall change their layout in the same displayed frame, or the plane shall be blanked until they agree. |
| REQ-HD-019 | Every touch contact shall reach the core with its number, place and time, and its end shall never be lost. |

ADR-TOUCH-NATIVE-LAYOUT states the rule for gestures and the layout.

### Slices

**Updated 2026-12-23: A, 0, 1, 2, 3, 4, 5, 6, 9 and R are done and merged on `hd-touch`. The next wave is 7, 10 and 11, then 8. Its brief is in section 19 and wins over the table and the short texts here.**

Paths are in `open-dso-core`, unless they start with `hd:` (`open-sds800xhd`).

| # | Slice | Owns | Needs |
|---|---|---|---|
| **A** | Contracts | `model/*.yml`; `uimodel/touchui/types.go`, `uimodel/gesture/types.go`, `uimodel/history/types.go`; field `HD` in `uimodel/wsview/wsview.go`; `hd:model/*.yml` | nothing |
| **0** | Unit check program | `hd:app/cmd/hdcheck/` (new) | nothing |
| **1** | Software traces | `render/hd_trace.go`, `render/hd_trace_bench_test.go` | nothing |
| **2** | Bounded stream decode | `engine/haldecoded.go` and its test | nothing |
| **R** | Reduced readout *(new)* | `hal/readout.go`, `hal/profile.go`, `hal/conformance/`, `hal/simboard/readout.go`, `engine/halcycle.go`, `halstopped.go`, `haldetail.go`; `hd:app/internal/acq/readout.go`, `dma.go`, `hd:app/internal/scopeboard/readout.go`, `openpl.go`, `hd:app/cmd/hdcheck/` | nothing; **before 12 and 13** |
| 3 | Layout | `uimodel/touchui/layout.go`, `layout_test.go` | A |
| 4 | Gesture recogniser | `uimodel/gesture/` except `types.go` | A |
| 5 | Undo history | `uimodel/history/` except `types.go` | A |
| 6 | Touch colours | `design/tokens.json`, `design/gen_tokens.go` and generated files, `design/touch.go`, `design/floors_test.go` | A |
| 7 | Frame, head, dock, plot furniture | `render/hd_frame.go`, `hd_head.go`, `hd_dock.go`, `hd_plot.go`, `hd_text.go`, `hd_icons.go` | 3, 6 |
| 8 | Drawer drawing, keypad | `render/hd_drawer.go`, `hd_keypad.go` | 3, 6; uses 7's `hd_text.go` |
| 9 | View model | `uimodel/panel/hd_view.go`, `hd_drawers.go`, `hd_values.go` | A |
| 10 | Controller | `uimodel/panel/hd_controller.go`; one branch each in `panel_dispatch.go` and `ws_view.go` | 4, 5, 9 |
| 11 | Board | `hd:app/internal/mapengine/`, `hd:app/internal/scopeboard/display.go`, `hd:app/internal/panel/` | 3; result of 0 |
| 12 | Bus and Measure | `render/hd_bus.go`, `hd_measure.go`; `uimodel/panel/hd_bus.go`, `hd_measure.go` | 7, 9 |
| 13 | FFT, Mask, Zoom, Cursors, Focus, Print | `render/hd_fft.go`, `hd_mask.go`, `hd_zoom.go`, `hd_cursors.go`, `hd_focus.go`; the same names in `uimodel/panel/` | 7, 9 |
| 14 | Web view | `webclient/`, its own new files | 9 |
| 15 | Switch over: done, section 23 | | all |

**Can start at once, in parallel: A, 0, 1, 2.** They share no file. A is short. When A is merged, **3, 4, 5, 6 and 9** can start together. Then 7 and 10, then the rest.

### What each slice does and which tests it brings

**A. Contracts.** Copy the types above, add the requirements, replace the decision record. *Tests:* the model check passes; the packages compile; no behaviour changes.

**0. Unit check program.** A small program for whoever has a scope. It shows a known trace and our grid together, switches the plane between 1000 and 804 columns, shows the live contacts with their numbers and rate, and shows a page with the text sizes. It changes no stored setting. *Tests:* register writes in the simulator. **Running it on a scope is for whoever has one; nobody plans it.**

**1. Software traces.** Draw up to four traces into any rectangle, from the record, in 804, 1000 and 1005 columns, with persistence grading. *Tests:* the same pixels as `render/fine.go` where both apply; no allocation after warm-up; a benchmark that builds for arm64. *Result:* a number for check U6.

**2. Bounded stream decode.** `decodedPush` limits a push in samples (`halDecodedPushMax`), not in edges, so noise on a bus line can hold the core. Split at 8,192 edges per piece, call `HALCycle.Beat()` between pieces, mark what is lost as a gap in the stream. *(Corrected 2026-12-22: the decoder's window has to be bounded in edges as well.)* Branch `cml-dl-gui-bugfix`, commit 71c47dd, did the same for the small scopes in `engine/serial_from_decode.go`: follow it. *(Corrected 2026-12-22: that file has only the PWM rate; the split is in the small scopes' `soft_stream.go`.)* *Tests:* a line that toggles at every sample keeps the beat; the gap is marked; clean streams decode exactly as before. *(Corrected 2026-12-22: except WS281x, S/PDIF and EM4100, whose output depends on where a push ends, before this change too.)*

**3. Layout.** One pure function from `State` to `Frame`. *Tests:* a table over workspaces, drawers, channels on or off, extra cell, both values of `DrawerFit`, light skins: nothing overlaps, plot and drawer do not meet, 10 or 8 divisions, dock slots fixed. No allocation.

**4. Gesture recogniser.** Section 8, without knowledge of what a target means. *Tests:* generated tracks: jitter under 13 px gives a tap; a palm (three or more contacts) cancels and gives nothing for 300 ms; **one stray contact at any place that is not a grip or the selected trace gives no drag**; a lost end; a second finger that comes late; two grips close together. A fuzz test: any track ends in the resting state, and each start has its end or cancel. No allocation.

**5. Undo history.** *Tests:* property test for T8; joining within 600 ms; a cancelled gesture leaves no step; a limit of 100 steps, oldest dropped.

**6. Touch colours.** Give `tokens.json` a separate `touch` section per skin that is laid over the skin only when `Layout.HD` is set, so that small scopes keep their colours. Add the tokens of section 11. Find values for all 40 skins. *Tests:* every floor of section 11 in every skin; the small scopes' generated colours unchanged. Start from `hdproto_colours_test.go`.

**7. Frame, head, dock, plot furniture.** *Tests:* goldens in all skins of section 11 and all typefaces; T1, T5, T7, T11; size of a reading for the values 0, −385.4 mV, 99.99 kHz, "– Hz" and clipped (REQ-DSO-410); lost trace pixels (section 6); at most one allocation per steady frame, following `TestAFrameLeavesNoGarbage`; targets at least 47 px and free of overlap.

**8. Drawer drawing.** Draws any `touchui.Drawer`. *Tests:* one golden per `ControlKind` in all its states; every text fits in every typeface; targets as in 7.

**9. View model.** Builds `touchui.View` from the panel's rows. *Tests:* walk of `model_rows.go` (REQ-DSO-412); the knob table of section 8; T2, T3, T4, T9, T10; the fixed order of rows; the words of section 10.

**10. Controller.** Turns events into settings. The last value of a drag is always sent; between, no more than the scope can take. *Tests:* each row of the gesture table; a slow fake board still ends on the last value; the picture follows a drag in the next frame; every change makes one step; notices end as section 7 says.

**11. Board.** The 804-column mode, `Board.NarrowPlane`, plane and picture changing together, the plane blanked where software draws. *Tests:* register trace in the simulator for opening and closing a drawer; the order of writes; contact ends after a lost report.

**12. Bus and Measure.** *Tests:* T2, T6; one selection from three sides (row, byte, trace); "Next like this" in a fixed place; trigger text equals the condition set; 40 rows in Measure; goldens.

**13. The other workspaces.** *Tests:* goldens; mask states; snap rule; the magnifier never lies on the finger's own cursor line; the printed picture has no controls.

**14. Web view.** *Tests:* same names and values as the screen (T3).

**15. Switch over.** Done 2026-12-23: section 23.

### Wave of 2026-12-22: slices 3, 4, 5, 6, 9 and R (done)

All six can start at once from branch `hd-touch` of both repositories. No two own the same file.

**For every slice**

- Read this document, above all section 18, and then the contracts: `uimodel/touchui`, `uimodel/gesture`, `uimodel/history`. **The contract files (`types.go`, `view.go`, `doc.go`) belong to the coordinator.** Something missing there: say so, do not change it.
- Branch `hd-touch-<slice>` from `hd-touch`. Commit locally, do not push.
- Do not touch: another slice's files, the small scopes' repositories, `render/`, `scopeapp/`, `model/` (slice 6 has one exception), `Layout.HD` (it stays false). No picture of today changes: no golden, no `Layout.Shell` byte, no cap in `render/shell_alloc_test.go`.
- Functions carry `// TRLC-LINKS:`, files `// ENGMODEL-OWNER-UNIT:`. Statuses in the model are changed at integration.
- Before handing over: `go build ./... && go vet ./...`; `golangci-lint run` with no finding in the whole core; `engdoc` from `model/` with exit 0 and no `[error]`; `go test -p 1 ./render ./uimodel/... ./design` and your own packages.
- `engdoc` for the 800 needs an `engmod.work.yml` beside the two repositories. Copy it from `hunt/hd-int/`.
- Nothing may be claimed about a real scope.

| Slice | Owns | Links | Deferral lines it removes |
|---|---|---|---|
| **3** Layout | `uimodel/touchui/layout.go`, `layout_test.go` | REQ-DSO-323, -401, -402, -410, -416 | none |
| **4** Gestures | `uimodel/gesture/recogniser.go`, `recogniser_test.go`, `recogniser_fuzz_test.go` | REQ-DSO-405, -406, -416 | none |
| **5** Undo | `uimodel/history/list.go`, `list_test.go` | REQ-DSO-407 | none |
| **6** Colours | `design/tokens.json`, `design/gen_tokens.go`, `design/touch.go`, `design/touch_gen.go`, `design/floors_test.go` | REQ-DSO-322, -409 | the two lines of REQ-DSO-409 in `model/assurance.yml`, and its name in the text above them |
| **9** View model | `uimodel/panel/hd_view.go`, `hd_drawers.go`, `hd_values.go` and their tests `hd_*_test.go` | REQ-DSO-401, -403, -404, -408, -412, -416, -417 | none |
| **R** Reduced readout | core `hal/readout.go`, `hal/profile.go`, `hal/conformance/clauses.go`, `hal/simboard/readout.go`, `engine/halcycle.go`, `engine/halstopped.go`, `engine/haldetail.go`, new `engine/halreduced_test.go`; 800 `app/internal/acq/readout.go`, `acq/dma.go`, `app/internal/scopeboard/readout.go`, `scopeboard/openpl.go` and tests, `app/internal/boardtest/readout_test.go`, `app/cmd/hdcheck/` | REQ-DSO-010, -1003, REQ-HD-005, REQ-HD-020 | none |

REQ-DSO-411 stays deferred until slice 7, -413 and -414 until 12, -418 until 14, REQ-HD-017 to -019 until 11. The `View` types that serve them do not link them, so that a passing check does not hide the missing work.

#### Slice 3, layout

- **Gives** `func LayoutOf(s State) Frame` in package `touchui`: pure, no allocation, no other exported name.
- **Consumes** nothing but `State`.
- **Rules.** Places from sections 3, 4 and 9; the table of D1, which is also in the comment of `DrawerFit`. `OwnColours` changes `Frame.Traces` and nothing else. `Divisions` 8 comes with a `Cut` of 118 x 48 px at the plot's right edge. `DivPx` is 100, 80.4 with ten divisions in 804 columns, 100.5 in Focus. Focus ends every other wish: no head, dock or drawer rectangle except those that (31) shows. `SplitRow` is clamped so that trace and list keep their least height; choose the least heights so that two rows and one division fit, and write them down. Off channels shrink to about 60 px when there is an extra cell; the width freed goes to the cells that are on.
- **Tests.** The whole product of workspace, drawer, Focus, Zoom, extra cell, 16 channel patterns, both fits, four boards, both colours, three split rows. In every state: nothing overlaps; all lies in 1024 x 600; plot and drawer do not meet; divisions as D1; tabs, dock cells and Tools at least 47 px both ways; a channel's cell keeps its left edge when a value changes (it cannot depend on one) and the frame is the same for `OwnColours` true and false but for `Traces`; `testing.AllocsPerRun` is 0.
- **Not:** the head's or dock's inner positions (slice 7), targets, colours. *(2026-12-23: where targets come from is in section 19, E2.)*

#### Slice 4, gestures

- **Gives** `func New() *Fingers`; `*Fingers` implements `Recogniser`.
- **Consumes** `Contact`, `Target`, the thresholds in `types.go`. The comment on `Recogniser` is the specification, with section 8 and D2.
- **Not:** what a gesture means, whether a channel is selected (the target's `Area` says it), notices, `hal`.
- No allocation while `out` has room; at most ten contacts are followed.

**Named test cases of slice 4.** Each is a subtest with this name:

| Name | Track | Expected |
|---|---|---|
| `jitter-is-a-tap` | one finger, up to 12 px, short | Tap |
| `stray-contact-anywhere` | one finger, every 10th px of the plot, off grips and selected trace, moves 200 px | no DragStart |
| `other-trace-does-not-drag` | one finger on a trace that is not selected, moves 200 px | no DragStart |
| `drag-from-grip`, `drag-selected-trace` | 13 px and more | DragStart, Drag, DragEnd |
| `grip-in-the-dead-edge` | one finger on a grip at x 3 of the plot | DragStart |
| `trace-in-the-dead-edge` | one finger on the selected trace within 10 px of the edge | no DragStart |
| `two-resting-contacts` | two land together, tremble by 6 px for a minute | no event but Press |
| `one-rests-one-moves` | two land together, one moves 300 px | nothing |
| `pair-too-late` | second contact after 151 ms, both move | no PinchStart |
| `pair-just-in-time` | second after 149 ms, both move | PinchStart |
| `pair-from-the-dead-edge` | one of the two lands 9 px from the plot's edge | nothing, on a grip too |
| `pair-under-the-threshold` | both move 7 px, the pan is 12 px | nothing |
| `pan-is-the-delay`, `spread-is-the-timebase`, `spread-on-a-trace-is-its-scale` | the three gestures | `Two` is PanX, SpreadX, SpreadY and stays, whatever the fingers do next |
| `spread-up-off-any-trace`, `pan-up` | two fingers up and down | nothing |
| `pair-ends-with-one-finger` | one lifts, the other moves on | PinchEnd, then nothing |
| `cable-then-finger` | one contact rests for 5 s, a second drags a grip | the drag of the second |
| `drag-then-stray` | a drag under way, a second contact lands and moves | the drag goes on, nothing else |
| `third-contact-cancels` | three contacts during a drag, during a pinch, at rest | one Cancel (none at rest), nothing for 300 ms after all lifted |
| `cable-and-pinch-cancels` | one rests, two pinch | Cancel or nothing, no change left |
| `lost-end` | a contact number goes down again without an end | the old gesture ends with Cancel, the new one starts |
| `button-slide-off` | press on a button, leave it, lift | Press, Cancel |
| `nearest-grip-wins` | two grips 20 px apart | the nearer one's ID |
| `double-tap`, `double-tap-too-far`, `hold`, `hold-needs-to-be-alone` | section 8's figures | DoubleTap; two Taps; Hold; none with a second contact down |
| `a-double-tap-is-one` | two taps | how the first Tap is reported is decided here and written into the comment of the implementation: it must not delay the selection of a trace |

Fuzz: any track, with lost ends and equal times, comes to rest; every start has exactly one end or Cancel; no setting-changing event unless D2's four conditions hold when they are computed a second way.

#### Slice 5, undo

- **Gives** `func New() *List`; `*List` implements `History`.
- **Consumes** nothing. Time comes with the steps.
- **Tests.** The comments of `History`, line by line: `BackTo` returns `i+1` or 0; -1 and too large change nothing; a `Turn` joins only a `Turn` of the same name at most 600 ms after the last one, also over a chain longer than that; a drag joins nothing; `Add` forgets what was undone; 100 steps, the oldest dropped; `Steps` begins at the bar on both sides and allocates nothing. Property test over a made-up set of settings: any steps, undo all, redo all: the same settings; undo and redo mixed at random: the settings equal those of the step the bar stands at. A step whose `Undo` or `Redo` is nil does not crash.
- **Not:** naming steps, the panel.

#### Slice 6, colours

- **Gives** in package `design`: `func TouchColour(skin int, token string) (RGB, bool)`, which looks in the touch layer first and then in the skin; `var TouchTokenNames []string`; `func HardwareTraces() [4]RGB`, the FPGA's colours as spec 07 names them (yellow, magenta, cyan, green), marked as not measured on a unit.
- **Consumes** `Skin.OwnTraces`, the tokens of section 11, `hdOver` in `render/hdproto_schemes_test.go` on branch `hd-touch-gui`.
- **Rules.** `tokens.json` gets a `touch` part: values for all skins, for a scheme, for a skin, laid over in this order. The generator writes them into the new `touch_gen.go`. **`palette_gen.go`, `tokens.css` and `Skins` stay byte for byte**, which a test or a clean `git diff` after `go generate ./design` shows. In a skin without own traces `c1` to `c4` are `HardwareTraces`. Channel 3 is cyan and the bus takes the blue in this layer only.
- **Tests.** Every floor of section 11 in all 40 skins, each failure naming skin, pair and value; the colour-blind floors with simulated red, green and blue blindness; Dark room stays under its limit of luminance; a mistyped token in the `touch` part fails the generator. The five skins of section 11's table keep its values. If a floor cannot be met in a skin, report the best value found and do not lower the floor.
- **Not:** `design/design.go`, `skin_test.go` (its helpers may be used), any drawing.

#### Slice 9, view model

- **Gives** `type HDState struct`, what the controller of slice 10 keeps of the touch layout (board facts, open drawer and page, what Adjust turns, divider, Focus, zoom, the notice, the `history.History`), and `func (c *Controller) HDView(v *touchui.View, u *HDState)`, which resets and fills `v`. Nothing calls it yet but tests.
- **Consumes** the rows of `model_rows.go`, the state read by `snapLent`, `wsview.WS.Workspace`, `design.Skins[i].OwnTraces()` for `State.OwnColours`, `history.History` (tests use a small fake).
- **Rules.** Every id in `Value.ID` and `Control.Row` is the row's own. `State.On`, `State.Extra` and `View.Seq` are set in one place each. Sections 4 (fixed order), 5 (T2 to T5, T7, T9, T10), 7, 8 (knob table) and 10 (words). The strip's miniature and its window come from the record that is drawn. Where a needed text or number exists in the panel already, use it; do not compute it a second way.
- **Tests.** The walk over `model_rows.go` that fails on a row without a place (REQ-DSO-412); the knob table of section 8 for every workspace; T2, T3, T4, T5, T7, T9, T10; the order of rows for every trigger type and protocol; the words not allowed by section 10; zero allocations for the second view of an unchanged state, or the number reached and why.
- **Not:** `panel.go`, `panel_dispatch.go`, `ws_view.go`, `touch.go`, any existing file of the panel; acting on events (slice 10).

#### Slice R, reduced readout

*(2026-12-23: on the 800 it is off until a unit has shown that it is right; section 19, E9.)*

**The fault.** `HALCycle.Frame` asks for `ScreenWindow` only on a board that has a `hal.ScreenReader`. The 800 has none, so `hal.Window{Role: hal.Main}` reads the whole record. `Window.Points` does not help: on the maker's image `scopeboard.readWindow` moves every sample first and then keeps every n-th, which also loses short pulses.

**The interface exists already** in `hal/readout.go`: `ScreenReader.ScreenWindow(ScreenRequest)` and a `Window` with `Want: sample.PeakPairs` and `Points` buckets, each a least and a greatest value. The small scopes use it. R makes the 800 implement it.

1. **`scopeboard/readout.go`:** `readoutFacet` implements `hal.ScreenReader`. Up to 100,000 samples a channel on the screen: a raw window. More, with `Envelope`: `PeakPairs` in 4,000 buckets, four for each column. Both numbers are starting values, named constants, to be set by U10. `planWindow` accepts `PeakPairs` with `Points` on a record of plain samples; without `Points` it still refuses.
2. **Where the reduction is made, best first:**
   - Open image: the readout engine keeps the extremes in hardware (`openpl.ReadMinMax`). `openWindow` does this today; R only has to ask for it, and to test it.
   - Maker's image: `acq.Engine.ReadWindow` gets a reducing form that takes the least and greatest value of each bucket **while a DMA block is moved**, without holding the record. That saves memory and later passes but not the transfer, so deep records stay slow there.
   - The DMA compressor (`0x0D5`) is **not** used below today's limit of 10 M samples: whether it picks or keeps extremes is unknown (U10), and picking hides pulses.
3. **`engine/halcycle.go`:** with a lease (`RecordNeed`: bus, spectrum, search) the engine asks for samples, not for an envelope. For a window of more than 1 M samples over all channels it reads the envelope in every pass and the samples at most twice a second. Check each reader of a lease (`uimodel/panel/ws_bus.go`, `halscope.go`, autoset, mask) for what it does with an envelope frame in between; those files are read here, not changed. If one of them needs a change, report it.
4. **`engine/halstopped.go` and `hal.RawAccess`:** a board with a `ScreenReader` shows its stopped record whole. On the 800 that could be 10 M samples on four channels and more, 80 MB. New field `RawAccess.WholeMost` (samples a channel, 0: no limit): above it a `Record` window may be an envelope, and a zoom while stopped reads its own window from the stored record, as `haldetail.go` does while running. The conformance clause `screenRecord` follows the field. The small scopes leave it 0 and nothing changes for them.
5. **`hdcheck`:** check U10: milliseconds per MB of a raw read, of the reducing read, and what the compressor does to a pulse one sample wide, on a record it is documented for (`n` of 10 M samples and more). Register writes only from the documented table.

- **Tests.** Reducing equals reading all and reducing afterwards, for every offset within a bucket and a block; a pulse of one sample is in the picture; the trigger stands at the same place, to a tenth of a column, in the raw and the reduced frame; a counting board shows that a live picture of a 10 M record moves at most 2 x 4,000 words a channel on the open image; memory of a pass on the maker's image does not grow with the record; stop, then zoom, shows samples; all of `hal/conformance` with `simboard`, `halfake` and the 800's board tests in the simulator; the existing engine tests unchanged.
- **Not:** `engine/haldecoded.go`, `render/`, the planner's choice of depth, the map engine and `scopeboard/display.go` (slice 11).

**After this wave:** 7 (with 3, 6) and 10 (with 4, 5, 9), then 8, 11, and 12 and 13 once R is merged.

## 13. What only a real scope can prove

For whoever has a unit, with the program of slice 0. Not planned and not waited for: until somebody runs it, the answers count as "no". The first three decide something; the rest confirm.

| # | Check | Decides |
|---|---|---|
| U1 | Is the plane at (19,50)? Does a known trace sit on our grid? | the plot's place; everything on the plot |
| U2 | Does `0x0C4` = 804 draw ten correct divisions? With what else in the register map? Does it flicker on change? | `narrowPlane` |
| U3 | Does our picture cover the plane where it is opaque? | hiding the plane beside the drawer |
| U4 | How many contacts at once, how many reports per second? Does each contact keep its number? | thresholds of the recogniser |
| U5 | Can 10 px labels be read at arm's length? Is 9 mm really 60 px? | text and target sizes |
| U6 | Pictures per second with four software traces | `fastTraces`; Bus, Measure, FFT, Zoom, Focus, light and colour-blind skins depend on it in any case |
| U7 | Time from finger to picture in a drag | whether dragging a trace feels direct |
| U8 | Does a resting hand or a cable on the glass change anything in ten minutes? | the stray-contact rules |
| U9 | Do people find the second tap and the hold on Undo? | the two small marks |
| U10 *(new; in the program since 2026-12-23)* | How long does the readout take a MB? Does the DMA compressor (ACQ `0x0D5`) pick every n-th sample, or keep the extremes? | how deep a record can be shown live on the maker's image; *(since E9)* whether the reduced readout is used at all |

### Pass limits *(added 2026-12-22; proposed, owner to confirm)*

| Check | Limit | Where it comes from |
|---|---|---|
| U4 contacts | at least 3 at once | three contacts cancel |
| U4 rate | at least 50 reports a second for each | proposal of slice 0 |
| U4 rest | a finger at rest stays within 6.5 px | half of the 13 px that start a drag |
| U4 numbers | contacts that cross keep their numbers | one gesture must not jump to another finger |
| U6 share | each scene at 25 pictures a second takes at most 50 % of one core | proposal of slice 1; the rest is for acquisition, measuring and decoding |
| U6 slow pictures | the slowest one in twenty takes less than 40 ms | the time of one picture at 25 a second |
| U6 both ways | both hold with the acquisition stopped **and** running, on four channels | `hdcheck` measures the two runs with `render/hdtracebench` |

Only when all three U6 lines hold does `result.json` say `board.fast_traces: "yes"`. The two scenes marked "stress" are not judged.

**What U6 does not cover:** the new head, dock and drawer (a plain frame stands in for them), and whether a drop is seen when a drawer opens. Both need the finished layout.

### How large is a pixel? *(corrected 2026-12-22)*

Two figures are on record and they contradict each other. **What U5 measures is used, across and down.**

| | Glass 154 x 86 mm (7 inch) | 222 x 125 mm (spec 07 section 1) |
|---|---|---|
| Source | this design's assumption | the size the maker's firmware gives its UI toolkit; the spec says it only affects the font size, so it may not be the glass |
| px/mm across, down | 6.65, 6.98 | 4.61, 4.80 |
| 47 px | 7.1 x 6.7 mm | 10.2 x 9.8 mm |
| 60 px | 9.0 x 8.6 mm | 13.0 x 12.5 mm |
| a 10 px capital at 600 mm | 8.2 to 8.6 arc minutes | 11.9 to 12.4 arc minutes |

- The targets are defined in **pixels** and stay as they are: 47 px at least, 60 px for grips.
- If the first figure holds, 47 px is just under 7 mm downwards. That is the lower limit, so nothing may get smaller.
- If the second holds, everything is about 45 % larger than drawn: easier to hit and to read, and still nothing changes. Smaller targets would then be possible, but only by a new decision.
- The recogniser's 13 px and 40 px are pixels too. With the second figure 13 px is 2.8 mm instead of 2.0 mm.

## 14. Not drawn, and risks

**Not drawn:** Display, System, Segments and Super-resolution pages; Bode, Sound and X-Y; the menu on holding the plot; second pages of the bus drawers; a grey "cannot trigger on this" button; Setups with a full list; the schemes Flint and Fjord; the mode Dark room; the colour-blind variants; the Rounded and Condensed typefaces. Builders follow sections 4 and 9 to 11 for them.

**Risks, largest first**

1. Speed of software traces on the ARM. Unmeasured, and several workspaces have no other way (U6).
2. The narrow plane is known only from register notes (U2).
3. Colours for 35 skins are still to be found.
4. The feel of dragging, and stray contacts, cannot be judged from pictures.

## 15. Second reviews, item by item

### Usability

| # | Item | Result |
|---|---|---|
| 1 | Hidden time not shown | Done: squeezed by default; strip checked in every state; cut mark in the fallback |
| 2 | Trigger moves with the packet | Done: T2 (17, 18) |
| 3 | One reading, two values | Done: T3 (23) |
| 4 | Head contradicts the trigger drawer | Done: T5 (09, 10) |
| 5 | Knob marks incomplete, one misleads | Done: no letters; marks in 03, 07, 29, 30, 31 |
| 6 | Size depends on the value | Done: two fixed layouts |
| 7 | Text and magnifier cover traces | Done: section 6 |
| 8 | Adding a measurement | Done (37) |
| 9 | Undo's hold and rule hidden | Done (06) |
| 10 | Page row reads as a title | Done: More, Back |
| 11 | Action under the finger changes | Done: "Next like this" is fixed |
| 12 | Second tap not shown | Done: arrow |
| 13 | Reference on but not visible | Done (16) |
| 14 | Mask result twice | Done: dock only |
| 15 | Focus smaller | Done, except peak to peak: **declined**, no room beside four channels at 20 px |
| 16 | Range edge unexplained | Done: moved to the drawer |
| 17 | Bare dash | Done: "– Hz" |
| 18 | Grips crowd | Partly: M has a target, T is clear of the drawer. In Measure the four grips are closer than 60 px, so the nearest wins |
| 19 | Same setting, different place | Done: fixed order |
| 20 | Greying | Done (11, 13) |
| 21 | Switch looks like choice | Done |
| 22 | Words | Done: section 10 |
| 23 | Undo picture contradicts itself | Done (06) |
| 24 | Missing messages | Done: saved (39), progress (40), errors only (41); source change and failed save are described, not drawn |
| 25 | Notice's end | Done: section 7. It still hides sample rate and memory for that time: **accepted**, the Acquire drawer has them |

### Visual

| # | Item | Result |
|---|---|---|
| 1 | Backings erase the signal | Done: outlines only |
| 2 | Chrome brighter than plot | Partly: from 0.61 to 0.81 in the channel drawer; not at 1. See section 11 |
| 3 | "A" has six meanings | Done |
| 4 | Strip identical | Done |
| 5 | Dim text | Done: floors, in five skins so far |
| 6 | Birch and Copper colours | Done for trigger, error and accent. Colour-blind floor is 15, not 20: section 11 says why |
| 7 | Time on a vertical arrow | Done: 10 % and 90 % ticks |
| 8 | Two peak-peak values | Done |
| 9 | Strip is a block | Done: outline; only the selected channel |
| 10 | Trigger type tiles | Done (08) |
| 11 | Reference not drawn | Done (16) |
| 12 | Maths and reference alike | Done: reference neutral and dashed |
| 13 | First run | Done (33), without the sketch of a probe connector: **declined**, the words say it |
| 14 | Errors only | Done |
| 15 | Divider grip | Done: pill |
| 16 | ACK letters | Done: tick |
| 17 | Keypad inset | Done |
| 18 | Seam in the selected cell | Done |
| 19 | Mark on the channel edge | Done |
| 20 | T melts into the drawer | Done: 8 px clear |
| 21 | Mask flag | Done |
| 22 | Zoom bar | Done |
| 23 | Memory figures | Done |
| 24 | Source digit | Done |
| 25 | Icons and Averages text | Done |
| - | Range edge as the signature | **Declined**: the usability review found it unexplained and it seemed to belong to the neighbouring cell. The gauge in the drawer keeps the idea |

## 16. Where ideas came from

From `docs/gui/references.md`; no new research. Tektronix 4/5/6: one badge per channel that is also its button. R&S MXO 4: table row and zoom coupled, fixed meanings for knob pushes. Garmin G3X: every entry by touch or by knob, greyed controls keep their reason. Chrome DevTools: an overview drives the detail. Grafana: a colour belongs to its series.

Avoided: menus over the waveform, confirming ordinary settings, shortcuts as the only way.

## 17. Prototype

`hunt/hd/open-dso-core/render/hdproto_*` on the local branch `hd-touch-gui`. All files are `_test.go` behind the build tag `hdproto`, so they cannot enter a product build.

```
go test -p 1 -tags hdproto ./render -run 'TestHD' -hd-shots <dir>     # pictures and colour floors
python3 handover/hd/tools/overview.py <dir>
python3 handover/hd/tools/saturation.py <dir>
```

## 18. Decisions after the first slices (2026-12-22)

Slices A, 0, 1 and 2 are built. **Nothing has run on a scope.** Their reports raised the questions below. Each decision is in the code of branch `hd-touch` too. Those marked **[owner]** need the owner's word.

### D1. What an unchecked scope does

`Board.NarrowPlane` and `Board.FastTraces` are true only when the unit check has shown them on a unit. "Not checked" and "checked and failed" are both false, and the scope does the same in both cases. So an unchecked unit never shows a broken plot.

A drawer beside **Scope or Mask**, without Focus and Zoom:

| NarrowPlane | FastTraces | Drawer | Traces, hardware-colour skin | Traces, own-colour skin |
|---|---|---|---|---|
| yes | any | squeezed, 804 columns | FPGA, 804 | software, 804 |
| no | yes | squeezed, 804 columns | software, 804 | software, 804 |
| **no** | **no (this ships until the check)** | **still**: 8 divisions, cut marked | FPGA, 1000, the last 196 columns covered | software, the same 8 divisions |

Every other state:

| State | Layout | Traces |
|---|---|---|
| Scope, Mask without a drawer | 1000 columns, ten divisions | FPGA; own-colour skin: software |
| Bus, Measure, FFT, Zoom, Focus, Print | as section 9, always ten divisions | software, however fast |

- **NarrowPlane false: no code outside `hdcheck` writes 804 to MAP `0x0C4`.** A test of slice 11 holds that.
- **FastTraces false:** software draws only where the design has no other way.
- `State.Fit` is an input. `Squeezed`, the zero value, lets `LayoutOf` use the table; `Still` forces the fallback, for tests and pictures. The answer is `Frame.Divisions`, 10 or 8, and `Frame.Cut` is the place of the mark.
- The two facts are constants in the 800's board package. Whoever sets one to true names the result file of a run on a real unit in the commit. There is no user setting and no build tag.

### D2. Two fingers **[owner]**

The danger is two stray contacts: a cable, a resting hand. Two fingers change a setting only if **all** of this holds:

1. Both land within 150 ms of each other.
2. Both land on the plot, neither within 10 px of its edge. This holds on a grip too.
3. Each moves at least 7 px from where it landed. (A contact at rest may tremble by 6.5 px.)
4. The pan or the pinch exceeds 13 px.

Then:

- Two contacts at rest never change anything. Nor do one at rest and one that moves, as a pair.
- Which gesture it is, is settled when it starts, and stays: **pan sideways** is the delay, **pinch sideways** is time/div, **pinch up and down with one finger on a trace** is that trace's scale. One gesture changes one setting and is one step to undo.
- A contact that lands later is no part of a pair. While a gesture is under way it is ignored. While none is, it is judged alone and the older contact gives nothing until it lifts. So a cable on the glass does not lock the screen, and a drag with one finger beside a resting hand still works.
- Three or more contacts cancel, resting ones counted.

Not covered: two contacts that land together and both slide, for example a sleeve. The notice, Undo and "Lock touch" remain for that. U8 has to show whether it is enough.

It is in REQ-DSO-405, in `uimodel/gesture/types.go` and in slice 4's named test cases.

### D3. The skin never moves anything

**The place, size and content of everything is the same in every skin. A skin decides only who draws the traces, and with that perhaps how many pictures a second there are.** So REQ-DSO-323 stands as it is.

- With the fallback in force, a light skin shows eight divisions beside a drawer, as a dark one does, although software could squeeze it.
- Where software is slow, a light, dim or colour-blind skin is drawn less often than a dark one. That is accepted: Bus, Measure and FFT have the same limit.
- `design.Skin.OwnTraces` says which skins software draws: **Day, Dark room and every colour-blind skin, 30 of the 40**. Night and High contrast without colour-blind traces use the hardware's colours.
- Dark room is new in this list. Its rule is that nothing on the screen is bright, and the FPGA's traces are.

### D4. Contracts extended

| What | Now |
|---|---|
| Run state, time/div and delay, sample rate and memory | `View.Run`, `View.Time`, `View.Memory` with the strip's miniature |
| Dock | `View.Channels` in place of `Dock`: scale, position, ground line, coupling, probe, readings 1 and 2, clipping |
| Extra cell | `View.Extra`: one result, up to three values and a verdict |
| Undo's list | `View.Undo.Done` and `.Undone`, both beginning at "The settings now" |
| Bus, Measure | `View.Bus`, `View.Measure` with rows, choice and actions |
| FFT, Mask, Zoom, cursors, maths and references | `View.FFT`, `.Mask`, `.Zoomed`, `.Marks`, `.Lines` |
| Look | `View.Skin`, `.Typeface`, `.Persist`: `RenderHD` gets nothing else |
| Knob marks | `KnobMarks`, a small table instead of a map: filling it allocates nothing |
| Drawer, Notice | values; without an `ID` there is none |
| Frame | arrays instead of a slice; `HeadCells`, `Cut` and `DivPx` added |
| A view | is kept and filled again: `Reset` keeps the room. A test holds zero allocations |
| Choices | count from 1, 0 is none. Channels count from 0 |
| Workspace | `touchui.Workspace` with names; `wsview.WS.Workspace()` and `wsview.WSOf()` convert. "FFT" is `wsview.Spectrum`, "Mask" is `wsview.Compare` |
| Target | `Area` (button, grip, selected trace, trace, plot) in place of `Grip`. A trace is several boxes with one ID |
| Event | `Two` says which gesture of two fingers; `Spread` is one number |
| History | `BackTo(i)` returns how many steps it undid, `i+1` or 0. `Step.Turn` marks a knob's turn: only turns join, two quick drags are two steps |

A whole row in a drawer, a notice and a reading are the panel's strings. They are built when they change, not in every picture.

### D5. The unit check's numbers **[owner]**

Section 13, "Pass limits" and "How large is a pixel?".

### D6. Deep records

The 800 has no `ScreenWindow`, so the engine reads the whole record for every picture: up to just under 10 M samples a channel. At 5 M on four channels that is 40 MB, out of an uncached buffer, for each picture. It cannot reach 25 a second. Slice R reads only what the screen can show. It comes before Bus, Measure and the other workspaces that software draws.

**Pictures do not wait for records.** The interface and the last traces are drawn at the display's pace; a deep record that takes longer only makes new records rarer.

### D7. Small points

- The notice stands in the memory **cell's** place (section 7), not the strip's.
- "Persistence grading" (slice 1) is by age. The halo in the pictures is part of the design: a quarter of the way from the plot's colour to the trace's, optional per trace.
- On a joined trace, the column where a held stretch begins or ends has the held colour. This is the only difference from `render/fine.go`.
- Every document and test that says "Level" or "Width" follows section 10.

### Still unproven on a unit

Nothing in this list may be stated as a fact.

1. The plane at (19,50); `0x0C4` = 804 drawing ten correct divisions, alone or with the `0x08F` pulse; flicker on the change.
2. Our picture covering the plane, and both changing in the same frame.
3. Speed of software traces. The estimate is uncertain by a factor of 2 to 3.
4. CPU clock, core count, cache size, framebuffer write speed; an A53 core being 10 to 15 times slower than the test PC.
5. Readout time per MB; what the DMA compressor keeps.
6. Number of contacts, report rate, trembling at rest; ends of contacts arriving; whether the stray-contact rules are enough.
7. Pixel size and reading distance.
8. The maker's image streaming at 41.7 kSa/s in roll mode; the supervisor's limit of 3 s.
9. `hdcheck` itself: the capture showing both layers, the probe output near 1 kHz, the touch time stamps, the guardian's recovery.

## 19. Decisions after the second wave (2026-12-23)

Slices 3, 4, 5, 6, 9 and R are merged. **Nothing has run on a scope.** What their reports left open is settled here, in the contract files and in tests. **[owner]** marks what a user sees and the owner may want otherwise.

### E1. Undo has one place **[owner]**

In picture 31 "Leave" stands where Undo stands everywhere else. A tap out of habit would leave Focus instead of undoing.

- Undo is at x 964 to 1023 of the head in **every** state. Nothing else ever stands there.
- Focus has, from left to right: channels 0 to 655, trigger 656 to 785, run state 786 to 843, **Leave 844, Picture 904, Undo 964**.
- `HeadPicture` and `HeadLeave` are places of `Frame.HeadCells` and are empty outside Focus.
- Test: `TestUndoHasItsPlaceAlone`, over all states.

### E2. Where targets come from

| What | Place | From |
|---|---|---|
| Tabs, keys, dock cells, drawer, list, lane | the same for every value | `LayoutOf(State)`, the `Frame` |
| Grips: grounds, trigger level, T, cursor flags, zoom window, divider | depends on values | `touchui.GripsOf(&frame, &view, out)` |
| The mark "2 div hidden" | makes room for the grips | `touchui.CutMark(&frame, grips)` |
| Traces, rows of a drawer and of a list | depends on what is drawn | the renderer |

`render.TargetsHD` (slice 7) puts them together. Renderer and hit test both use `GripsOf`; neither works out a place again.

- **A grip is 60 x 60 px and always wholly on the plot.** Off the plot it stands at the edge. Grounds are at the left, the trigger's level at the right, T at the top, cursors in time at the bottom above the ruler, cursors in volts one grip's width left of the level.
- **The grip wins, always. The cut mark moves:** down the plot's edge to the first free place, or beside that column. It never overlaps a grip, so both can be hit in every state (rule T11). The first design had it lying over the level's grip.
- Two grips at one place: the selected channel's is taken.
- A saved picture has no grips and no targets.

### E3. Gaps in the layout, closed

| Gap | Now |
|---|---|
| No state for the saved picture (32) | `State.Print`. It wins over Focus. Four channel cells of 188 px, then trigger with time and date. No key |
| Nothing says that a still plot is panned | `State.Panned`. The plot shows the last 804 of 1000 columns, `Frame.From` is 1.96 divisions, the mark stands at the left. **Software draws it on every board**: no way is known to make the FPGA draw from another place. On a slow unit the panned plot is therefore drawn less often |
| Bars of Zoom and FFT | `Frame.Bar`: 48 px (Zoom), 24 px (FFT, not a target) |
| Time ruler in a low plot | `Frame.Ruler`: 18 rows at the plot's foot; 0 where the ruler is written on the traces |
| The notice in Focus, which has no memory cell | `Frame.Notice`: over CH4's cell and the trigger's. Never over a key |
| One divider for Bus and Measure | `State.SplitRow` is the current workspace's; `HDState.Split` keeps one for each |
| Rows of a drawer | `touchui.DrawerRows` = 7 of `DrawerRowH` = 61 px under a title of 47. `Control.Height` says how many rows a control takes |

**A fault found:** slice 9 took the still plot's window as 8/10 of the ten divisions. The plot shows 804 of 1000 columns. The strip would have been wrong by 0.4 % of the ten divisions. `View.Window` now comes from `Frame.Seen()`, panned too. Test at the seam: `TestHDTheWindowIsThePlots`.

### E4. Contacts

- `Contact.Began` says that a contact lands with this report. Slice 4 had to guess it from distance and time.
- A contact that lands while its number is still down: the end was lost. The old gesture **ends** there and keeps its value **[owner]**. The last place known is where the finger was.
- A contact that moves without having landed gives nothing until it lifts, but it counts for the rule of three.
- `Recogniser.Reset` cancels what is under way: for "Lock touch" and for a panel that was reset.

### E5. Undo's list

- A step names one setting of one channel ("CH2 position"), because turns join by name.
- Undo and Redo set the values shown, never "one more".
- A step whose setting no longer applies: slice 10 sets what it can and says so in the notice.

### E6. Colours

- New token `bus`: slice 9 asked for it and slice 6 did not have it. It is the colour of decoded data. A test asks every colour that a view names from all 40 skins.
- **[owner]** Dark room with colour-blind traces: all four traces are 15 apart, but CH3 and CH4 have only 2.6 to 2.8 : 1 against the plot. The other choice is 3 : 1 for every trace and 14.2 apart. The first is built.
- The colours that the FPGA draws with are the design's, not measured. If a unit has the maker's web colours, ten skins fall below a distance of 20 (worst 15.4).

### E7. Reduced readout

- A lease (bus, spectrum, search) still gets samples in every live picture. Slice R did not halve that rate: three readers (`detectWith`, `busFrame` in `ws_bus.go`, `specFrame` in `ws_spectrum.go`) would lose their last result between. To be done with slices 12 and 13, which own those views.
- Measure takes no lease. On a record of more than 100,000 samples its mean and RMS are worked out from an envelope and are wrong. **Slice 12 has to take a lease for them.**
- The numbers 100,000, 1 M and 4,000 buckets are to be set by U10.

### E8. The way to main

The 800's repository uses new parts of the core (`hal.PartScreenWindow`, `RawAccess.WholeMost`, `render/hdtracebench`): **core first, then the 800.** The two also share one file, the composition of the demonstration (`simdemo/testdata/compositions/open-sds800xhd.json`). Since E9 it is the one main has, so the 800's main stays green with the new core alone. It changes again, in both repositories at once, when E9's fact is set and `demo/profile.yaml` gets `whole_most`.

`hal.PartScreenWindow` belongs to `hal.ReadoutParts` and not to `hal.Features`: the panel explains the features, and the SDS1000DL+ gives the same reason for all of them.

### E9. What a scope does on main before it was checked

Main is what people install. **Nothing unproven on hardware is active there.** The reduced readout is a third board fact, `reducedReadout` in `scopeboard/reduced.go`, false like the two of D1 and under the same rule: whoever sets it to true names the result file of a run on a real unit, which must say `"reduced_readout": "yes"`.

| | false (ships) | true |
|---|---|---|
| Readout | as before slice R: the whole record, in the same register writes and transfer lengths | up to 100,000 samples a channel as samples, more as extremes |
| `hal.ScreenReader`, `RawAccess.WholeMost` | none, 0; `Absent["screen-window"]` says why | there, 1 M |
| Compressor (`0x0D5`) | written by screen reads only, as before | set back to 0 before a piece read |
| Stopped scope | keeps the last live picture, as before | shows the whole record, and reads its own window for a zoom |

- `TestDefaultReadoutIsUnchanged` holds the left column against a file recorded in the tree of 4850cc9: every access to the acquisition registers, the DMA and the open image's engine, and every sample and frame. `TestTheFactTurnsTheReducedReadoutOn` holds the right one.
- **U10 answers "yes"** when, on a stored record of 10 M samples, each of the 4,000 buckets is its samples' extremes in their order, a short stretch read alone is the record's own, and the compressor's behaviour was recognised (only then is it known that the samples it is held against are all of them). "no" when one of the first two fails, else "unknown". A signal without any noise gives "unknown". In the simulator, with the converter's noise modelled, it says "yes"; that is the simulator's word, not a unit's. `hdcheck` turns the reduced readout on for itself.
- **Found with it, on main today:** a piece read does not switch the compressor off. After a compressed read of 10 M samples or more, a full-rate read of the same record is compressed too, if the hardware does what the register's description says. Left as it is, for the reason above; the reduced readout does not have the fault.

### Next wave: 7, 10 and 11 together, then 8

**7, 10 and 11 can start at once.** They share no file: 7 is `render/`, 10 is `uimodel/panel/`, 11 is the 800's repository. **8** starts when 7 has committed `hd_text.go` and `hd_icons.go`, which 7 does first. **12 and 13** wait for 7 and 10: they draw with 7's parts and add gestures to 10's table. Then they can run together. **14** needs only 9 and can start at any time.

The rules "For every slice" in section 12 hold, with branch `hd-touch` as it is now. Read sections 18 and 19 first.

| Slice | Owns | Links | Deferral lines it removes |
|---|---|---|---|
| **7** Frame, head, dock, plot | `render/hd_frame.go`, `hd_head.go`, `hd_dock.go`, `hd_plot.go`, `hd_text.go`, `hd_icons.go`, `hd_targets.go`, their tests, `render/testdata/hd/` | REQ-DSO-401, -402, -404, -408, -410, -411, -416, -417 | REQ-DSO-411 |
| **10** Controller | `uimodel/panel/hd_controller.go`, `hd_gestures.go`, `hd_undo.go`, their tests; one branch each in `panel_dispatch.go` and `ws_view.go` | REQ-DSO-403, -405, -406, -407, -408, -417 | none |
| **11** Board | `hd:app/internal/panel/`, `hd:app/internal/mapengine/`, `hd:app/internal/scopeboard/display.go`, their tests | REQ-HD-017, -018, -019 | REQ-HD-017, -018, -019 |
| **8** Drawer, keypad | `render/hd_drawer.go`, `hd_keypad.go`, their tests | REQ-DSO-401, -408, -409, -410, -416 | none |

**Nobody touches:** the contract files (`touchui/types.go`, `view.go`, `doc.go`, `grips.go`, `gesture/types.go`, `history/types.go`), `layout.go`, `design/`, `engine/`, `hal/`, the small scopes, `Layout.HD`, any golden of today, `render/shell_alloc_test.go`. Something missing: say so.

#### Slice 7, frame, head, dock, plot

- **Gives** `RenderHD` and `TargetsHD` as in section 12. An `HDTracer` keeps room between pictures, so `RenderHD` becomes a method of a small type that owns one; say what you chose. In `hd_text.go` the text helpers for slices 8, 12 and 13. Commit `hd_text.go` and `hd_icons.go` first.
- **Requirements.** Every place from `LayoutOf`, `GripsOf`, `CutMark`; every colour from `design.TouchColour(View.Skin, name)`. Do not use `on-*`, `pick-*`, `tab-on`, `pill-sel*`, `nav-*`. Traces with `render/hd_trace.go`, only where `Frame.Traces` is `BySoftware`; else the plane's area stays transparent. Traces are laid out over 10 x `DivPx` columns from the left of the plot, less `From`, and clipped to it. Whatever acts on release over the plot is a `Button`. There is exactly one `Plot` target, with the plot's full rectangle, last in the list.
- **Tests.** Goldens for scope, drawer still, squeezed and panned, Focus, Print, waiting, no signal, clipping, notice; all 40 skins for two of them; all typefaces for the longest texts ("B − A 277.8 kHz" in the extra cell of 172 px). A reading's size for 0, −385.4 mV, 99.99 kHz, "– Hz" and clipped. Rules T1, T5, T7, T11. Every target at least 47 px, none over another but for grips. At most one allocation for a steady picture.
- **Not:** what is in a drawer (8), lists and bus lane (12), overview, FFT and mask drawing (13).

#### Slice 10, controller

- **Gives** the way from `gesture.Event` to a setting, a step in `history.New()` and a new `HDState`; the same for keys and knobs.
- **Requirements.** One `HDState` a controller, used by one goroutine. `HDState.Layout = touchui.LayoutOf`; `HDState.Frame` is the record that is drawn, held by the fan-out's lock during `HDView`. `Tick` every 10 to 20 ms with one clock. Buttons run `hdActs(s, row)[n-1].run(c)`, choices go through `hdFill.option`. Only a `Button` lights on Press; Hold of a button without a meaning for it is its Tap. A tap on `CutMark` turns `Panned` round; closing the drawer ends it. `Reset` when touch is locked. When the trigger source changes, section 7's rule for the level.
- **Fix with it:** `snapLent` allocates about 1,300 times a call with this scope's profile (`instrument.State.Clone` in `halAnalog` and `halLevels`). REQ-DSO-416 does not hold on a touch picture before that.
- **Tests.** Each row of the gesture table in section 8. A slow fake board ends on the last value. The picture follows a drag in the next frame. Every change is one step with the right name; undo and redo restore it, 500 random changes long (T8). Three contacts restore the value. Every notice ends as section 7 says. A settings row that the key-and-knob work adds gets a place in `hdPlaces`; `TestHDEveryRowHasOnePlace` fails until it has one.
- **Not:** `hd_view.go`, `hd_drawers.go`, `hd_values.go` but for faults (say so), drawing, the board's driver.

#### Slice 11, board

- **Gives** contacts that begin and end truly; the plane's layout from `Frame`; `Board.NarrowPlane` and `Board.FastTraces`, both false.
- **Faults to fix in `hd:app/internal/panel/panel.go`** (read in the code, not run):
  1. `report`: a slot whose tracking id changes inside one report goes out as a move. Compare the ids; send an end, then a landing.
  2. The older protocol without slots (`mtReport`): contacts are numbered by their order in a report. When an earlier finger lifts, the next one takes its number and jumps. Match contacts by their place, or give new numbers and end the old ones.
  3. `SYN_DROPPED` (code 3 of `EV_SYN`) is not handled. Drop what follows up to the next report, read the state of all slots again, end what is gone.
  4. Slots from `maxContacts` up are put on the last slot and mix two fingers. Ignore them, but count them for the rule of three.
- **Plane.** `ByFPGA`: 1000 columns, or 804 only with `NarrowPlane`. `BySoftware`: the plane is blanked. Plane and picture change in the same displayed frame, or the plane is blank until they agree. **While `NarrowPlane` is false no code outside `hdcheck` writes 804 to MAP `0x0C4`**; a test holds that.
- **Tests.** A recorded event stream for each of the four faults. A register trace in the simulator for: open and close a drawer, change to a light skin, Focus on and off, the order of writes. An end after a report was lost.
- **Not:** setting either fact to true; registers that the map does not document; anything on a real scope.

#### Slice 8, drawer and keypad

- **Gives** the drawing of any `touchui.Drawer` and of the keypad, and their targets for `TargetsHD`.
- **Requirements.** Rows from `DrawerTitleH`, `DrawerRowH` and `Control.Height`. The meaning of each `ControlKind` is in the comment of `touchui.Control`: options of an Action are buttons, an empty option keeps its place, a Text without a label is empty. A list and an underlined value are `Grip` areas, because they slide.
- **Tests.** One golden for each `ControlKind` in all its states, on, off, greyed with its reason. Every page of every drawer that `HDView` can give fits, in every typeface. Targets as in 7. At most one allocation for a steady picture.
- **Not:** what a button does (10).

#### After that: 12 and 13

As in section 12, with these additions. **12** takes the lease for Measure's mean and RMS, fills `View.Bus`' cells, `BusList.Cells`, and gives the bus threshold a row (none exists). **13** adds the FFT marker's grip and fills `MaskTest.FailedAt`. Whichever of the two touches `ws_bus.go` (12) or `ws_spectrum.go` (13) makes those readers keep their last result.

### Still unproven on a unit

The nine points at the end of section 18, and:

10. The colours the FPGA draws the four traces with.
11. Whether the plane can be drawn from another place in the record. The design does without.
12. Slice R's three numbers, and whether the compressor keeps extremes.
13. The four touch driver faults: read in the code; no panel has shown them.

## 20. Decisions after the third wave (2026-12-23)

Slices 7 (frame, head, dock, plot), 10 (controller), 11 (board) and 14 (web page) are merged and work together, in the demonstration and in the simulator. **Nothing has run on a scope.**

### F1. One contract

| What | Where, and only there |
|---|---|
| Names of all targets | `touchui/targets.go`. Renderer, controller and page use its constants; a target not in it does not exist |
| Order of a picture | `HD.View` → `RenderHD` → `TargetsHD` → `HD.Shown(targets)`. A finger meets what was last drawn, never what will be drawn next |
| Contacts | `gesture.Source`, taken by the controller's own goroutine with the times the kernel gave them. The board only delivers |
| Drawing loop | `scopeapp/touchloop.go`, for the scope and the demonstration. The board gives a `TouchScreen`: Begin, Show, Blank, Light, Plane |
| A number's text | the renderer's writer; the page calls it (`render.HDValueText`) |

The glyph generator that slice 7 wrote for the large digits stays in `render/`. It is a way of drawing, not a part of the design; the faces it draws follow the order in `design.Typefaces`. The short measurement names ("pp", "rms") stay there too: they exist because a cell is narrow.

### F2. What the view says since

| Gap | Now |
|---|---|
| Date and time of a saved picture | `View.Clock`; empty while the scope does not know the year |
| A copy of the screen (`/api/screen.png`) | has no plane under it, so its traces are drawn by software. The simulator found it without any |
| A drag | `View.Drag` with the value beside the finger, and the ghost of the trace where it was |
| Bandwidth limit | `Channel.Limit`, "20M" behind the probe. Where the cell has no room for both, the probe stays and the drawer has the limit |
| First run | `View.FirstRun`: "No signal yet", with a large Auto setup |
| Zoomed time/div | `View.Zoomed` |
| Tags of maths and reference | `GripsOf` gives M and R1. They open their drawer. They cannot be dragged: maths has no position of its own, and a reference goes with its channel or stays as it was stored (section 25, K3) |

### F3. Truth: a picture that is not of now

- **Old traces are dimmed.** The FPGA's plane cannot dim. While the traces are old (`State.Old`: waiting for a trigger, Auto setup at work) the plane is hidden and software draws the record, dimmed. The same holds for a stopped record under changed settings.
- **Reading is not waiting.** The engine is "reading" around every record. After 150 ms that counted as busy, and the plane was taken away for a moment, on a deep record with every capture. A running scope now stays Running; after a second the run cell says "Reading a record". Found in the simulator.
- **A held record keeps its volts.** Scale, position and probe factor go with the capture. Turning V/div on a stopped scope makes the trace larger or smaller, and Vpp stays what it was. Before, Vpp doubled.
- The menu interface of the scopes with F-keys still has that fault: its readings on a stopped record use the settings of now. To be fixed there.

### F4. Words **[owner]**

One name per thing. Where the design is silent, the small scopes' word is taken.

| Seen | Decided | Why |
|---|---|---|
| "MS/s, kS" or "MSa/s, kpts" | **MS/s, kS** | the family's words |
| "Busy" or "Auto setup, 3 of 5" | **Auto setup / Tap to stop** | says what goes on and how to end it. The steps cannot be counted beforehand, so no "3 of 5" |
| "Not triggered" or "No trigger" | **No trigger** | the design's |
| Mask: "Tested, Failed" or "Failures, Passes" | **Mask test, Failures, Passes** | the design's; "Failed" remains the verdict |
| Skin of the pictures | **night**, the look the 800 has | the frozen pictures were compared with a warmer grey, which is another skin. No colour was changed |
| Bus cell: bit rate | **not there yet** | most decoders do not measure it. Packets and errors only, rather than a rate that is guessed (slice 12) |

### F5. Every key does what it says

`TestHDWhatIsDrawnDoesWhatItSays` draws every workspace with the real renderer, plain, in Focus, zoomed and with every page of every drawer, taps everything drawn (about 8,700 taps) and compares the next view with the name. It found:

- − and + of Delay went against the number shown. Keys, slide and Adjust now all go the number's way.
- In a mask test, a tap on another channel did nothing and said nothing. It now says which channel is tested.
- A finger that rests longer than 10 s was given up. A resting finger is now reported on.

### F6. Cost

Instructions for one picture, on the PC, in millions: scope 5.02, zoom 5.47, measure 4.23, focus 4.71, maths 3.82, plane (traces by the FPGA) 3.76, bus 2.53, FFT 1.32.

- **The budget of 20 ms on the scope is not proven.** Instructions on a PC are not milliseconds on the scope. U6 and `hdtracebench` give the answer.
- Two cuts: the search for a record's extremes, a quarter of the time, uses arm64's vector unit (6 to 7 times as fast under emulation, not timed on a scope); and a glyph's soft edges are worked out once (0.2 to 0.35 M a picture).
- `TestHDPictureCost` fails when a picture takes 10 % more instructions than it did. It needs the kernel's counter and skips with "NOT TESTED" without one; `HD_COST=1` turns that into a failure.
- Keeping unchanged strips (`render/strip.go` on `cml-dl-gui-perf`) is not used. It is not on main and works on 16-bit pictures. Head and dock are the place for it, after it is on main.

### F7. The reader of the touch screen

Superseded by section 23, I2.

### F8. Known, and left

- Inversion by SCPI: the record arrives inverted, but the ground tag and the readings do not know it.
- Screen and page each keep an undo list. A step made on the page cannot be undone on the scope; the scope's own can be undone from the page (section 23, I3).
- Lock touch cancels a gesture under way only when the board asks for it.
- The first of the two taps for Focus says "Tap twice for Focus", and that stays up in Focus for its seconds.
- Peaks from 1 MHz read "1000 kHz". The Video trigger's Slope is offered and does nothing. The V axis can read "0.5001".
- `TestRenderCursors` depends on the test before it (`-shuffle=1`). Fixed on `cml-dl-gui`.

### Next wave: 8, then 12 and 13 together

Read sections 18 to 20 first. The rules "For every slice" in section 12 hold.

**8, drawers and keypad.** Today an open drawer is an empty panel with a coloured edge **whose controls already work**: rows and targets are there, only the drawing is missing. Owns `render/hd_drawer.go`, `render/hd_keypad.go`, their tests.
- Draws each `touchui.ControlKind`, all states, greyed with its reason; the undo list, which has to scroll; "New since" marks; the keypad.
- The targets come from what is drawn. `hd_rig_test.go` has the stand-in to replace; `TestHDWhatIsDrawnDoesWhatItSays` must then pass without it.
- Goldens 02 to 16, 33, 37 to 40 against the frozen pictures. Budgets for `plane_drawer` and one full drawer in `hd_cost_test.go`.
- Until 8 is in, the layout must not be offered to an owner.

**12, Bus and Measure.** Lane, packet list, measurement table with statistics. Leases for mean and RMS (E7), a bus rate where a decoder measured one, a row for the bus threshold, detection again without going through the drawer.

**13, FFT, zoom, mask, search.** The FFT's plot (empty today), marker with its grip, harmonics, distortion; the mask's band and `FailedAt`. Peaks in the right unit.

**Then, to a complete instrument:** one undo list for screen and page; inversion known to view and tag; fine steps for V/div; the drawn help page; the held plot's menu; Lock touch from the core; the unit check (U1 to U10) and the three board facts; the default.

### Review of the working build

Usability can be reviewed now on Scope with drawers closed: head, dock, drag, zoom, cursors, Focus, undo, knobs, notices, the web page. **Do not send reviewers into drawers, Bus, Measure's table, FFT or Mask before 8, 12 and 13:** they would report what is not drawn yet.

Start (from the core's work tree, with the 800's beside it):

    go run ./cmd/dsodemo -profile ../open-sds800xhd/demo/profile.yaml \
        -demo ../open-sds800xhd/demo/demo.json -listen 127.0.0.1:18090

- `http://127.0.0.1:18090/demo/` is the bench: the scope's front, keys, knobs and screen. The mouse is one finger.
- `http://127.0.0.1:18090/` is the scope's own web page.
- Two fingers, or a script: `POST /api/sim/input`, `{"touch":{"x":400,"y":300,"id":0,"gesture":"down"}}`, then `move` and `up`, `id` 1 for the second finger. Keys: `{"panel":"run"}`. Knobs: `{"panel":"vscale","detents":-1}`. The picture: `GET /api/screen.png`.

What to try, without help from us:

1. First look: which channel is selected, what is the scope triggered on, is it running?
2. Move CH2 up two divisions. Make its trace larger. Put it back as it was.
3. Set the trigger where the edge of CH1 is halfway. Wait for a trigger that does not come: is it clear that the trace is old?
4. Measure the time between two edges with the cursors, by finger and by knob.
5. Stop. Look at one edge closely. Find the way back to the whole record.
6. Give the whole screen to the traces, change V/div there, save a picture, leave.
7. Touch with a palm or three fingers: does anything change?
8. Do 2 and 3 with the knobs only, then on the web page.

What to judge in the pictures: is the selected channel seen from 1 m; is a number mistaken for another; does anything jump between two pictures; are 0.00 V, "–" and an old value told apart; the four colours for a colour-blind reader. Each finding with the state, the place and what was expected.

## 21. Decisions after the fourth wave (2026-12-23)

Slices 8 (drawers, keypad), 12 (Bus, Measure) and 13 (FFT, Mask, Zoom, Focus, Print) are in. Every workspace and every drawer is drawn and works. **The working build can be reviewed as a whole now, in the simulator and in the demo.** Nothing here has run on a real scope.

### G1. Drawers are laid out by kind, not in fixed rows

Rows of 61 px at the full width made the frozen two-column drawers impossible. `touchui.ControlRects` is the one place that gives every control its rectangle; layout, drawing and targets all use it.

| Seen | Decided |
|---|---|
| Tools and Readings as tiles | Two columns of tiles. Tools is one page: 12 tiles under the headings View, Analyse and Instrument. Readings are two pages |
| A choice of four long names | Rule `touchui.LongNames`: when the names do not fit in one row, a choice gets two rows, or becomes a stepper where the drawer has no room. Tested in all five typefaces |
| Memory showed nothing chosen | The list is Auto, the decades, the deepest, and always the depth that is set |
| Undo could not scroll and had no ages | It scrolls under the finger. Each step says how long ago it was |
| The keypad was drawn and could not be reached | A tap on a number opens it. The limits and units come from the row. Numbers, delays, bytes and addresses can be typed |
| "Bytes to match" and Help led to a refusal | Bytes to match has the hex keypad. Help is greyed: "It is on the web page" |
| "New since" marks | **Dropped.** Only our own plan of the waves named them; the frozen design does not have them, and nothing records when a setting was new to somebody |
| Row names | One name everywhere: "+Width" and "−Width" also in the trigger's rows and notices |

### G2. Texts fit by construction

- A long notice goes on below the head, up to four more lines. It is no longer cut.
- `TestHDDrawersOfAWholeScope` runs the 800's profile, opens every page of every drawer in every workspace, for every trigger type, protocol, layer and choice, and checks every text in five typefaces.
- Skins change colours only; the drawn controls are compared with goldens in four skins.

### G3. Trigger types: why the demo has two and the scope has all

- The **demo** (`dsodemo`) runs on a software board that can only trigger on edges and pulse widths, so it offers these two. That is right.
- The **scope** and the full simulator offer 18: Edge, Pulse width, Slope, Video, Window, Interval, Dropout, Runt, Pattern, Qualified, Nth edge, Delay, Setup/hold, I²C, SPI, UART, CAN and LIN are chosen one by one by finger in the simulator (area `touchwalk`).
- That found a real fault: **Pattern, Qualified and Delay could not be chosen**. As the scope has them by default, no channel counts in the pattern, and the qualifier is the edge's own channel; the board refuses both. Chosen on the touch screen they now get the trigger's channel, and another channel as the qualifier. Settings that can run stay as they were. SCPI had the same fault; section 22, H2.
- What a pattern or a qualifier consists of cannot be set on the screen yet, only by SCPI and on the web page. The drawer says so: "This type's limits cannot be set here".

### G4. Truth

- A measurement that needs the samples asks for them (`LeaseMeasure`). From a reduced record mean and RMS show "–" rather than a value that is off.
- The FFT's list goes grey one second after its last spectrum, not at once: a spectrum is not worked out for every picture.
- The mask's band stands at the trigger, and the two outermost columns are not tested and not drawn.
- A mask test that was paused goes on as it was. "Stop" became "Go on" before.

### G5. Cost

Millions of instructions for one picture on the PC, measured after the cuts. The budget is 10 % above.

| Picture | Measured | Budget |
|---|---|---|
| Scope | 4.79 | 5.3 |
| Cursors | 4.80 | 5.3 |
| Zoom | 5.24 | 5.8 |
| Measure; with Add open | 5.30; 5.63 | 5.85; 6.2 |
| Bus; long list | 3.50; 5.57 | 3.9; 6.15 |
| FFT; log; in Focus | 3.53; 3.56; 2.57 | 3.9; 3.95; 2.85 |
| Mask; failed | 3.43; 3.53 | 3.8; 3.9 |
| Focus | 4.57 | 5.05 |
| Maths | 3.79 | 4.2 |
| Traces by the FPGA; with a drawer | 3.53; 3.83 | 3.9; 4.2 |
| Readings; types; keypad | 4.02; 3.77; 3.78 | 4.45; 4.15; 4.15 |

Of the four budgets that slice 8 had raised, maths is back at 4.2 and the drawer over the plane at 4.2 (it wanted 4.45 and 4.6), after soft edges are worked out once for each word. FFT and Mask cost more than in section 20 because they were empty then. As before: instructions on a PC are not milliseconds on the scope.

### G6. Known, and left

Reviewers need not report these.

- The demo offers two trigger types (G3). What a pattern, a qualifier or a delay consists of, and the limits of Window, Interval, Dropout, Runt, Nth edge and Setup/hold, cannot be set on the screen.
- The Trigger drawer offers Slope and level for types that have none: Video and the bus types.
- Spectrogram, Bode and Sound can be chosen, have settings, and have no picture on this scope; the plot says so. X-Y has none either: its key is dim and says that it is on the web page.
- The packet list keeps packets of earlier captures; their time is "–".
- The bus's bit rate is not shown. Help and the held trace's menu are not there. V/div has no fine steps.
- In a running mask test that goes on after a failure, the plot does not mark where; only "Stop" marks it. Captures that were not tested are not counted.
- Print has no marker readout. A harmonic's name can be missing at the left edge of the spectrum.
- A frequency whose period is half the window or longer changes between a number and "not periodic".
- Screen and web page have an undo list each; the page can also press the screen's Undo (section 23, I3).
- Inversion by SCPI: ground tag and readings do not know it. This scope cannot invert by itself.
- Pictures need a USB stick; the demo has none, and the button says so.

### G7. Review of the working build

Everything may be reviewed: all five workspaces, every drawer, the keypad, Undo, Focus, the web page. How to start it: section 22, H3. Not a subject: speed and the feel of touch, which only a scope can show.

Tasks, without help from us. Note for each: done or not, wrong taps, where the person looked first.

1. Which channel is selected, what is the trigger, is it running?
2. Move CH2 up two divisions, make its trace larger, put both back as they were with one control.
3. Set CH1 to exactly 2 V/div by typing. Type a value that is not allowed.
4. Set the trigger on the falling edge, halfway up. Then to pulses shorter than 1 µs.
5. Read rise time and duty cycle of CH1. Keep both on the screen. Remove one.
6. Measure the time between two edges with the cursors, by finger and by knob.
7. Look at one edge closely, move along the record, go back to the whole.
8. Channel 3 carries a bus: find out which one and what it says. Set it up by hand as UART, change the speed, look at one packet, show only errors.
9. Find the frequency and level of the third harmonic. Look at the lowest 10 % of the spectrum.
10. Build a mask around CH1 that stops when it fails. Make it fail (move the trigger level or the delay, or make the tolerance small). Say where it failed, then go on.
11. Compare min, max and deviation of two measurements. Start the statistics again.
12. Store a reference, change the scale, compare, clear it.
13. Go back to how it was five steps ago.
14. Save a setup, change a lot, recall it.
15. Give the whole screen to the traces, change V/div there, leave.
16. Change to the light look. Is every state still told apart? Repeat with the colour-blind traces.
17. Do 2, 4 and 6 with keys and knobs only, then on the web page.

Judge the pictures by section 20's list. Pictures of the simulator's walk through every workspace, drawer page and trigger type: `handover/shots/hd/sim/walk-*.png`.

### G8. What comes next

Section 22.

## 22. Decisions after the merge with main (2026-12-23)

### H1. The simulator is the proof

- There is no unit to check on, and none is planned. The full simulator runs the scope's own program for its own processor, on models of the board, the FPGA's registers, the key matrix and the touch controller. It is what the layout is judged by and what a change must pass: areas `touchwalk`, `touchgui` and `trigchoose`.
- `narrowPlane`, `fastTraces` and `reducedReadout` stay **false**. The simulator cannot make one true: it was written from the same documents as the program, so it would only repeat a mistake in them.
- What it cannot show is in "Still unproven on a unit" (sections 18 and 19): the panel's real glass, colours, speed, flicker. Nobody may state these as facts, in a text or on the screen.
- Whoever has a unit can answer them with `hdcheck` (`UNIT-CHECK.md`). A result file is welcome and changes a board fact; nothing waits for it.

### H2. Trigger types that need a second channel

Pattern, Qualified and Delay were refused with the scope's own defaults, from the screen, the web page and SCPI alike: the choice was taken, and undone a moment later when the board refused it. `instrument.State.ChooseTrigType` now gives a chosen type what it cannot run without: the channel the trigger watched, high, or another channel as the qualifier. It replaces the touch layout's own rule (G3). The factory defaults themselves are unchanged. Area `trigchoose` chooses all 18 types from the sheet and these three by SCPI.

### H3. Review target: the full simulator

`make simlab` has a front panel with keys, knobs and the live screen, which takes taps, strokes, long presses and pinches. `SDS800XHD_SIMSRC` names the simulator's source when the workspace's own does not build with this checkout.

    cd /home/labeth/ws/wt-cmldlgui/hunt/hd-int/open-sds800xhd
    SDS800XHD_SIMSRC=/home/labeth/ws/wt-cmldlgui/hunt/hd-int/simsrc make simlab

- `http://127.0.0.1:8090/` is the bench: front panel, screen, signal generator. `http://127.0.0.1:8080/` is the scope's web page.
- The mouse is a finger: click, hold, drag. The wheel over the screen is a pinch; with Shift the fingers lie one over the other. Keys and knobs: click; drag or scroll.
- A stroke reaches the scope when the finger lifts, in the time it took. So a drag cannot be watched while it goes on; the demo shows that.
- One run lasts five minutes. The bench starts the next by itself; settings and signals stay, the undo list does not.
- The scope's program runs many times slower than on a unit. Judge nothing by its speed.

The **demo** answers at once, and is the better place for dragging, but its board triggers on edges and pulses only (G3). From the core's work tree:

    go run ./cmd/dsodemo -profile ../open-sds800xhd/demo/profile.yaml \
        -demo ../open-sds800xhd/demo/demo.json -listen 127.0.0.1:18090

`http://127.0.0.1:18090/demo/` is its front, `/` its web page. The tasks are in G7, what is known in G6.

## 23. The touch layout is the interface (2026-12-23)

### I1. One interface

The owner's decision: this layout replaces what was there. A scope with a touch screen and no F-keys has it, always (`panel.TouchFirst`); there is no switch, no second layout and no way back inside the program. The demo and its page show it as well.

### I2. The reader of the touch screen

There is one reader (`app/internal/panel/touch*.go`). **It has never seen a real touch screen.** It is built so that whatever the driver sends, no contact is held for ever and nothing waits for it:

| What goes wrong | What happens |
|---|---|
| Events lost (`SYN_DROPPED`, a torn read) | The slots are read from the driver; without slots every contact ends |
| A lift that never came, without a word of it | After a second's silence the driver is asked; a finger it no longer has ends |
| A finger that rests for 30 s, whatever the driver says (water, a fault of the controller) | It ends, and what it was doing with it. The next finger in its place counts |
| A place off the panel | The nearest place on it |
| A report without its end, a landing and lift within one report, more contacts than are followed | Into the next report; none; they count for the rule of three only |
| A flood of events | Moves merge in a queue of fixed size; when it is full all contacts end at once. The screen never waits for the reader, nor the reader for the screen |
| The device fails or vanishes | Its contacts end. It is opened again after 0.1 s, later every 5 s, for as long as the program runs |

Proven by made-up streams, 200 random rough ones and a fuzz test; the simulator adds the real kernel's input layer. Nobody has recorded a real panel's stream.

### I3. Everything without a finger

Keys and knobs do what sections 5 and 8 say. What else a finger can do is on the web page: every control of every drawer, and one more group, **The scope's screen**: workspace, Undo and Redo of what was changed at the scope, all packets or errors only, the chosen packet's keys, the divider between trace and list. So a scope whose touch screen does not work is still a whole instrument.

Without another way are only: the scroll place of a list (Navigate's arrows move the choice through it instead), panning a plot of which a drawer covers two divisions (Menu closes the drawer), and which reading stands first in a channel's cell (holding its tile in Readings).

### I4. What this layout does on a real scope today

`narrowPlane`, `fastTraces` and `reducedReadout` are false until somebody has seen otherwise. So:

- A drawer beside Scope or Mask leaves 8 of the 10 divisions in sight, says "2 div hidden", and a tap there pans. The FPGA draws the traces.
- Bus, FFT, Measure, Zoom, a panned plot and the skins with traces of their own colours are drawn by software, at a speed nobody has measured. Records are read whole; deep ones take long.

### I5. What the earlier interface drew and this one does not

X-Y, Spectrogram, Bode and Sound have no picture on the scope's screen; the web page draws them. This is open work, not a decision to do without.

### I6. A record of another time/div

After a change of the time/div, on a held record or until the first new one is there, the record is stretched about the trigger, so that it stands where the axis says. The FPGA cannot do that, so software draws until records come steadily again; then the plane is back. (Found on the demo: at 1 s/div a 1 kHz square stood ten seconds long under an axis of seconds.)

## 24. Decisions after the third reviews (2026-12-24)

Two reviewers used the working build again: visual 8.0, usability 6.0. What they found is repaired, and a test holds each repair.

### J1. A verdict or a reading that is not known is not given

- The mask says "Not testing" with what changed ("CH1 position changed", "Build new") after any setting that moves the picture: scale, position, probe, invert, time/div, delay.
- A rise time of fewer samples than can carry one is "< 2.00 ns", in the dock, the table and on the plot, from one source.
- Auto-detect does not call a sine PWM, and says when it replaced the trigger.
- Figures dim only after a second without a new one; they do not blink.

### J2. Stopped looks stopped **[owner]**

Stopped fills the run cell in the foreground's colour, Waiting in the trigger's (by day in a light amber, where the trigger's dark red read as an error), always with the word. This departs from the neutral mark of section 3: a scope that has stopped is seen from across the room.

### J3. Lists

- The commonest first: the five protocols that most people mean open the protocols' list, in order of use; the rest follow in the sheets' order.
- Setups is a list of its 20 places, "Setup 1" or "Empty 2", eight a page; the page row names the next as "Setups 9 to 16". What can be done with the chosen one stands below: "Save in 2", or Replace and Recall.
- The limits of a pulse read as what they are: "Shorter than 1.00 µs".

### J4. Cursors

- Adjust moves the active cursor by one pixel a detent, and faster in a spin. The keypad takes any place.
- The cell in the dock shows A, B, Δ and 1/Δ. The drawer's rows are hidden while the cursors are off.

### J5. What a change keeps

- V/div on a knob, a pinch or a key keeps the zero where it stands on the screen; the position in volts follows.
- Another type of trigger keeps the level, wherever the new type has one.
- Default setup switches on channel 1 alone.
- Default setup puts the trigger's level at the middle of CH1's signal: at 0 V first, so that a picture comes at once, then at the middle that the captures of the settled inputs agree on for 150 ms; without a signal in the first second it stays at 0 V. The level belongs to the step: Undo takes it back with the rest, Redo gives the middle.
- Statistics of a measurement go on when another is added or removed. When one of the captures counted was clipped or had too few samples on the edge, Mean, Minimum, Maximum and Deviation say so instead of a number, until "Reset statistics".
- The reference's cell names the scale it is drawn at, which is the channel's; another one that it was stored at is in the title ("Stored at 1.00 V"). A channel that was off is not stored.
- Switching a channel off stops what else reads it (bus decode, maths, FFT source), so that the other one has the full rate; the notice names it. Only a bus trigger that needs the line keeps it sampled.

### J6. One look, one meaning

- The dotted underline stands under a number that opens the keypad, and nothing else.
- A tile with a slide is a switch (Zoom, Focus, Lock touch), one with an arrow opens a drawer, a filled one acts. Cursors, Math and Reference say "On" when they are.
- "Channel off" stands apart from the choices above it: the gauge "Range used" is between it and Probe.
- A report in the head opens what it reports on when it is tapped.

### J7. Known, and left

- The web page is one page for all scopes and has the small scopes' words: Spectrum for FFT, Compare for Mask, Vpp for Peak-peak, Autoset for Auto setup, Offset for Position, and a sample rate for each channel. Section 10 is not kept there.
- That holding a reading's tile puts it first is said in the guide, not on the screen.

## 25. Decisions after the fourth reviews (2026-12-24)

Visual 8.6, usability 7.0. What was found is repaired, and tests hold the repairs.

### K1. The cursors' channel

- The voltage cursors read in the selected channel's volts, and the cell names the channel. They keep their place on the screen when another channel is selected; that is no setting and no step of Undo.
- The cell has at least three digits, and names 1/Δ.

### K2. Pressing again is not undoing

On this scope Undo undoes. "Recall" and "Default setup", pressed again, do the same thing again.

### K3. References

- "Scale and place" has two choices. "With channel": the reference is drawn at its channel's scale and position, to compare with it. "As stored": it keeps the scale and position it was stored at, and stands apart from the live trace.
- "Store now" over a reference that is in use asks first, as Setups does.

### K4. The mask on the plot

- The mark of a failure stays within the plot. When the whole record fails, the plot is not flooded; with "Go on" a failure leaves a quiet mark too.
- Without a mask the plot says so, and that "Build new" makes one.

### K5. The FFT says what would help

When the record is too short to tell the tones apart, the plot names the time/div that would do. A tap near a peak takes the marker there. With both markers at one place the cell says "R is here: drag one".

### K6. Smaller things

- All drawers have one page row, whether of two pages or five.
- A reason that has no room beside its row's name stands in the row, in the same letters. A stepper's name stands above its keys, on or off.
- A button that cannot be used now keeps its name, in grey.
- The chosen channel's button has the channel's colour, unmixed, under it.
- One finger drawn across the zoomed plot, the FFT or a held packet moves nothing, and a notice says that two fingers move the view.
- A press of Run/Stop that stops has no notice: the run cell says it.
- The delay goes to five divisions on each side; a longer time/div shows the rest of the record, also of a held one, and Zoom goes into it from there. The notice at the end says so. The scope places the trigger as a share of its screen, and more than that is not proven on a unit.

### K7. Known, and left

- Dark room for colour-blind eyes: seven colours that three kinds of colour-blind sight can tell apart do not fit into so little light. The trigger stays violet (no warm colour comes nearer than 9 to the floor of 15), and CH3 and CH4 have contrasts of 2.6 to 2.8 instead of 3.
- In the table of measurements a deviation has its own prefix: in the row's it would mostly read 0.

### K8. Open until a unit exists

The interface is a showcase until it has run on a scope. What made it say something wrong, or lose somebody's work, is repaired. These things are left, and nobody works on them now:

- X-Y, spectrogram, Bode and sound are not drawn on the screen. Their buttons are grey with the reason, and the web page has them.
- The delay stays within five divisions on each side.
- Nothing on the screen says that the Quick key undoes.
- A bus speed that is not in the list, and the span of the FFT, cannot be typed. When a low speed is wrong the bus page says "check the lines" and does not name the speed.
- Some targets are lower or narrower than 48 pixels: Add, "Reset statistics", "Errors only", and the units on the keypad.
- In Reference and Trigger, a key without a value reads "–".
- The dock's cells are not composed anew for each workspace, and the frequency gives up a line in the narrow one.
- The finest shapes of the icons, and the space around the rows of the packet list.
- The FFT does not choose a longer record on its first view; it says which time/div would do.
- Tuning by hand and eye: how firm a hold must be, how far a finger may slip, and how fast a pinch zooms are values from the simulator.
