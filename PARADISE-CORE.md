# Paradise Core: the engine of Paradise 1

Paradise 2 runs the game with [Tequila](https://github.com/recompdev/tequila) by recompdev and does not use Paradise Core any more.

Paradise Core is the engine that `Paradise.exe` starts. Its file is named `vodka.exe`, because mods look for that name.
It is based on the GPL-3.0 engine VODKA 0.9.2. See `NOTICE.txt` in each download for the credits.

## 0.9.2, version 16 TEST
### Changed
- New engine base with many more speed and stability fixes for Intel Arc. It comes from Battlemage Unified 0.8.0, see NOTICE.txt
- Character animation runs in a faster way on Arc. Versions 14 and 15 had this switched off on the B570 and B580
- The slow memory switches of versions 14 and 15 are gone. This engine has its own corrections for the light
- Textures: gaps in the detail levels are repaired. We hope this helps with textures that fade out
- The F10 menu looks different. The crowd and traffic sliders are not in it
- Comes with Paradise 1.25.0, the only launcher

## 0.9.2, version 15 TEST
### Fixed
- The game crashed when Particle shadows were switched on in the F10 menu. That setting and Long shadows now start with the next game
- The first loading screen used only the few processor threads meant for play. It now uses more, as far as the memory allows
### Changed
- While shaders are made on the first loading screen, the game no longer draws about 1,000 empty pictures a second
- Comes with Paradise 1.24.0, the only launcher

## 0.9.2, version 14 TEST
### Added
- Intel Arc: Global Illumination and other settings are kept where they work. Choices known to break the picture are left out of the F10 menu
- Intel Arc: the light is rebuilt once after the city loads, for presets that start with some shadows off
### Fixed
- Arc B570 and B580: light in a part of the screen only, with darkness around it, and a white or far too bright picture. The card used only a quarter of some of the game's lists
- Arc B570 and B580: the game's light passes run one after another
- Intel Arc: a rule against hangs in ray tracing
- Changing settings quickly causes one picture reset, not many
### Changed
- Built with full optimization
- Comes with Paradise 1.20.0, the only launcher

The Arc fixes come from or were checked against Battlemage Unified 0.7.0.

## 0.9.2, version 13 (source only, became version 14)
### Changed
- Full optimization for the engine build, the same kind the original engine's releases use

## 0.9.2, version 12.1 TEST
### Changed
- One launcher only: `Paradise.exe`. The old second launcher is gone from the zip. The engine is the same as in version 12

## 0.9.2, version 12 TEST
### Added
- XeSS: broken and far too bright pixels are removed from the picture before XeSS uses it
### Fixed
- Intel Arc: strict shader math, against purple and white sparkles on cars and white blobs on roads

## 0.9.2, version 11 TEST (source only)
### Fixed
- Arc B570 and B580: scrambled colors from packed color bytes
- Arc B570 and B580: colored speckles, with stricter memory ordering
- Intel Arc: a crash of Intel's shader compiler at the start
- Intel Arc: the game's extra compute queue is off, because owners reported crashes with it

## 0.9.2, version 10 TEST (source only)
### Added
- Intel Arc support from the Arc edition of the engine
- XeSS frame generation up to 4x on Intel Arc
- A ray tracing guard for the B570 and B580 from Battlemage Unified
- An Intel Arc page in the old launcher

## 0.9.2, version 9
### Changed
- First version built from its own source code

## 0.9.2, version 8
The last version made by changing the finished program.
### Added
- Paradise name, colors, logo and palm artwork, also in the F10 menu and the FPS counter
- Frame rate limits of 240 and 260, or none
- Update mods and Install Homestead buttons that open `Paradise.exe`
- Plays without a separate VODKA download

No separate records were kept of versions 1 to 7. Everything they added is in version 8.

Arc support is still being tested. No version with it has been confirmed on an Arc card yet.
