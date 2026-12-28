# Install and set up Paradise and ParadiseMP

## What each part is for

| Part | What it does | Where you get it |
|---|---|---|
| **Paradise** (`Paradise.exe`) | The launcher. It sets graphics, FPS, mods and saves, then starts the game | `Paradise.zip` |
| **ParadiseMP** (`ParadiseMP.exe`) | The server launcher. Pick a server, and it starts the game through Paradise | `ParadiseMP.zip`, Paradise is already in it |
| **Engine** (`vodka.exe`) | Runs the game on Windows. Paradise Core is our version | [Paradise Core, version 8](https://github.com/8kDevelopment/Paradise/releases/tag/core-0.9.2-v8). Intel Arc: [version 16 TEST](https://github.com/8kDevelopment/Paradise/releases/tag/core-0.9.2-v16), Paradise gets it for you |
| **Multiplayer mod** (`sixm.dll` and `sixm_host.dll`) | FasterMP. It does the online part inside the game. Made by other people, not included | From its own makers |
| **The game** | Not included, and we can't help you find it. You need your own copy | |

Only want to play alone? You need Paradise, the engine and your game. ParadiseMP and the mod are only for servers.

## Before you start

- Windows 10 or 11, 64-bit, with the newest graphics driver. Intel Arc needs 32.0.101.9261 or newer.
- 16 GB of memory or more is best. With less, let Windows manage the page file and keep 20 GB free on the system drive.
- Always extract a zip first (right-click, **Extract All**). Never open a program from inside the zip.
- Windows may show a SmartScreen warning, because the programs are not code signed. Only download them from github.com/8kDevelopment/Paradise.

## Part 1: install Paradise

1. Extract the engine, for example to `D:\Games\Paradise-Core`.
2. Extract `Paradise.zip` and put `Paradise.exe` in that same folder. Replace the older one if Windows asks.
3. Open `Paradise.exe`.
4. Go to **Settings, Files**. Choose your game file `game_scarlett_master.exe`, and `vodka.exe` if it was not found by itself.
5. Go to **System, Tools** and press **Check** at Runtime files. It downloads files the engine needs.
6. Press **Build shaders** once and let it finish. The first time takes a while.
7. Press **Play**.

**Updating:** close Paradise and replace `Paradise.exe`. Your settings, saves and mods stay.

## Part 2: choose your settings

**Settings, Graphics**

| Quality preset | Best for |
|---|---|
| Balanced | Start here |
| Highest FPS | Slow PCs and old processors. Emptier streets and a shorter view |
| Steady 30 | An even 30 FPS without generated frames |
| Low delay | The quickest controls, without generated frames |

- **Resolution:** 1920x1080 is a good start. Lower gives more FPS.
- **Frame generation** makes extra frames, so the game looks smoother. Turn it off if the controls feel slow.
- **Frame generation type:** leave it on Auto. Paradise picks DLSS, FSR or XeSS for your card.
- **Upscaling quality:** Ultra performance gives the most FPS, Ultra quality the sharpest picture. Auto follows your preset, or picks the most FPS when Real FPS is on.
- **Real FPS:** no generated frames and a lighter, softer picture, so the game itself makes more frames. Try it when the game feels slow.
- **FPS limit:** Auto follows your preset. You can also pick 30, 60, 120, 240 or 260.
- **V-Sync 60 FPS:** turn it on if the picture tears.

**Settings, Game**

- **Load mods:** must be on for multiplayer.
- **Keyboard and mouse:** turn it on if you don't use a controller.
- **Fast loading:** quicker start, but new places may stutter once.

In the game, **F10** opens the engine's own graphics menu.

## Part 3: install ParadiseMP

Do Part 1 first, so the game starts alone.

1. Extract `ParadiseMP.zip`.
2. Put `ParadiseMP.exe` and `Paradise.exe` in your engine folder. Your engine folder is called `vodka-win64`? Then you can also keep the ParadiseMP folder next to it.
3. Put `sixm.dll` and `sixm_host.dll` in the `mods` folder of the engine, directly, without another folder inside.
4. Open `ParadiseMP.exe` and look at the four checks:

| Red check | What to do |
|---|---|
| Paradise | Put `Paradise.exe` in the same folder as `ParadiseMP.exe` |
| Engine | Open Paradise and choose `vodka.exe` in Settings, Files |
| Game | Open Paradise and choose your game file in Settings, Files |
| Multiplayer mod | Check the two mod files, and that Load mods is on in Paradise |

5. Press **Play without a server** once to see that everything works.

## Part 4: join a server

- **From the list:** press **Play**. If the owner added the server's fingerprint, and the server is on FasterMP's public list, the game joins by itself.
- **By address or invite code:** type `host:port` or a code like `sixm-ab12-cd34-ef56` and press **Connect**.
- **Not joined by itself?** In the game press **F8**, open **Direct connect** and enter the address. ParadiseMP already copied it.

The mod asks for your player name in the game. Your mod needs the same version as the server.

## Part 5: show your own servers (for server owners)

Until you do this, ParadiseMP shows three example servers that can't be joined.

1. Copy `feed.example.json` and rename the copy to `feed.json`. Fill in your servers and news.
2. Put it on a web address that starts with `https://`.
3. Make a file named `paradise.json` next to `ParadiseMP.exe`:

```json
{
  "feed_url": "https://your-site.com/feed.json",
  "website": "https://your-site.com"
}
```

4. Give your players both files.

One server in `feed.json` looks like this:

```json
{
  "name": "Paradise Roleplay (free roam)",
  "address": "play.yourserver.com:30120",
  "description": "Our main server",
  "tags": ["roleplay"],
  "max_players": 64,
  "status_url": "",
  "fingerprint": "",
  "mode": "free"
}
```

| Setting | What to enter |
|---|---|
| `address` | `host:port`, or an invite code |
| `fingerprint` | The 64 letters and digits of the server's certificate. Leave it empty if you don't have it: players then join with F8 |
| `mode` | `free` if the name on the public list ends in "(free roam)", `story` if it ends in "(story mode)", else `any` |
| `max_players` | The number of places |
| `status_url` | Optional: a page that answers `{"players": 7, "max_players": 64}` |

Want an update notice in ParadiseMP? Set `update.version` in the feed to the new number and `update.url` to your download page.

## Part 6: run a server on your own PC

ParadiseMP has a **Host** page. It runs FasterMP servers, the ones ParadiseMP players can join.

1. Open **Host** and press **Open the download page**. Download the FasterMP server for Windows. It is made by other people and is not included.
2. Press **Choose the zip** and pick the file you downloaded. You don't have to extract it.
3. Give your server a name, choose who can join, and press **Create**.
4. Press **Start**. If Windows asks about the firewall, allow it on private networks. Playing with people from the internet needs public networks too.
5. **Friends** servers: press **Copy invite code** and send it to your friends. They paste it in ParadiseMP or in the game.

| Tab | What you can do |
|---|---|
| Console | See what the server says and type commands |
| Resources | Turn scripts on or off, import a zip, restart a script |
| Database | See, back up, restore and import the server's databases |
| Listing | Name, description, tags and logo. "Copy for my server list" makes the lines for your `feed.json` |
| Settings | Who can join, port, players, welcome message, time, weather, traffic, police, anticheat |
| Backups | Back up the server and go back to a backup |
| Files | Open the folder and settings, check them, or delete the server |

- **Database:** nothing to set up. The server has its own database and also answers scripts made for MySQL and oxmysql. **Import a .sql file** takes a file from phpMyAdmin, HeidiSQL or mysqldump.
- **Your own MySQL or MariaDB:** only if your server program can use one. ParadiseMP looks for that and then shows the boxes. The normal FasterMP server uses its own database.
- **Backups:** if the server runs, it stops for a moment and starts again, so the copy is complete.
- **Closing the window:** a running server goes on. Open ParadiseMP again to see it, and press **Stop** to end it.
- **Friends can't join?** Leave "Open the port on my router" on. If your router doesn't allow it, forward UDP port 30120 to your PC.
- **ZexM servers are something else.** They stay in the ZexM launcher, and ParadiseMP players can't join them. Scripts for ZEX, ESX and QBCore need their own framework.
- Servers are kept in `%LocalAppData%\ParadiseMP\servers`.

## If something goes wrong

| Problem | Try this |
|---|---|
| "Paradise is open from inside the zip" | Extract the whole zip first |
| "The game file is wrong" | Choose `game_scarlett_master.exe` in Settings, Files |
| Low FPS | Highest FPS preset, and a lower resolution in Settings, Graphics |
| Game closes while loading | Close other programs. Use fewer mods. Press Check in System, Tools |
| `yours is build ...` or `HTTP 451` when you join a server | Your FasterMP mod is too old and can no longer update itself. Close the game, open the FasterMP launcher from [fastermp.app](https://fastermp.app/download), choose the engine folder you play with and install again. ParadiseMP 0.5.0 warns you before you join |
| Server console: `took longer than 500 ms: stopped` | The PC is too busy with the game. Stop the server, update to ParadiseMP 0.5.0 and start it again. If it stays, choose a frame limit in Paradise |
| Few real FPS on Intel Arc | Settings, Graphics: switch Real FPS on and set Upscaling quality to Auto. Still too few? Choose 1664x936 in Settings, Graphics |
| The game crashes after a change in the F10 menu | Get the newest engine in System, Versions, and leave that setting alone while you play |
| The controls react late | Switch Frame generation off, or Real FPS on, in Settings, Graphics. Generated frames below about 25 real FPS add a lot of delay |
| Very low FPS on Intel Arc | Switch on Resizable BAR in the BIOS of the PC, use Intel driver 32.0.101.9261 or newer, get the newest Paradise Core for Intel Arc in Paradise under System, Versions, and switch on Real FPS in Settings, Graphics |
| Light or colors are broken on Intel Arc | Press Play in Paradise 1.23.0 or newer and press Yes when it offers Paradise Core for Intel Arc. Then press Build shaders once |
| F8 does nothing | Load mods is off, or the two mod files are in the wrong folder |
| A server refuses you | Your FasterMP has another version than the server |
| A new version is worse | System, Updates, DOWNGRADE |

**Send a crash report:** when the game crashes, Paradise 1.22.0 and newer saves a zip and offers to show it. Send that zip, and write what you were doing.
Broken picture, low FPS or a frozen game? Press **Save** at Crash report in System, Tools, and send the zip with a screenshot.
Your name, PC name, IP addresses and passwords are taken out. The zips are in `%LocalAppData%\Paradise\Crash reports`. Nothing is sent by itself.

For ParadiseMP, also send `%AppData%\ParadiseMP\launcher.log`.

## Not tested yet

- ParadiseMP opens on Windows and finds all four parts. Joining a real server through it has not been confirmed yet.
- The Host page has started and run a real FasterMP server on Windows. The Database tab has not been confirmed with a real server yet.
- Engine version 16 for Intel Arc has a new base and has not been played on an Arc card yet. If it gives you trouble, use version 14: a player with a B570 reports that the light is right there.

This is a fan project. It is not connected to Rockstar Games or Take-Two.
