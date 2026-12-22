# Usability and interaction review: SDS800X HD touch proposal

Reviewer did not design it. All 24 pictures, their `_touch` copies and `overview.png` were viewed. `alt_a_drawer` and `alt_b_drum` are byte-identical to pictures 02 and 06.
"Not pictured" means that I could only judge the text. Touch counts are my own walk-throughs, not user tests.

## Score: 6.0 / 10

The frame (drawer beside the plot, one dock, unit key as Enter) is right. But the values read most are the smallest text, several states cannot be seen or left, and the screens for tasks 3, 4 and 5 are partly undrawn.

A static prototype can earn at most about 8. Drag feel, accidental touches, latency, the drum list and legibility on the glass cannot be shown in pictures.

## Task walk-throughs

| # | Touches | Result |
|---|---|---|
| 1 Power on, 3.3 V 100 kHz, stable, read | 2 (Tools, Autoset) or the Auto key | Works. Frequency and Vpp are always there, but in 14 px text, the smallest digits on the screen. No picture of the first-power-on state (one channel, no signal). |
| 2a CH2 on, move, scale: touch | 1 + drag + pinch, or about 6 with steppers | Does tapping "2 off" switch it on, open the drawer, or both? Not stated. Pinch scales the *selected* channel while drag moves the *touched* one: a likely error. |
| 2b The same with knobs | CH2 key, 2 knobs | Good. The solid number block shows the owner, but its knob mark looks like a power symbol. |
| 3a Edge, CH2, falling, 1.2 V | 8 (trigger cell, 2, falling, level, 1 . 2 V) | Good. What happens to the 6.00 V level when the source changes is not stated. |
| 3b Pulse width | 2 to reach the type list, then unknown | Not pictured. The edge drawer already fills all 7 rows; pulse needs condition, minimum and maximum as well. No way to scroll a drawer is shown. |
| 4a 2.5 V/div | 6 | Good; the best flow in the proposal. |
| 4b 230 us delay | about 6 | Time drawer not pictured; nor is a keypad with four units (ns, us, ms, s). |
| 5 I2C: find error, trigger, zoom | Setup 2 to 6; error 1 or 2; trigger 1; zoom 0 | Finding and framing are strong. Setup from nothing is not pictured. "Trigger on this packet" does not say whether it matches the bytes or the missing answer. The scope is stopped afterwards and nothing says to press Run. |
| 6 Rise time, statistics, +5, remove 1 | 3, then 5 or more; remove unclear | Statistics come free. No remove, no reset, no scroll mark at six rows. |
| 7 Time between two edges | 2 + two drags | Snap to edge is missing, so the result is only as good as the finger. Where the difference goes when the drawer closes is not stated. |
| 8 FFT of CH1, peak | 1 or 2 | Fast. Only relative level (dBc) is shown. Closing Peaks leaves no visible way back. |
| 9 Mask: build, run, clear | 3 | Short. No visible run state before a failure; "Against Reference A" beside "New master from 64" contradicts itself. |
| 10 Clean screenshot | 1 or 2, then the Print key; 1 to return | Focus still has grips and a status line, so it is not clean. Save picture is in Tools, which Focus hides. |
| 11 Recover | Undo n times, Autoset 2, default 2 | Good idea, but Undo is blind: it never says what it will reverse, and there is no redo. |

**Accidental touch.** Today gestures only change the view. Here one brushing cable (one contact) can move a channel, the trigger level or the delay on the next frame. The palm rule needs three contacts and does nothing for this. Undo repairs it only if the user noticed. This is the largest new risk in the design.

## Text size

Heights measured in the pictures, at 6.7 px/mm and 600 mm viewing distance. A common ergonomic minimum is about 16 arc minutes for capitals; 5 is the limit of normal sight.

| Text | Height | mm | Arc minutes |
|---|---|---|---|
| Frequency and Vpp digits in the dock; hex bytes in the bus list | digit 10 px | 1.5 | 8.6 |
| "pp", "triggered", packet meaning, "harmonic 2" | x-height 7 px | 1.05 | 6.0 |
| Tab names, "DC 10x", ruler numbers | capital or digit 9 px | 1.35 | 7.7 |

All are about half the minimum. Leaning in to 350 mm gives about 15 for the digits. This is not only a question for the glass; the arithmetic already says no.

## Alternatives

- **A, drawer: right.** It keeps voltage height and is near the knobs. Its unmentioned cost: every open and close rescales the whole trace sideways by 20 %, so the item you were looking at moves.
- **B, dense drum: right in principle, too small as drawn.** The fixed row with actions is the gain, not the 28 px rows. Use about 42 px rows: five packets with larger text still beats four. The comparison was also uneven, because the 48 px version was drawn without the actions.
- **C, five tabs: right.** One touch, always visible. The names need to be larger.

## Ranked defects

**Blockers** (settle before building the affected slice)

1. **Main readings too small.** `01_scope`, dock right halves; also `06_bus` list. Frequency and Vpp have 1.5 mm digits. *Fix:* 20 px digits. With four channels show frequency large and one second reading, or drop coupling/probe text to make room. Bus bytes at least 18 px.
2. **Focus hides which channel the knobs turn.** `12_focus`, status line. All four blocks look the same, while V-scale and V-position still act on one. Trigger level and Undo are gone too. *Fix:* the same solid block and knob mark as in the dock; add the trigger state and Undo.
3. **A workspace's drawer has no visible way back.** `08_spectrum`, `09_compare`, `11_cursors`, the X. The gesture table names "the dock cell", but that opens the channel. Opening channel settings in Compare also replaces the verdict. *Fix:* tapping the active tab reopens its drawer (mark it with an arrow); closing a channel drawer returns to the workspace's drawer; keep verdict and cursor difference visible with the drawer closed.
4. **Drawer overflow is undefined.** `04_trigger`, `19_bus_setup`: both already use all seven rows. Pulse limits, baud, parity, SPI options, match editor and the many super-resolution rows have no drawn place. *Fix:* draw Pulse, SPI/UART, Time and Acquire; choose one rule (pages or scrolling) with a visible mark.

**Major**

5. **Undo sits directly above Close.** All drawer pictures, x 964-1023, y 0-49 and 50-99; the finger circles overlap in `02_channel_touch`. A high miss on X silently reverses a setting. *Fix:* put X at the left of the drawer title, or move Undo away from that corner.
6. **One stray contact changes settings.** `01_scope_touch`: the whole plot is live. *Fix:* only grips and the already selected trace move by drag; elsewhere a vertical drag does nothing. After every touch change show "CH2 position 3 V to 6 V" beside Undo for a few seconds.
7. **Undo is blind.** Head, all pictures. No name, no redo, no empty state. *Fix:* name the last step ("Undo: CH2 position"), long press for a list with redo, grey when empty. State whether it restores a cleared mask or statistics, which are data rather than settings.
8. **Pinch and drag choose their channel differently.** DESIGN section 4. *Fix:* a pinch starting on a trace selects and scales that trace; show the channel in the value label.
9. **Selecting from the dock costs a drawer.** Section 3 says a tap opens settings; section 4 says it selects. Changing the knobs' channel by touch thus shrinks the plot. *Fix:* first tap selects, second opens; an "off" cell switches on and selects.
10. **The knob mark reads as a power button.** `01_scope`, x 16, y 582: a circle with a line from the top. On a channel block that suggests "off". *Fix:* a knurled knob with side arrows.
11. **Knob roles are not shown.** `10_zoom`, `08_spectrum`, `06_bus`, `11_cursors`. Horizontal and Adjust knobs change meaning, and FFT roles are not defined at all. *Fix:* one knob mark, the same everywhere, on each value a knob now turns; add a knob table per workspace.
12. **Cursors cannot be placed exactly.** `11_cursors`: about 60 ns per pixel, a finger covering the edge, no snap; the T and A targets nearly coincide. *Fix:* snap to edges with a visible on/off, a magnified strip while dragging, grips at the bottom away from T.
13. **Measure has no remove, reset or scroll mark.** `07_measure`. *Fix:* the chosen row gets Remove; "24 captures" becomes a Reset button; show "6 of 11".
14. **Measure contradicts the readings rule.** `07_measure`: section 3 says every chosen reading is a row, yet the dock's CH1 frequency and Vpp are not among the rows shown. *Fix:* show them, or define two separate lists.
15. **Trigger on an error packet is ambiguous.** `06_bus`, first button. *Fix:* name the condition: "Trigger on 0x51 write" or "Trigger on no answer"; if the hardware cannot do the latter, grey it with the reason. Offer Run afterwards.
16. **The error tools vanish when setup opens.** `19_bus_setup` loses "Next like this", "Errors only" and the meaning column. *Fix:* keep Errors in the list header in both states.
17. **Old readings look live.** `13_busy`, `14_error`: traces are dimmed, dock values are not. *Fix:* dim them the same way.
18. **Peak numbers look like harmonic numbers.** `08_spectrum`: 2 and 3 match, 5 is harmonic 5, but 6 is harmonic 7 and 4 is a spur. *Fix:* label H2, H3, H5, H7 and S1.
19. **No absolute level in FFT.** `08_spectrum`, scale and list. *Fix:* a dBc / dBV / Vrms choice in the drawer and the absolute value for the chosen peak.
20. **Zoom has no visible exit or factor control.** `10_zoom`. At high factors the window also becomes too narrow to drag. *Fix:* "minus, 10x, plus, Off" in the strip between the plots; minimum 60 px drag area.
21. **Mask words and state are unclear.** `09_compare`: tab "Compare", button "Clear mask", "New master from 64", "Against Reference A". No channel choice, no running state. *Fix:* tab "Mask"; "Build mask (64 captures)"; show Testing / Stopped / No mask; draw the empty state.
22. **Hidden target conflicts.** `07_measure_touch`: "+ Add" and the divider reach about 15 px into the first row. `06_bus_touch`: the divider covers part of the lane and row 02. *Fix:* 48 px header rows, no invisible overlap.
23. **The edge rule conflicts with the grips.** The channel grips are drawn at x 0-19, partly inside the 10 px dead edge; the swipe from the right starts on the level grip. *Fix:* state that grips are exempt, and drop the swipe, since item 3 replaces it.
24. **No clean picture.** `12_focus`. *Fix:* Print saves a version without grips and buttons, with settings kept; offer Save picture in Focus.
25. **Bus threshold has no place.** Today's Eye view sets it with Adjust; DESIGN section 2 omits it. *Fix:* a row in the bus drawer.

**Minor**

26. **Dock halves look like one button.** `01_scope`: settings left, readings right, no divider. *Fix:* a thin line or arrow.
27. **Default setup is one careless touch.** `05_tools`, bottom row, directly above the Tools button. *Fix:* move it into Setups or away from the edge, and announce that Undo restores.
28. **Keypad wording and marks.** `03_keypad`: "Delete" could mean the setting; the sign key is live for a scale; both units carry the "chosen" corner. *Fix:* backspace symbol, grey the sign key, plain corners.
29. **Run cell colours.** `06_bus`: a red play symbol beside "Stopped", a green stop square beside "Running". The symbol is the action, the colour the state. *Fix:* one meaning; colour the word.
30. **Odd words.** "Find the bus by itself", "Sweep", "Spread". *Fix:* "Auto-detect", "Mode", "History".

## Good, and worth keeping

- Drawer beside the plot, never over it.
- Unit key as Enter, with limits and old value shown.
- Refusal explained at the control and in the head.
- Packet, lane and trace as one selection.

## Five changes that would raise the score most

1. Enlarge the dock readings and bus bytes to about 20 and 18 px (items 1, B).
2. Make touch safe: grips and selected trace only, a named Undo, and Undo away from Close (5, 6, 7).
3. Always show what each knob turns, including in Focus, with a mark that is not a power symbol (2, 10, 11).
4. Give every drawer a way back and an overflow rule, and draw the missing ones: Time, Pulse, Acquire, SPI/UART, empty Bus and Mask (3, 4, 21).
5. Finish the measuring tools: cursor snap, remove/reset in Measure, absolute FFT level (12, 13, 19).
