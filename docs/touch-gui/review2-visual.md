# Visual design review, round 2: SDS800X HD touch interface

I viewed every round-2 picture at full size and the main areas in 3x to 5x crops. Positions, baselines and contrast ratios are measured from the PNGs. `alt_d_still` = `03`, `alt_b_drum` = `17`, `alt_e_large` = `01`.

## Score: 7.9 / 10

A real step up from 7.0: the drawer, typography and hard states now follow one system. But chosen white tiles still outshine the signal, axis and cursor labels now cut holes in the traces, one letter has six jobs, and dimmed text fails in Day.

**Ceiling for a static prototype: about 8.9.** The rest needs real glass, live values, drag feel and transitions. The fixes below could plausibly reach 8.6 to 8.8.

## Round-1 defects, checked in the pixels

16 fixed, 13 partly, 1 not fixed. None is worse as such, but the fix for 16 created new defect 1.

| # | Result | Evidence |
|---|---|---|
| 1 Chrome beats signal | PARTLY | The yellow header is gone. In luminance the chrome still wins (defect 2) |
| 2 Yellow has four meanings | FIXED | Chosen is neutral; waiting is neutral dots |
| 3 Cut corner | FIXED | Chosen controls only, plus the selected channel number as declared |
| 4 Small readings | FIXED | 20 and 16 px digits. With maths they fall to 14 and 11 or 10 |
| 5 Failure vanishes | FIXED | `27`: white stroke, red column, flag about 8 px below |
| 6 Tools | FIXED | `14`: groups and icons. Trigger type (`08`) is now the bare text grid |
| 7 Button roles | PARTLY | Clear at night. "Errors only: 1" and Zoom "Off" break the rule; the action fill is 1.05:1 in Day |
| 8 Skins on hard states | PARTLY | 20 pictures exist and nothing overflows; token collisions and dim text fail (defects 5, 6) |
| 9 Cells slide | PARTLY | Fixed in Scope. In Bus, FFT and Mask channels still move (channel 2 at x 232 or 60), as declared |
| 10 Packet tint | FIXED | `17`, `18`: brackets, outside steps back |
| 11 Run mark | FIXED | Mark = state |
| 12 Too many accents | PARTLY | One UI accent now, but maths and reference violets differ by only 1.10:1 |
| 13 Noise-floor slab | FIXED | It fades. The slab moved to the memory strip (defect 9) |
| 14 Unit baselines | FIXED | Value and unit both end at y 560; second row 588 to 589 |
| 15 Head baselines | PARTLY | 20 and 40 across the cells, but the memory figures end at y 13 |
| 16 Axis numbers vanish | PARTLY | Numbers stay, at the price of cut traces (defect 1). `17` still has no 0 |
| 17 dB numbers | FIXED | Centred; room above H1 |
| 18 Icon weights | PARTLY | Mostly 2 px. The `28` zoom bar uses small font glyphs for - and + beside the drawer's 15 px ones |
| 19 Drawer edges | PARTLY | 834 and 1013 hold, except the keypad: 830 to 1022 |
| 20 Cramped View | PARTLY | View is fixed. "Normal" has 4 px each side, "Measure" tab 3 to 4 px |
| 21 Grips overlap | FIXED | Shifted, though the leader is a faint 1 px stub that looks like a glitch |
| 22 T and cursor stack | FIXED | Flags at the bottom |
| 23 Bus columns | FIXED | Header and values share edges |
| 24 Error chip | FIXED | Row edge and words |
| 25 Digit moves | PARTLY | The number holds its place, but the knob mark is unclear |
| 26 Drag bubble | PARTLY | Good shape; it hides about 125 px of trace 3 in `02` |
| 27 Spread | FIXED | Readable, but has no heading |
| 28 Red box padding | FIXED | `35`: about 5 px above and 7 px below |
| 29 Bus buttons | PARTLY | Aligned; still two equal outlines, no main action |
| 30 Dimension without value | NOT FIXED | It has a value, but `23` puts "22.780 ns" on a **vertical** arrow, which measures volts |

## What round 2 added

- **Dock readings: hierarchy, not clutter.** 20 over 16 px works, right edges and baselines match in all four cells, and grey units recede well. Weak point: the largest text is four identical "100.0 kHz", the least informative value. Cell 4 is full: "mV" and "20M" end 2 to 3 px before the divider at x 808.
- **Range edge: the best new idea.** Specific to an oscilloscope and free of pixels. But it is 6 px wide and unexplained, and off channels keep a bright rail that looks like a zero reading.
- **Knob mark: right idea, wrong drawing.** It reads as a badge or a left/right button. White V and A against grey H is unexplained. "A" is the real fault (defect 3).
- **Memory strip:** good in Bus and Mask, where the record's shape shows. In Scope four channels in 24 px become texture; in FFT a solid block.
- **Drawer header:** correct and calm. The 6 x 48 px edge stops at the header rule, so it looks like a leftover rather than the drawer's owner.
- **Chosen state and cut corner:** unmistakable, but too bright in quantity.
- **Toggles:** clear. On turns white like a radio choice, so a switch and a choice look the same in `16` and `29`.
- **"Channel off" in red:** legible (9.9:1) and properly quiet, but 4 px from the harmless "Zero position".
- **Bus table:** the strongest screen. Bytes lead, meaning follows, errors stand out. ACK letters at byte size are too loud.
- **Tools and Mask:** both now designed. Tools and System share one icon.
- **Keypad:** clear, with unit-as-Enter well marked. It ignores the drawer's inset.
- **First run:** weak. An empty plot, with the only help in a head corner.
- **Busy and refusal:** good. Old data plainly looks old, and the refusal sits where the hand is.
- **8 divisions still or 10 squeezed:** keep "still". But nothing tells the user that 20 % is hidden, and the claimed signal for it does not work (defect 4).

## Skins

| Skin | Verdict |
|---|---|
| Day | Holds in structure. Breaks on dim text: off digits 2.17 (`skin_day_bus` x 476, y 545), 2.26 (x 536), stale readings 2.81 (`skin_day_error` x 118, y 540). Action fill 1.05:1, so "Zero position" is loose text |
| Contrast | Holds. The off digit is only 2.86 (`skin_contrast_fft` x 244, y 545), wrong for the skin people choose in order to read |
| Birch | Most pleasant of all. Trigger (255,138,101) and error (255,136,120) are almost the same colour. Selection equals chosen, and Running loses its green |
| Copper | Trigger cyan (69,224,240) sits beside channel 3 cyan (47,174,202). Orange selection touches coral error at rows 05/06, x 0..4 |
| Serif | Holds. Sans digits with serif labels look deliberate |
| Mono | Holds, no overflow. The most instrument-like |

## Defects, most important first

| # | Severity | Where | What is wrong | Fix |
|---|---|---|---|---|
| 1 | Major | `28` x 26..53, y 425..435 and 470..480; `35` x 26..53, y 230; `29`, `30` x 642..660, y 450..476 | Label backings erase the signal. Traces 3 and 4 have a 28 px hole, and "3.600 µs" cuts about 20 px out of trace 4. It looks like missing data. | No filled backing. Text with a 1 px plot-colour outline, trace visible between glyphs. Put the cursor value beside the flags at y 495, or on whichever side is empty. |
| 2 | Major | `03`, `05`, `07`, `14` | Pixels with luminance above 0.3, chrome against plot: 24,555 to 14,867 in `03`; 37,286 to 14,867 in `05`. The proposal's saturation count cannot see white. | Chosen fill at about 60 % of today's luminance, for example (150,166,182) with dark text. In Readings use a raised dark fill, 2 px light edge and cut corner. Aim for chrome at or below plot. |
| 3 | Major | `29` x 906..950, y 172; `15`; `16`; `17` | "A" means Adjust knob, cursor A, operand A, reference A, ACK and a hex digit. In `29` the row for cursor B reads "(A) B". | No letter on the Adjust mark: a 16 px knob with a notch. Same knob for V and H with vertical or horizontal arrows. References become R1 and R2. |
| 4 | Major | `01` against `03`, x 760..960, y 0..48 | The strip is pixel-identical with the drawer open and closed. Section 4 says it shows the smaller window. The hidden 20 % is therefore unmarked. | Shrink the window from 19 to 15 px, and add a small ">> 2 div" mark at the plot's right edge. |
| 5 | Major | Day, Contrast, night off digits | Informative dim text at 2.17 to 3.4:1 (night channel 2 off: 2.6). | Floor of 4.5:1 for stale values and 3:1 for off digits, enforced by a test for every skin. |
| 6 | Major | Birch and Copper tokens | Trigger is close to error or to channel 3; selection equals chosen. | A skin test: trigger, error, accent and the four channels at least 20 apart in OKLab x100, also for colour-blind sets. Birch trigger to violet or blue; Copper trigger to white or lilac. |
| 7 | Major | `23` x 418..520, y 66..110 | A time on a vertical arrow, 22 ns long at 5 µs/div. Wrong on a measuring instrument. | Two short level ticks at 10 % and 90 %, a horizontal leader and "Rise 22.780 ns". |
| 8 | Major | `23` table and dock | Peak-peak is 15.844 V in the table and 15.93 V in the dock; channel 2 is 5.2917 and 5.365. The proposal calls them the same readings. | One source for both; the dock only rounds. |
| 9 | Minor | `24` x 768..953, y 20..44 | The strip is a solid olive block, about 3,200 saturated pixels, with no information. In `01` channels 3 and 4 are 4 px ripples. | When a pixel column covers more than half a period, draw a 2-line envelope with 20 % fill. In Scope draw only the selected channel, or two lanes. |
| 10 | Minor | `08` | Fourteen equal text tiles in the most visual menu of the scope. | 22 x 16 waveform icons as in Tools; groups "Edges and pulses" and "Buses". |
| 11 | Minor | `16` | "Show A: On", but there is no reference trace, grip or dock cell. The state is unproven. | Draw it. Give it a dashed or lighter trace so it cannot be taken for maths. |
| 12 | Minor | `15`, `16` edge x 824..829 | Maths (185,140,255) and reference (168,160,254) differ by 1.10:1. | Reference to neutral light grey-blue, or tell them apart by line style and badge shape. |
| 13 | Minor | `33` | The first thing an owner sees is an empty screen with help at x 770..960, y 8..42. | In the empty plot, centred: "No signal yet", a probe-connector sketch and a 200 x 56 Auto setup button. It goes when a signal comes. |
| 14 | Minor | `17` x 884..1010, y 262..302 | "Errors only: 1" is a switch without On/Off, in error red, outlined like a destructive action. | Two-line switch "Errors only / Off" and a separate red "1 error". |
| 15 | Minor | `17` x 475..486; `23` x 125..136, y 262 | The divider grip is a menu icon inside a header row, at a different x on each screen. | A 40 x 4 px pill centred on the divider line. |
| 16 | Minor | `17` lane, "W" and "A" boxes 18 px wide | ACK letters have byte size and weight with about 2 px of side padding. | 14 px grey letters; error N stays large and red. |
| 17 | Minor | `04`, `12` | Keypad runs 830 to 1022, against the drawer's 834 to 1013; 1 px from the glass edge. | Three 57 px keys with 4 px gaps, 834 to 1013. |
| 18 | Minor | `03` dock x 38..112 | The selected fill starts at x 38 and leaves the number block on another tone: a visible seam. | Fill from x 6. |
| 19 | Minor | `31` x 3..5, y 37 | The knob mark overlaps the channel edge (x 0..5). | Move it right by 5 px. |
| 20 | Minor | `35` x 801..828, y 53..79 | The T tag melts into the drawer's amber edge. | 2 px plot-colour gap, or drop the edge for that height. |
| 21 | Minor | `27` flag x 692..799, y 311..347 | Text sits low: about 17 px above, 7 px below. The flag also hides the falling edge. | Centre it in the part below the angled corners and move it left of the column. |
| 22 | Minor | `28` zoom bar | Tiny - and + glyphs, and a filled "Off" where every other Off is outlined red text. | Use the drawer stepper and the destructive style. |
| 23 | Nit | Head, y 4..13 | Memory figures start 4 px from the glass edge, on a third baseline. | Smaller strip (18 px) and baseline 16, or put the figures into the Acquire drawer. |
| 24 | Nit | `07` source row | The chosen "1" stands 2 px higher than 2, 3 and 4 (y 200 against 202). | Same baseline; draw the colour bar inside the padding. |
| 25 | Nit | `14`; `13` | Tools and System share an icon. "Averages: Average only" is unreadable. | A gear or chip for System. "Averages (Average mode)". |

## Craft and colour discipline

- **Grid:** head, dock and drawer now sit on one grid; the exceptions are 17, 18 and 23.
- **Colours in the night skin:** four channels, trigger amber, selection teal, run green, bus blue, two violets, error coral and a paler destructive red: twelve. Reference violet and the second red can go, leaving ten. Selection teal (100,214,193) and run green (104,223,172) are near twins; make Running neutral or selection bluer.
- **Double meanings left:** red is error, destructive and filter. White is chosen, On, drawer edge and knob mark.
- **Dimmest normal text:** 7.58:1 at night, good.
- **Default-looking parts left:** Trigger type, first run, the "Reset 24" and "Add" slabs, the zoom bar.

## Character

It has an identity now, but a quiet one: angled tags on everything that can be dragged, the cut corner, and the range edge. A stranger could tell it from a stock dashboard. At rest in the night skin it is still slate with one white tab. The family's small scope shows more temperament, because its skins colour the chosen state (Copper orange, Leaf green); here every skin gets white or near-white tiles.

Two moves that cost no plot pixels:
1. **Let the skin own the chosen colour.** A muted scheme colour instead of white: brass in Birch, copper in Copper, steel blue at night. This also cures defect 2.
2. **Make the range edge the signature.** 8 px wide, with top, zero and bottom ticks, and the same drawing as a larger gauge in the channel drawer beside Scale, where it explains itself.

## The five changes that would raise the score most

1. Never erase the signal: outlined labels, cursor value moved (1).
2. Dim and colour the chosen state by skin; chrome luminance below plot (2).
3. Redraw the knob mark without letters (3).
4. Enforce contrast floors and colour distance by test in every skin (5, 6).
5. Make the instrument truthful: strip window, rise-time mark, one value for each reading, reference trace (4, 7, 8, 11).

## Ready to build?

**Yes, after these named fixes: 1 to 8.** Frame, grid, type sizes, drawer, dock and button roles are stable enough to build now. Fixes 1 to 6 change shared tokens and drawing primitives, so make them before screens are built on them. Fixes 7 and 8 are local but are errors of measurement, not taste. Items 9 to 25 can be done during the build. No third full round is needed; a check of `03`, `05`, `23`, `28`, `29`, `skin_day_error`, `skin_birch_serif_bus` and `skin_copper_bus` is enough.
