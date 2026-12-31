# Paradise: every version

Newest first.

## 2.1.0 TEST

### What changed
- New engine version: Tequila 1.1.0 by recompdev ([recompdev/tequila](https://github.com/recompdev/tequila)). Paradise-Full.zip has it inside. Your settings are backed up before the update, and your mods, saves and options stay
- After the update, Native builds render.pack once more, and Classic makes changed shaders again. Paradise says so and does not take it for an error
- New settings: render scale from 33 to 100%, third-person view angle, depth of field only in cutscenes, finer hair, console-level detail, water in Ray Reconstruction, memory governor, smoother turning, and calls on the DualSense
- FPS cap: any number from 10 to 1000
- Resolution on Auto goes by your screen
- Versions: a menu with all versions of Tequila. Going back needs no download when the version is still on your PC. Test builds are off until you switch them on
- Settings as a file with date and time: export, import and backups. Files of Tequila's own launcher can be imported too
- Hotkeys: change or switch off Tequila's keys, such as F3, F5 to F8 and F12
- Mod Manager: Undo, finds files that were changed by hand, uses one copy of libraries that several mods bring, keeps VISE packages whole, and installs patches for Native
- Benchmark V2 (experimental): ten scenes on a copy of your saves. Needs Native mode
- OptiScaler frame generation now also for AMD and Intel, and it keeps what you saved in its own menu
- Launch check: tells you about RivaTuner, about SMT on X3D processors, and more about small graphics cards
- Shaders: Paradise now says how many still have to be built for your card. Before, it said "ready" too early. If the wait is too long, Play sooner starts the game earlier, with short stops in new places
- Portuguese of Portugal is new. New texts are translated in all languages Tequila has

## 2.0.0 TEST

### What changed
- New engine: Paradise now runs the game with Tequila 1.0.0, made by recompdev ([recompdev/tequila](https://github.com/recompdev/tequila)). The old engine and everything that belonged to it is gone
- New look: every page is made new, with seven sections: Home, Play, Graphics, Engine, Mod Manager, Settings and Patch Notes
- Native and Classic: choose how the game runs. Native builds render.pack once at its first start. That can take several minutes, and Paradise shows how far it is
- Graphics: more than 200 settings of Tequila with a search, ten presets, and your own presets to save, compare, import and export
- What your card cannot do is marked and says why, for NVIDIA, AMD and Intel
- Connection: you choose the Tequila folder and game_scarlett_master.exe. Paradise uses only these two places and searches nothing
- Engine page: installs, checks, repairs and updates Tequila with its SHA-256, and goes back to an older version
- Tequila comes with it: Paradise-Full.zip has it inside. With Paradise.zip one button sets up everything
- Tequila's menu in the game (F10) has the colors of Paradise
- Shaders: Paradise offers to prepare them before the first start, and says when the NVIDIA profile is not set
- Launch check: shows before the start what is missing and how to fix it
- Your saves and settings stay. Your old mods are not deleted, but you add them again in the Mod Manager. Paradise copies your settings before every change

### No longer in Paradise
- The old engine, Paradise Core and the Arc engine. 1.26.0 stays the version for them
- Custom Radio, and the one-click installs of VISE and Homestead. You can still add mods as a file
- Intel Arc has only early support in Tequila. Does 1.26.0 work well on your Arc card? Then stay on it for now

## 1.26.0

### What changed
- New: Upscaling quality in Settings, Graphics, from Ultra performance to Ultra quality. It works with Real FPS on, so Ultra quality gets the lighter effects too
- Intel Arc: Real FPS is switched on once by itself. Generated frames are off then, so the controls answer faster. You can switch it off
- Intel Arc with engine version 16: Real FPS takes reflections from the picture instead of ray tracing. That frees time and up to 512 MB on the card
- Intel Arc with engine version 16: new switch Full Arc GPU use (test) in Settings, Game. The card does more work at once. It can crash, and Paradise switches it off after a crash
- PCs with 16 GB of memory or less: before a game Paradise names the programs that use the most memory, when too little is free

## 1.25.0

### What changed
- New: the Real FPS switch is on the first page, Settings, Graphics, and works on every graphics card. Before, only PCs with Intel Arc showed it
- Real FPS and Frame generation switch each other off, so it is always clear which one is on
- Ready for version 16 of Paradise Core for Intel Arc: character animation work on the card may overlap, and the slow switches of version 14 and 15 are gone
- Intel Arc: tells you when Resizable BAR is switched off, with steps to switch it on
- Intel Arc: Build shaders tells you when the game has to run once first
- The first start of a new version shows what is new at the bottom

## 1.24.0

### What changed
- Intel Arc: new Real FPS mode in Settings, Game. No generated frames, lighter effects and a smaller picture inside. Expected about 30 real FPS instead of 20 on a B570, not confirmed yet. The picture is softer
- Intel Arc with six or more processor cores: Highest FPS uses the free processor power for a longer view, so fewer things fade in and out
- Paradise tells you when a new Paradise Core for Intel Arc is out and keeps your keys, mods and files when it updates
- Crash reports name the F10 setting that was changed right before a crash
- Intel Arc: one more processor thread makes shaders while you play

## 1.23.0

### What changed
- Intel Arc: Paradise now gets our own Paradise Core for Intel Arc. When the engine in use has no Arc corrections, press Yes once and Paradise downloads it, checks it and switches to it
- It finds the newest Arc engine by itself, so a new engine does not need a new launcher
- Build shaders also offers the right engine first, so shaders are not built for the wrong one
- Paradise no longer suggests an engine without Arc corrections when you already use one that has them
- If the download fails, the next Play offers it again

## 1.22.0

### What changed
- Crash reports: when the game crashes, Paradise saves one zip with the reason, the game log, your settings, mods and PC. Send it and we can find the fault
- It says in plain words what most likely happened and what to try
- Also when Paradise itself crashes, or when the PC goes down while you play
- System, Tools, Crash report: save one at any time, for a broken picture, low FPS or a frozen game
- Your name, PC name, IP addresses and passwords are taken out. Nothing is sent by itself

## 1.21.0

### What changed
- Works with ParadiseMP: pick a server there and it starts the game through Paradise with your settings
- If Paradise is already open, Play in ParadiseMP uses that window and does not open a second one
- Finds the engine by itself when Paradise is next to your vodka-win64 folder

## 1.20.0

### What changed
- Intel Arc B570 and B580: the game's light passes run one after another, so the light does not fall apart. This also helps the Arc engine you already have
- Intel Arc: Global Illumination stays at Medium or High. Low made the light flash and Ultra broke it up
- Intel Arc with 8 or 10 GB of video memory: smaller textures, against the freezes when the memory is full

## 1.19.0

### What changed
- Highest FPS goes further on every card: Performance upscaling, and lighter reflections, water, grass, trees, hair, fog and small effects
- Leaving Highest FPS gives the game its own values back. What you set yourself with F10 is kept

## 1.18.0

### What changed
- Intel Arc: strict shader math, against purple and white sparkles on cars and white blobs on roads. Shaders have to be built once more
- Weak PCs and Highest FPS: steadier, cheaper lighting. Bounced light and sun shadows stay at medium so they do not flash or vanish, and fog, lamp shadows and water reflections cost less
- Lighting you chose yourself with F10 is kept

## 1.17.3

### Fixed
- A web shortcut or another wrong file could be chosen as the game, and the game then closed after 0 seconds (code 1)

### Also in this version
- Paradise checks that the game and the engine are the right files, finds the game in the same folder when it can, and repairs a wrong choice from an older version
- A damaged or incomplete game file gets its own message

## 1.17.2

### What changed
- Play downloads missing engine and frame generation files by itself, without asking first, then starts the game

## 1.17.1

### Fixed
- "The file check did not finish" stopped players before the game started

### Also in this version
- The engine's files are now downloaded by Paradise itself, with no extra window and with progress in MB
- Three ways to download and a second address for Microsoft's file, so a blocked one no longer ends it
- Files that another engine on the PC already has are copied, not downloaded again
- One failed file no longer stops the others, and the game can start without the optional ones
- If a download fails, Paradise says which file and why, offers your browser instead, and finds the file in Downloads

## 1.17.0

### What changed
- Intel Arc B570 and B580: two engine switches against colored speckles, also used when the shaders are built
- Intel Arc: no hardware compute queue, lighter crowds, traffic and view distance, and fewer shader threads during play
- Intel Arc: offers the shader build before the first game with an engine
- Intel Arc: checks the driver version, opens Intel's page when it is old, and holds XeSS at 2x on drivers without 3x and 4x
- XeSS frame generation: a missing libxell.dll is found and downloaded, and after a game Paradise says whether it worked and why not
- Highest FPS and Low delay use XeSS Performance on Intel Arc
- Ryzen 5 5500, 5600G and 5700G: lighter world, because these chips have half the cache
- 12 to 24 GB of RAM: warns when the page file cannot grow or the Windows drive is nearly full
- 16 GB of RAM: keeps more memory free for Windows

## 1.16.0

### New
- New look, the same as Paradise Core: teal and navy, slanted tabs, arrow pickers and Play at the bottom right.

### Also in this version
- Four tabs: Settings, Saves, Mods and System. The other pages are under them. Settings, Files is where you choose the game and vodka.exe.
- The card on the right shows VRAM, GPU, CPU and RAM, and explains the setting under your mouse.
- The arrow next to Play opens Runtime files, NVIDIA profile and the last game log.
- The window is bigger and draws much faster.

## 1.15.0

### What changed
- Intel Arc: Paradise recognises an engine with Arc support, such as the new Paradise Core, and uses it without asking you to switch.

## 1.14.0

### New
- New Frame generation picker on Options: Auto, DLSS, FSR or XeSS. It only shows what your graphics card can run.

### Also in this version
- RTX 50: DLSS up to 4x. RTX 40: DLSS 2x. Intel Arc: XeSS up to 4x. Every card: FSR 2x and XeSS 2x.
- FSR uses FSR 4 on cards that have it and FSR 3.1 on the others.
- Missing frame generation files are offered for download when you press Play.
- Intel Arc: Paradise offers to switch you to the Intel Arc engine, which has corrections for Arc.

## 1.13.2

### Fixed
- The game could not start in a new Paradise Core or VODKA folder, because Microsoft's Direct3D files were missing. Play and Build shaders now offer to download them, then go on
- Build shaders prepared them for the wrong console mode, so the game made many of them again

### Also in this version
- Clear message when Paradise is opened from inside the zip

## 1.13.1

### What changed
- Recognises Paradise Core when it is built from source

## 1.13.0

### What changed
- Plays with Paradise Core on its own: no separate VODKA download needed
- Finds Paradise Core by itself, and asks once before switching from an older VODKA folder
- The Files row now says Core, and shows when Paradise Core is in use

## 1.12.0

### New
- New FPS limit in Options: Auto, 30, 60, 120, 240 or 260

### Also in this version
- Frame cap off still means no limit at all
- If the game closes early with a limit above 60, Paradise goes back to your profile's limit

## 1.11.0

### Fixed
- Install on SuperGTA now installs it. Before, Paradise only opened its page

### Also in this version
- SuperGTA brings VISE along if yours is missing or older than 0.9.10
- Mods, Installed: SuperGTA and other VISE package mods can be switched on, off and removed
- Update mods also updates SuperGTA, and it comes along when you choose another VODKA folder
- Install file knows SuperGTA's zip, also when a site renamed it

## 1.10.0

### New
- Update mods and Install Homestead buttons in Paradise Core's launcher open Paradise and do the job

### Also in this version
- Paradise finds the VODKA folder Paradise Core uses, and asks before switching to it
- Clear message when Paradise Core was started from inside its zip

## 1.9.0

### New
- New Update mods button in Mods, Installed: gets the newest version of your mods

### Fixed
- Updating VODKA in Paradise no longer drops VISE, plugins and scripts

### Also in this version
- Your mods come along when you choose another VODKA folder
- Homestead: uses its maker's update list, and finds second copies in VODKA's extra and shared mods folders
- Homestead: clearer messages after a game when something is wrong

## 1.8.0

### New
- New Frame cap switch in Options: on uses your profile's limit, off removes it
- New palm tree and beach artwork, logo and icon

### Fixed
- Turning off the 60 FPS limit now works. Before, VODKA ignored it

## 1.7.1

### Fixed
- Homestead now installs from Mods > Browse. Install also updates and repairs it
- VISE could not be updated while one of its plugins was switched off

### Also in this version
- Extra copies of Homestead, which stop it from working, move to Removed mods
- After a game, Paradise says so if Homestead did not start
- Warns when your VISE is old enough to crash Homestead

## 1.7.0

### New
- New Updates tab with UPDATE and DOWNGRADE, moved out of Tools

### Fixed
- VISE stopped before it finished. If its own installer fails, Paradise now puts the checked files in place itself

### Also in this version
- If an install still cannot work, Paradise says exactly why and can open the full report
- The Updates tab looks for a new version when you open it, and lists every older version

## 1.6.2

### New
- A warning shows when two mod loaders would replace each other

### Fixed
- VISE now installs from Mods > Browse. Paradise runs its own installer

### Also in this version
- Kerosene, Menyoo and Custom Radio also install from Mods > Browse
- VISE can be switched off or removed under Installed
- Mods that need VISE now say so, and mods with their own steps offer to open their page

## 1.6.1

### What changed
- The version now shows in the launcher and its window title
- CHANGELOG.txt lists what changed in every version

## 1.6.0

### What changed
- Save transfer from other launchers
- Mod manager: turn mods on or off, or remove them
- Fast loading
- GTA6 Mods opens in its own window
- UPDATE and DOWNGRADE buttons

## 1.5.0

### What changed
- V-Sync 60 FPS
- Intel Arc support through VODKA for Intel Arc

## 1.4.0

### What changed
- GTA6 Mods and SixM tabs, with a local host for testing scripts
- Settings that match your processor, graphics card and memory
- Low delay profile, experimental frame rate unlock, keyboard and mouse

## 1.3.0

### What changed
- Mod browser, Custom Radio and story saves
- AMD and other VODKA versions, 18 more languages

## 1.2.0

### What changed
- Options, Saves and Tools tabs, automatic save backups, play time

## 1.1.0

### New
- First version: profiles, live meters, Build shaders and Play

