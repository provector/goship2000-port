# Playable weather missions · W8.3 developer tools

These scripts open Mission Orders in a disposable developer session. Visit S-2, review the mission and start normally. Engage the rotor and take off. Staying on the pad with the engine off can bring up the ordinary end-of-sortie prompt. The clock starts in flight. Time spent reading the papers is free.

The native runner inherits machine-local controls and sound settings while keeping each scenario in a disposable store. Use --isolated for kit settings or --store with an absolute player directory. The private kit also accepts storm-original, storm-enhanced, storm-combined, phil-rain, phil-fog-rain and fog-altitude. The fog route opens mission 03 for a piloted climb and descent.

Use a Linux developer installation containing the devtools build of the game named `gs2000-visibility`, a working `store/config.g2pak` and the player's prepared `package/assets`. The private installation and the main development checkout find it automatically. For other locations export `GOSHIP_WEATHER_INSTALL` pointing to that installation or pass `--install DIR`. The runner needs Python 3 and a writable directory for temporary sessions. Retail binaries do not accept these routes.

```sh
./run-weather.sh --list
./philippines/07-heavy-storm-limited.sh
./run-weather.sh 07-limited --quiet-rain
./run-weather.sh 04-poor
./run-weather.sh 13-good
```

Every pair uses a fixed generated mission, the same Apache, wind, route, objectives, initial conditions and clock. The development entry selects the Intel phrase before briefing. Cases 01–12 support **limited** and **poor**, 13–16 support **excellent** and **good**. All use Realistic visibility, Automatic in both selectors, Modern profiles, Enhanced, default gains, 1600×1200, smooth 60, full detail and Entire Map. Performance text is hidden. Keep the two selectors on Automatic for the recording schedule. Edits and careers in this disposable session are discarded on exit. The ordinary game remains separate.

|ID|World and seed|Condition and recording hint|
|---|---|---|
|01|EURO7 24|Rain. Watch the treeline through F1.|
|02|EURO7 24|Snow. Look across dark vegetation in F5. Temperature set to −3.3 °C.|
|03|EURO7 24|Ground fog. Climb through it in F5. Set to 2.2 °C and calm.|
|04|GULF5 269|Sandstorm. Climb above 1,000 ft AGL and look down in F5. Limited is deliberately artificial.|
|05|GULF5 209|Ground fog. Stay low at night, then climb.|
|06|PHIL1 111|Rain. Frame the jungle in F1.|
|07|PHIL1 97|Heavy storm. Leave sky in frame in F1 around 66 seconds for the first full-strength pulse.|
|08|PHIL1 379|Persistent ground fog. Inspect ridges from above. Native rain remains possible later.|
|09|PHIL1 379|Persistent ground fog plus early rain. F1, then F5.|
|10|ANTC3 90|Snow. Keep the skyline in view.|
|11|ANTC3 44|Blizzard. Compare shelter in F1 with an outside view.|
|12|ANTC3 21|Night aurora. Look above the horizon. Set to 22 h with a reduced category and guaranteed aurora.|
|13|EURO7 1|Clear pair. Compare distant detail in F5.|
|14|GULF5 20|Clear pair. Look across the horizon.|
|15|PHIL1 6|Clear pair. Compare the line of vegetation.|
|16|ANTC3 14|Clear pair. Compare the distant terrain against the sky.|

For 01, 02, 04, 06, 07, 09, 10 and 11 the developer schedule controls the **artistic layer** at mission phases 122–976. It builds from about 20 to 40 seconds, holds to 140 and clears at about 160 seconds at normal speed. The S-2 line reflects the demonstration. Historical scatter and polar palette effects keep their independent timing. Fog starts immediately in 03, 05, 08 and 09. The aurora starts immediately in 12. Clear pairs use clear daytime conditions at noon. These overrides apply to generated demonstrations only. In ordinary play Limited never triggers Gulf dust, and natural aurora requires clear Antarctic night conditions.

For ambience comparisons use `--quiet-rain` on either the numbered launcher or the shared runner. It silences only the experimental wash. Keep the same effects volume and compare at full storm strength. Ctrl+Shift+Alt+O gives temporary weather previews. Esc cancels the preview.

