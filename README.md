# Paradise

A Windows launcher in one program. It starts your own copy of the game through **Tequila**, sets the graphics, and looks after mods and saves.

- Native and Classic mode, with a check of what your PC can do
- More than 200 graphics settings with a search, eleven ready presets and your own
- Installs, checks, updates and rolls back Tequila, always with its SHA-256
- Mod manager, save backups, crash reports without private data, 23 languages
- Version menu, settings as a file, and Benchmark V2 (experimental)

The game and its files are not part of this project. You need your own copy.

## Credit

The engine is **[Tequila](https://github.com/recompdev/tequila)**, made by **[recompdev](https://github.com/recompdev)** (GPL-3.0). All credit for running the game on Windows goes to recompdev and the people named in its [ATTRIBUTION](https://github.com/recompdev/tequila/blob/main/ATTRIBUTION.md).

## Install it

**[INSTALL.md](INSTALL.md) is the full guide: 10 small steps with pictures.** The short version:

1. Download [Paradise-2.1.0-Full.zip](downloads/paradise/Paradise-2.1.0-Full.zip) and extract it. Tequila is inside.
2. Open `Paradise.exe`.
3. Press the big purple button. It always shows the next step, until it says **Play**.

![Paradise](docs/step9-play.png)

Version 2.1.0 is a TEST version. The newest version with the old engine is [1.26.0](versions/1.26.0.md).

## ParadiseMP, the server launcher

`ParadiseMP.exe` shows a list of servers and starts the game through Paradise. It is for players who want to join servers, and for owners who want to show theirs.
The online part inside the game is FasterMP, a mod by other people. It is not included.
It also runs your own FasterMP servers: console, scripts, database, settings and backups.
Download: [ParadiseMP-0.6.1.zip](downloads/paradisemp/ParadiseMP-0.6.1.zip). Source: [paradisemp](paradisemp). Versions: [PARADISEMP.md](PARADISEMP.md).

## Every version

[CHANGELOG.md](CHANGELOG.md) lists every change, fix and addition.
The engine of Paradise 1 has its own list in [PARADISE-CORE.md](PARADISE-CORE.md).

| Version | Main change |
|---|---|
| [2.1.0 TEST](versions/2.1.0.md) | Tequila 1.1.0 by recompdev, version menu, settings backups, Mod Manager with Undo, Benchmark V2 |
| [2.0.0 TEST](versions/2.0.0.md) | New engine: Tequila by recompdev. New look, Native and Classic, more than 200 settings |
| [1.26.0](versions/1.26.0.md) | Upscaling quality, less input delay and lighter reflections on Intel Arc, memory check |
| [1.25.0](versions/1.25.0.md) | Real FPS switch for every card on the first page. Ready for the new Arc engine |
| [1.24.0](versions/1.24.0.md) | Intel Arc: Real FPS mode, news about new Arc engines. Crash reports name the changed setting |
| [1.23.0](versions/1.23.0.md) | Intel Arc: gets our own Paradise Core for Intel Arc with one click |
| [1.22.0](versions/1.22.0.md) | Crash reports: one zip with the reason, the log and the settings, without private data |
| [1.21.0](versions/1.21.0.md) | Works with ParadiseMP, the server launcher, and finds the engine next to it |
| [1.20.0](versions/1.20.0.md) | Intel Arc: light passes in order, safe Global Illumination, smaller textures on 8 and 10 GB cards |
| [1.19.0](versions/1.19.0.md) | Highest FPS goes further on every card: Performance upscaling, and lighter reflections, water, grass, trees, hair, fog and small effects |
| [1.18.0](versions/1.18.0.md) | Intel Arc: strict shader math, against purple and white sparkles on cars and white blobs on roads |
| [1.17.3](versions/1.17.3.md) | Fixed: a web shortcut or another wrong file could be chosen as the game, and the game then closed after 0 seconds (code 1) |
| [1.17.2](versions/1.17.2.md) | Play downloads missing engine and frame generation files by itself, without asking first, then starts the game |
| [1.17.1](versions/1.17.1.md) | Fixed: "The file check did not finish" stopped players before the game started |
| [1.17.0](versions/1.17.0.md) | Intel Arc B570 and B580: two engine switches against colored speckles, also used when the shaders are built |
| [1.16.0](versions/1.16.0.md) | New look, the same as Paradise Core: teal and navy, slanted tabs, arrow pickers and Play at the bottom right |
| [1.15.0](versions/1.15.0.md) | Intel Arc: Paradise recognises an engine with Arc support, such as the new Paradise Core, and uses it without asking you to switch |
| [1.14.0](versions/1.14.0.md) | New Frame generation picker on Options: Auto, DLSS, FSR or XeSS |
| [1.13.2](versions/1.13.2.md) | Fixed: the game could not start in a new Paradise Core or VODKA folder, because Microsoft's Direct3D files were missing |
| [1.13.1](versions/1.13.1.md) | Recognises Paradise Core when it is built from source |
| [1.13.0](versions/1.13.0.md) | Plays with Paradise Core on its own: no separate VODKA download needed |
| [1.12.0](versions/1.12.0.md) | New FPS limit in Options: Auto, 30, 60, 120, 240 or 260 |
| [1.11.0](versions/1.11.0.md) | Fixed: Install on SuperGTA now installs it |
| [1.10.0](versions/1.10.0.md) | New: Update mods and Install Homestead buttons in Paradise Core's launcher open Paradise and do the job |
| [1.9.0](versions/1.9.0.md) | New Update mods button in Mods, Installed: gets the newest version of your mods |
| [1.8.0](versions/1.8.0.md) | Fixed: turning off the 60 FPS limit now works |
| [1.7.1](versions/1.7.1.md) | Fixed: Homestead now installs from Mods > Browse |
| [1.7.0](versions/1.7.0.md) | Fixed: VISE stopped before it finished |
| [1.6.2](versions/1.6.2.md) | Fixed: VISE now installs from Mods > Browse |
| [1.6.1](versions/1.6.1.md) | The version now shows in the launcher and its window title |
| [1.6.0](versions/1.6.0.md) | Save transfer from other launchers |
| [1.5.0](versions/1.5.0.md) | V-Sync 60 FPS |
| [1.4.0](versions/1.4.0.md) | GTA6 Mods and SixM tabs, with a local host for testing scripts |
| [1.3.0](versions/1.3.0.md) | Mod browser, Custom Radio and story saves |
| [1.2.0](versions/1.2.0.md) | Options, Saves and Tools tabs, automatic save backups, play time |
| [1.1.0](versions/1.1.0.md) | First version: profiles, live meters, Build shaders and Play |


## Build it

You need [Go](https://go.dev/dl/). There are no other packages.

```
go build -trimpath -ldflags "-H windowsgui -s -w" -o Paradise.exe .
go test ./...
```

`python release.py 2.1.1 "What changed"` makes a new version with its zips.

## License

GPL v3, see `LICENSE`. Credits are in `NOTICE.txt`.
