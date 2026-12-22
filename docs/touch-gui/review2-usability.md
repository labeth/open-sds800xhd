# Usability and interaction review, round 2: SDS800X HD touch proposal

Independent reviewer, not the designer and not the round-1 reviewer. I viewed all 35 states, their `_touch` copies, all `alt_*` and `skin_*` pictures and `overview.png`. Heights and positions marked "measured" were read from the pixels.
"By rule" means that only the text says so and no picture can prove it. Touch counts are my walk-throughs, not user tests.

## Score: 7.3 / 10

The structure is now sound and most round-1 defects are really gone, but the pictures still contradict themselves in places where an instrument must not (hidden time, moving trigger, two values for one reading).

**Ceiling for a static prototype: about 8.5.** Drag feel, stray contacts, latency, trace rate and legibility on the glass need a working instrument.

**Ready to build? Yes, after named fixes 1 to 8 below.** Fixes 1 to 7 are drawing and rule changes; 8 needs one more picture. None changes the frame. Slices 0 to 2 can start now.

## 1. Round-1 defects

22 fixed, 8 partly, 0 not fixed, 0 worse.

| # | Item | Verdict | Evidence |
|---|---|---|---|
| 1 | Readings too small | PARTLY | 20 and 16 px in 01. With maths (15) the second reading is 10 px again, the round-1 size; Focus (31) has 14 and 12 px |
| 2 | Focus hides the knobs' channel | FIXED | 31 |
| 3 | No way back to a drawer | FIXED | Arrow in the tab: 17, 30 |
| 4 | Drawer overflow | FIXED | Pages: 07, 09, 10, 20, 21. The page row's wording is a new problem (10) |
| 5 | Undo above Close | FIXED | X at the left everywhere |
| 6 | Stray contact | PARTLY | By rule. The selected trace stays live over its whole width; the notice (02) helps |
| 7 | Undo is blind | PARTLY | Good list (06), but the button names nothing and nothing shows that it can be held |
| 8 | Pinch and drag differ | FIXED | By rule |
| 9 | Selecting costs a drawer | FIXED | By rule; not visible on screen (12) |
| 10 | Mark like a power button | FIXED | Clearly a knob now |
| 11 | Knob roles unseen | PARTLY | No V in the channel drawer (03), no mark on Level (07), none on the active cursor (30), and "A" collides with cursor A (29) |
| 12 | Cursors not exact | FIXED | Snap and magnifier (29) |
| 13 | Measure: remove, reset, scroll | PARTLY | Remove and Reset exist (23). What Add opens is not drawn |
| 14 | Dock contradicts Measure | PARTLY | The rows are there, but the values disagree (3) |
| 15 | Ambiguous packet trigger | FIXED | 18 is excellent |
| 16 | Error tools vanish in setup | FIXED | 19 |
| 17 | Old readings look live | FIXED | 34, 35 |
| 18 | Peak numbers | FIXED | H1 to H7, S1 |
| 19 | No absolute level | FIXED | Choice in the drawer, rms in the dock |
| 20 | Zoom exit and factor | FIXED | 28 |
| 21 | Mask words and states | FIXED | 25 to 27; "Test on" is unclear (22) |
| 22 | Hidden target conflicts | FIXED | The cited ones. Grips now overlap in Measure (18) |
| 23 | Edge rule against grips | FIXED | By rule |
| 24 | No clean picture | FIXED | 32 |
| 25 | Bus threshold | FIXED | 19 to 21 |
| 26 | Dock halves look alike | FIXED | Faint line, enough |
| 27 | Default setup | PARTLY | Gone from Tools, but its new place is not drawn |
| 28 | Keypad marks | FIXED | 04, 12 |
| 29 | Run mark colours | FIXED | Mark is the state |
| 30 | Odd words | PARTLY | The three cited are gone; new ones came (22) |

## 2. The eleven tasks

| # | Task | Touches | Result |
|---|---|---|---|
| 1 | Power on, read 3.3 V 100 kHz | 1, or the Auto key | Very good. "No signal yet, Tap for Auto setup" (33) is the best new idea. Was 2 |
| 2a | Add and arrange CH2 by touch | 3: tap, drag, pinch | Good |
| 2b | The same by knobs | CH2 key, 2 knobs | Good; the V mark follows (02) |
| 3a | Edge, CH2, falling, 1.2 V | 8, or 3 and the Level knob | Good. Still unsaid: what happens to 6.00 V when the source changes |
| 3b | Then pulse width | 2 more, about 4 per limit typed | Works. But the head still says "Edge, Auto" with an edge symbol (09, 10), and Mode moved to page 2 |
| 4a | 2.5 V/div | 6; 7 if the channel is not selected | Good |
| 4b | Delay 230 us | 6 | Good; limits shown |
| 5 | I2C: error, trigger, zoom | 5: Bus, Auto-detect, error row, trigger, run. Zoom 0 | Best flow in the proposal. The time column and T are wrong (2) |
| 6 | Rise time, +5, -1 | 3, then about 7, then 2 | Statistics free, removal clear. The adding step cannot be judged (8) |
| 7 | Time between edges | 2 and 2 drags; Cursors key: 1 and 2 drags | Good. Which channel wins when two edges coincide, as here, is unsaid |
| 8 | FFT peak | 1, or 2 for another peak | Very good |
| 9 | Mask: build, run, clear | 3 | Good. Progress of the 64 captures is not drawn |
| 10 | Clean screenshot and back | Print key 1, back 0; by touch 4 with Focus | Good. No "saved as ..." or "no USB stick" message is drawn |
| 11 | Recover | Hold Undo and tap a step: 2; Auto setup 2; Default about 3 | Much better, if the user discovers the hold |

## 3. New ideas of round 2

- **Bigger dock readings: right, but at the limit.** Four channels fit. "385.4 mV pp" fills its cell to the edge, so "-385.4 mV" or a word such as "Overshoot" will not fit. With maths, 15.93 V is drawn 11 to 12 px high (measured) and 385.4 mV 10 px: **the text size depends on the value**. A reading that passes from mV to V will change size. That is the jumping the owner hates.
- **First tap selects, second opens: keep, but show it.** It matches the CH keys. Nothing on screen tells it, and a first tap on readings of an unselected channel only selects. One small arrow in the selected cell would teach it.
- **Knob mark: good shape, incomplete use.** See 5.
- **Pages: better than scrolling.** The row names the *other* page above "Page 1 of 2", so it reads as this page's title.
- **Named Undo: strong list, unclear rule.** The top step is marked "now", yet "Tap a step to go back" does not say whether the tapped step is kept or undone.
- **Range edge on dock cells: noise as drawn.** No label, no scale. CH2's edge touches CH1's reading and seems to belong to it. The same coloured edge on a drawer means ownership. Clipping (35) is understood only because the word "Clipped" stands there. Keep the clip warning; move the gauge into the channel drawer with a label.

## 4. Smallest informative texts

Measured, at 6.7 px/mm and 600 mm. Guide value 16 arc minutes; limit of sight about 5.

| Text | Height px | mm | Arc min |
|---|---|---|---|
| Labels, tabs, rulers, "10x", sample rate, notice line 2 | 10 | 1.5 | 8.6 |
| The same in small letters ("pp", "write", packet meaning) | about 7.5 | 1.1 | 6.4 |
| Second reading with maths, mV range | 10 | 1.5 | 8.6 |
| Statistics; Focus V/div | 12 | 1.8 | 10.3 |
| Focus frequency; V/div in the dock | 14 | 2.1 | 12.0 |
| For comparison: second / bus bytes / first reading | 16 / 18 / 20 | 2.4 / 2.7 / 3.0 | 13.7 / 15.4 / 17.1 |

The design document's arithmetic is honest. Labels are acceptable near the glass only. Packet meanings and the notice carry information, not labels, and should be 16 px type. Focus is the view for reading from a distance, and has *smaller* readings than the normal view.

## 5. Consistency over the 35 states

Same place, same thing: tabs, run cell, trigger, time, Undo, X, Tools, channel order. This is a real strength.

| Breaks | Where |
|---|---|
| Trigger type and mode differ between head and drawer | 09, 10 |
| Delay is "Delay 0 s" or only "+235 us" | 01 against 17 to 22 |
| "6 of 11" counts rows shown; "5 of 10" is the chosen row | 23 against 17 |
| Peak-peak / Pk-pk / pp; Rise / Rise time; Least, Most / Minimum, Maximum | 23, 05, 01 |
| "Reset 24" / "Zero counts" for the same act | 23, 26 |
| A switch that is On looks exactly like a choice, against section 4 | 16, 29 |
| Mode, Numbers and Auto-detect change page or vanish by type | 07/10, 19/20/21 |
| Greyed with no reason (Interleave); reason given but not greyed (Roll) | 13, 11 |
| "A" means Adjust, cursor A, reference A, maths operand A and I2C acknowledge | 15 to 18, 29 |

## 6. Ranked defects

**Blocker** (settle before slice 3)

1. **Hidden time is not shown, and the document says it is.** `03` to `14`, `29`, `35`. DESIGN section 4 claims that the memory strip shows the smaller window truthfully. Measured, the window is at x 851 to 869 with the drawer open *and* closed. Nothing tells the user that 20 % of the visible time is gone. *Fix:* correct the strip; whenever divisions are hidden, put a mark at the cut edge ("2 div hidden"); see section 7 for the default.

**Major**

2. **The trigger moves when a packet is chosen.** `17`, `18`: the record is held, yet T and time zero jump from packet 05 to 06, and every time in the list changes (05: 0 s, then -590 us). *Fix:* T and list times stay fixed to the record's trigger; show "since previous" as a separate value if wanted.
3. **One reading, two values on one screen.** `23`: CH1 peak-peak 15.844 V in the table, 15.93 V in the dock; CH2 5.2917 against 5.365 V. *Fix:* one value source, rounded for the dock; add a test.
4. **The head contradicts the trigger drawer.** `09`, `10`: head "Edge, Auto" and an edge symbol; drawer "Pulse width", "Normal". *Fix:* draw the head from the same state; symbol per type.
5. **Knob marks are incomplete, and one misleads.** `29`: the B row reads "(A) B", so it seems to be cursor A. `30`: no mark although Adjust moves a cursor. `03`: no V at Scale and Position. `07`: Level unmarked. `11`: Adjust is spent on Delay, which has its own knob. *Fix:* replace the letter A for Adjust with a symbol or "ADJ"; mark the active flag on the plot; mark every value in an open drawer that a knob turns; say how the mark moves to the next value (`09`, Longest).
6. **Reading size depends on the value.** `15`, dock. *Fix:* one fixed size per layout, sized for sign, five digits, prefix and the longest label. With maths, drop the second reading of unselected channels before shrinking it to 10 px.
7. **Text and magnifier cover traces.** `29`, `30`: "3.600 us" cuts a hole in CH4. `29`: the magnifier hides a CH1 pulse edge. `28`: ruler numbers erase the start of CH3 and CH4. `27`: "Failed here" lies on two edges. `02`: the drag bubble covers CH3. The owner's rule is explicit. *Fix:* put the difference in the dock's result cell, which section 3 already promises; magnifier and bubble in free space or the head notice; rulers in the side gutter, or no backing.
8. **Adding a measurement is not drawn.** `23`, Add. The table uses all 1024 px and the drawer takes 200. *Fix:* draw Measure with the picker open, say which columns give way, and show how a measurement gets onto the dock ("1:" and "2:" in `05` explain nothing).
9. **Undo's hold and rule are hidden.** `01`, `06`. *Fix:* a small mark on the button for "hold for list"; a line in the list between done and undone steps; "Undo back to here".
10. **The page row reads as the title of this page.** `07`, `09`, `10`, `19` to `21`, `24`. *Fix:* "More: holdoff, coupling" with an arrow; on page 2 "Back: type, source, width".
11. **The action under the finger changes meaning.** `17`, `18`: the right button is "Next like this" on a normal packet and "Trigger on no answer" on an error. Stepping by repeated taps can arm a trigger. *Fix:* "Next like this" keeps its place in every row; a second trigger choice goes to its left.
12. **Second tap opens: nothing shows it.** `01`. *Fix:* a small arrow in the selected cell only.
13. **Reference is on but not visible.** `16`: "Show A On", no reference trace, no dock cell, although DESIGN promises one. *Fix:* draw the trace, its tag and its cell.
14. **Mask result shown twice.** `26`, `27`: verdict, failures and passes stand in the drawer and in the dock. Breaks "no row repeating information". *Fix:* dock only, as section 3 says; use the drawer space for the channel choice, which disappears after building.
15. **Focus is smaller, not larger.** `31`: 14 px frequency, no peak-peak, run state only a triangle, no H mark. *Fix:* 20 px first reading; use a word for the run state.

**Minor**

16. **Range edge is unexplained.** All docks. *Fix:* section 3.
17. **Frequency shows a bare dash.** `17` to `22`, `33`. *Fix:* "- Hz", and the reason if known ("not periodic").
18. **Grips crowd or lack targets.** `23_touch`: the four grips overlap (about 40 px apart). `15_touch`: the M tag has no target. `35_touch`: T touches X. *Fix:* offset the targets; a target for M; keep T 8 px clear of the drawer.
19. **Same setting, different place.** Mode, Numbers, Threshold, Auto-detect. *Fix:* fixed order: type, source, main values, mode; type-specific rows last.
20. **Greying breaks its own rule.** `11`, `13`. "Averages: Average only" is cryptic. *Fix:* grey Roll; give Interleave a reason; write "Only in Average mode".
21. **Switch looks like choice.** `16`, `29`. *Fix:* a switch symbol, no cut corner.
22. **Words.** Settle one name each for peak-peak, rise time, minimum/maximum and reset. "Test on" could mean "testing is on": use "Continue". "Reset 24": use "Reset statistics" and show the count elsewhere.
23. **Undo picture contradicts itself.** `06`: the list says CH2 is at -6.00 V now; the trace is at -3.00 V.
24. **Missing messages.** Picture saved or failed, 64-capture progress, "Errors only" switched on, source change with the level out of range. *Fix:* draw one state each, in the notice place.
25. **The notice hides sample rate and memory.** `02`, `18`, `33`. Refusals and offers have no stated time limit. *Fix:* state when each ends.

## 7. Drawer: still or squeezed?

**Squeezed should be the default. Still should be the fallback.**

- The owner's rule is "menus must not cover the trace". Hiding two divisions covers the trace; calling it "hidden, not squeezed" does not change that.
- What is hidden is the newest time after the trigger, where the late fault often is. `27` needs a special panning rule for exactly this reason, and a view that pans by itself is not "still".
- Bus and FFT already refit. Squeezing gives one rule in every workspace; still gives two.
- `alt_d_squeezed` stays fully readable: ten divisions, same time/div, correct ruler.
- The cost is real: everything shifts sideways when a drawer opens or closes. It happens once per opening, and height does not change.

**Condition:** do it with the FPGA's 804-column mode if slice 0 proves it. Use software traces only if slice 1 shows a rate that does not visibly drop when a drawer opens. A trace that slows down whenever a menu opens is worse than two hidden divisions.

**Fallback:** still, with the correct strip, the mark at the cut edge, and a pan only when the user asks (tap the mark). Build the layout with one switch for both, so this decision does not delay anything. It contradicts the designer's "decided", so the owner should confirm it.

## 8. Decision

**Yes, build it after fixes 1 to 8.** Slices 0, 1 and 2 need none of them and should start now, because slices 0 and 1 also settle section 7. Fixes 9 to 15 belong in the slice that builds each part. Another full round of static pictures would not be worth its time: redraw the affected states, check them, and judge the rest on the instrument.

Watch first on the glass: stray contacts on the selected trace, 10 px labels, whether people find the second tap and the Undo hold, and trace rate with a drawer open.
