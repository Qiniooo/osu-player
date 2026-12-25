# Stage 2 test report

Scope: desktop game mode only. Stages 3 (WASM) and 4 (cross-platform packaging, README) were not started.

All charts and audio used here were synthesized locally (`stage2-evidence/normal.osu`, `stage2-evidence/stage2_synth.osz`, `judge/testdata/sim4k.osu`). No beatmaps or audio were downloaded.

## 1. Judgment engine separated from rendering

`judge/` is a pure logic package. It imports no Ebitengine packages. Callers pass the chart time in milliseconds into `Press`, `Release` and `Update`. `judge.FakeClock`, `judge.Driver` and `judge.Replay` drive it from a manually advanced clock. No test sleeps.

Rendering and input live in `player/gamemode.go`, which reads the audio position, adds the audio offset, and forwards key edges to the engine.

## 2. Judgment unit tests

Command: `go test ./judge -v -count=1` (also covered by the race run below).

| Requirement | Test | Result |
|---|---|---|
| Boundary of every window, exact edge and 1 ms off, early and late | `TestWindowBoundariesEveryJudgement` | PASS |
| OD windows | `TestWindowsOD` | PASS |
| Long note hold and release | `TestHoldPerfectHoldAndRelease` | PASS |
| Long note early release (miss, and graded) | `TestHoldEarlyRelease` | PASS |
| Long note late release, never released | `TestHoldLateReleaseAndNeverRelease` | PASS |
| Missed hold head, late body grab, fully missed hold | `TestHoldMissedHeadThenGrabBody` | PASS |
| Combo break on miss and on extra press | `TestComboBreakOnMissAndExtra`, `TestMissedNoteBreaksCombo` | PASS |
| Score and accuracy calculation | `TestScoreAndAccuracyCalculation` | PASS |
| Health increase and decrease | `TestHealthIncreaseAndDecrease`, `TestHealthFails` | PASS |
| Extra presses and missed keys | `TestExtraPressCounts`, `TestMissedNoteBreaksCombo`, `TestBadHitInsideMissWindow` | PASS |
| Fake clock driver | `TestDriverUsesClock` | PASS |
| Seek / reset | `TestSeekSkipsPassedNotesAndResets` | PASS |
| Malformed notes do not panic | `TestMalformedNotesDoNotPanic` | PASS |

OD 5 windows used for boundaries (ms): Perfect 16, Great 49, Good 82, OK 112, Meh 136, Miss 173. At each edge the expected judgement is returned; 1 ms beyond it returns the next worse judgement. 1 ms beyond the miss window does not consume the note: an early press is an extra press and the note is later missed.

Judgment package coverage: `go test ./judge -cover -count=1` -> `coverage: 88.0% of statements`.

## 3. Three simulated play styles

Chart: `judge/testdata/sim4k.osu`, 4K, OD 5, 16 taps + 3 long notes = 19 objects = 22 judgements (long notes judged at head and tail).

Scripted key sequence: for each object, key down at head time + shift and key up 60 ms later (taps) or at tail time + shift (long notes). Styles: shift 0 (all Perfect), no input (all misses), shift -50 ms (uniformly 50 ms early).

`STAGE2_SIM_REPORT=... go test ./judge -run TestSimulatedPlayStyles -v -count=1`:

```
all-perfect: grade=SS score=7040 accuracy=100.00% maxcombo=22 health=1.000 failed=false perfect=22 great=0 good=0 ok=0 meh=0 miss=0 extra=0 judged=22
all-miss: grade=D score=0 accuracy=0.00% maxcombo=0 health=0.000 failed=true perfect=0 great=0 good=0 ok=0 meh=0 miss=22 extra=0 judged=22
50ms-early: grade=D score=4400 accuracy=66.67% maxcombo=22 health=0.888 failed=false perfect=0 great=0 good=22 ok=0 meh=0 miss=0 extra=0 judged=22
```

50 ms is outside the Great window (49 ms) and inside the Good window (82 ms), so every judgement is Good. Accuracy 66.67% is below 70%, so the grade is D.

The results screen draws `player.ResultsSummary`. `go test ./player -run TestResultsScreenText -v -count=1` asserted that text:

```
all-perfect: SS / Score 7040 / Accuracy 100.00%    Max combo 22 / Perfect 22 / Miss 0 / Extra 0
all-miss:    D  / Score 0    / Accuracy 0.00%    Max combo 0  / Miss 22 / Extra 0
50ms-early:  D  / Score 4400 / Accuracy 66.67%    Max combo 22 / Good 22 / Miss 0
--- PASS: TestResultsScreenTextForSimulatedStyles
```

This checks the text content the results screen renders. It does not render pixels; the rendered results screen was checked separately by screenshot (section 4).

## 4. GUI smoke test on Xvfb

Display `:2` (Xvfb). Keys injected with `xdotool`. Screenshots captured with `ffmpeg -f x11grab` and cropped to the 800x600 window.

- `stage2-evidence/menu.png`: difficulty select listing Normal 4K (24 objects, 3 LN), Seven 7K, Hard 4K.
- `stage2-evidence/play.png`: during play, hold body on F, combo 6, score 0001880, Perfect 4 / Great 2, health bar, scroll 650 px/s, Music 1.00x.
- `stage2-evidence/results.png`: RESULTS, grade S, Score 8340, Accuracy 100.00%, Max combo 27, Perfect 12, Great 15, Miss 0, Extra 0.
- Also `settings.png`, `pause.png`, `playback-mode.png`.

Keys trigger judgement. State log `stage2-evidence/gui-state4.log`, with keys sent by `autoplay.py` timed from the log clock:

```
t=17:25:05.762 event=press col=0 key=D ... pos=2.010 ... score=320 combo=1 ... counts=[1 0 0 0 0 0]
t=17:25:06.280 event=press col=1 key=F ... pos=2.521 ... score=620 combo=2 ... counts=[1 1 0 0 0 0]
t=17:25:06.785 event=press col=2 key=J ... pos=3.031 ... score=920 combo=3 ... counts=[1 2 0 0 0 0]
t=17:25:07.266 event=press col=3 key=K ... pos=3.511 ... score=1240 combo=4 ... counts=[2 2 0 0 0 0]
t=17:25:08.966 event=release col=1 key=F ... pos=5.212 ... combo=8   (long note tail at 5200 ms)
...
event=results screen=results pos=23.955 ... score=8340 combo=27 acc=1.0000 counts=[12 15 0 0 0 0] extra=0
```

24 key presses were logged for 24 objects, and the 3 long-note releases were judged, giving 27 judgements with no misses. Injected keys are not frame-perfect, so the GUI run produced a mix of Perfect and Great, unlike the deterministic simulation.

A run with no key presses logged misses and health draining to 0 (`gui-state2.log`, `FAILED (health depleted)` on screen).

Other GUI checks:

- Difficulty selection: Down moved the selection from Normal to Seven (screenshot `shot-select2`, not included).
- Key rebinding: settings changed 4K column 1 from D to A; `settings.json` stored `"A"`. After restarting the chart the column label showed `A`, and the log recorded `event=press col=0 key=A ... pos=4.002 ... score=320 combo=1` (Perfect). Pressing D afterwards produced no press event.
- Audio offset: three Right presses on the offset row saved `"audio_offset_ms": 3`, and the log shows `offset=+3`.
- Scroll speed: `]` twice changed scroll from 600 to 650 while paused; the music position was unaffected by that change.
- Original playback mode still launches without `--game`, shows `Tab Game mode`, and Tab switched to the game-mode difficulty select.
- Stage 1 CLI: `info` on the synthetic `.osu` and `validate` on the synthetic `.osz` printed normal output.

## 5. Audio with null output

PulseAudio default sink: `0 speakers module-null-sink.c s16le 2ch 48000Hz`.

The audio position was verified from the running game's state log (`OSU_PLAYER_STATE_LOG`), because the standalone audio test did not advance (see below).

Advance (`gui-state3.log`):

```
t=17:24:19.433 event=tick screen=play pos=0.050 ... audio=playing
t=17:24:19.935 event=tick screen=play pos=0.155 ... audio=playing
t=17:24:20.455 event=tick screen=play pos=0.665 ... audio=playing
```

Pause freezes position:

```
t=17:24:26.004 event=pause screen=pause pos=6.201 ... audio=paused
t=17:24:26.550 event=tick screen=pause pos=6.201 ... audio=paused
t=17:24:27.051 event=tick screen=pause pos=6.201 ... audio=paused
```

Seek while paused, backward by 5 s (6.201 -> 1.201):

```
t=17:24:27.239 event=seek(1.20) screen=pause pos=1.201 chart_ms=1201 audio=paused
t=17:24:27.554 event=tick screen=pause pos=1.201 ... audio=paused
t=17:24:28.071 event=resume screen=play pos=1.201 ... audio=playing
t=17:24:28.584 event=tick screen=play pos=1.712 ... audio=playing
```

Seek forward by 5 s while paused (`gui-state2.log`, 3.882 -> 8.882):

```
t=17:23:37.537 event=tick screen=pause pos=3.882 ... audio=paused
t=17:23:38.000 event=seek(8.88) screen=pause pos=8.882 chart_ms=8882 audio=paused
t=17:23:38.776 event=resume screen=play pos=8.882 ... audio=playing
```

Standalone test `audio/position_log_test.go` (`OSU_AUDIO_TEST=1 go test ./audio -run TestPlaybackPositionAdvancePauseSeek -v`) FAILED: the position stayed at 0.000 for 3.5 s while status was playing (`stage2-evidence/audio-position.log`). The same audio player advances inside the Ebitengine game loop, so the standalone test appears not to drive audio output without that loop. It is skipped unless `OSU_AUDIO_TEST=1`, so the normal test run does not fail on it. It is not counted as a pass.

## 6. go vet and go test -race

```
$ go vet ./...
(no output, exit 0)

$ go test ./... -race -count=1
?   	osu-player	[no test files]
ok  	osu-player/audio	1.021s
ok  	osu-player/cli	1.024s
ok  	osu-player/judge	1.017s
ok  	osu-player/osu	1.044s
ok  	osu-player/player	1.062s
ok  	osu-player/settings	1.013s
(exit 0)
```

`go test ./player` prints an X11 `Could not get authority info` warning on stderr; it does not fail the tests.

## Not self-tested

- Real audio latency and audio/video sync on real hardware. Only a null sink was used, and the judgement clock is the audio player's reported position.
- Judgement feel: input latency, key rollover on a physical keyboard, and whether windows feel right to a human player.
- 5K, 6K and 7K gameplay with injected keys. Defaults and persistence are unit-tested in `settings`, and the 7K difficulty appears in the select list, but 7K play was not driven by keys.
- Windows and macOS builds and behaviour (stage 4).
- The standalone audio position test (failed as described above).

## Known behaviour

- Seek resets score, combo, accuracy and health, and skips notes already passed. It is a practice jump, not a scored continuation.
- Health starts at 80%. Reaching 0 marks the play as failed but the chart continues to the results screen.
- A long note held past the tail's late window without release is a late-release miss.
- Game-mode music speed is fixed at 1.00x; scroll speed changes only the note travel speed.
