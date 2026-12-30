# Install and set up Paradise and ParadiseMP

## What each part is for

| Part | What it does | Where you get it |
|---|---|---|
| **Paradise** (`Paradise.exe`) | The launcher: graphics, mods, saves, and the start of the game | `Paradise-Full.zip` or `Paradise.zip` |
| **Tequila** | Runs the game on Windows. Made by [recompdev](https://github.com/recompdev/tequila) | Inside `Paradise-Full.zip`. With `Paradise.zip`, press **Set up for me** |
| **ParadiseMP** (`ParadiseMP.exe`) | The server launcher. It starts the game through Paradise | `ParadiseMP.zip`, Paradise is already in it |
| **Multiplayer mod** (`sixm.dll` and `sixm_host.dll`) | FasterMP. Made by other people, not included | From its own makers |
| **The game** | Not included, and we can't help you find it. You need your own copy | |

## Before you start

- Windows 10 or 11, 64-bit, with the newest graphics driver.
- A graphics card with hardware ray tracing: RTX 20, RX 6000, Intel Arc, or newer. The game does not start without it.
- 16 GB of memory or more. Let Windows manage the page file, and keep 20 GB free on the Windows drive.
- Always extract a zip first (right-click, **Extract All**). Never open a program from inside the zip.
- Windows may show a SmartScreen warning, because the programs are not code signed. Only download them from github.com/8kDevelopment/Paradise.

## Part 1: install Paradise

1. Extract `Paradise-Full.zip` where you like, but not in the game folder.
2. Open `Paradise.exe`. With the small `Paradise.zip`, press **Connect Tequila**, then **Set up for me**.
3. Press **Connect the game** and choose `game_scarlett_master.exe`.
4. If it says **Install runtime files**, press it. These come from NVIDIA, AMD, Intel and Microsoft.
5. Press **Play**. The first start makes the shaders for your PC. On a slow processor that can take 45 minutes or more. It happens once.

**From Paradise 1:** your saves and graphics settings stay. Add your mods again with **Mod Manager, Add file**. The old engine folder is not needed any more.

**Updating:** Settings, Updates for Paradise, and Engine, Updates for Tequila. Both keep the old version, so you can go back.

## Part 2: choose your settings

- **Graphics, Presets:** High is Tequila's own PS5 Pro preset, fitted to your card. Slower PC? Try Medium or Low.
- **Engine, Mode:** Classic works on most PCs. Native needs game version 1.0.2.1, Resizable BAR and about 11 GB of free space. Its first start builds render.pack once. That can take several minutes, up to half an hour on some PCs. Leave it running.
- **NVIDIA:** press **Set** at NVIDIA profile on the Play page once, and say yes to Windows.
- In the game, **F10** opens Tequila's own menu.

## Part 3: install ParadiseMP

1. Extract `ParadiseMP.zip`. Keep both programs in one folder.
2. Open Paradise once and do Part 1, so the game starts alone.
3. In Paradise, open **Mod Manager**, press **Add file** and choose the FasterMP zip.
4. Open `ParadiseMP.exe`. All four checks should be green. A red one tells you what to do.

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
| Play is blocked | Look at **Launch check** on the Play page. Everything red has to be fixed first |
| Long "Compiling shaders" at the first start | That is normal once. Leave it running. Engine, **Prepare shaders now** does it without the game |
| Native starts Classic instead | Paradise says why. Often Resizable BAR is off in the BIOS, or the PC is too old for it |
| Low FPS | A lower preset or a lower resolution. "Game goes first" stays off on small processors |
| Broken picture or crash | Turn Load mods off, then try the other engine mode |
| A new Tequila is worse | Engine, Updates, **Go back** |
| `yours is build ...` or `HTTP 451` when you join a server | Your FasterMP mod is too old. Get the newest one from [fastermp.app](https://fastermp.app/download) and add it again |
| F8 does nothing | Load mods is off, or the FasterMP files are missing in the Mod Manager |
| You want the old Paradise back | Settings, Updates, Previous versions. Paradise 1 needs its old engine folder |

**Send a crash report:** Engine, Diagnostics, **Save crash report**. Send the zip and write what you were doing. Your name, PC name, IP addresses and passwords are taken out. Nothing is sent by itself.

For ParadiseMP, also send `%AppData%\ParadiseMP\launcher.log`.

## Not tested yet
- The game starts through Tequila on our own PC (RTX 5050, Ryzen 5 1400), up to the start and loading screen. We have not finished a drive through the story world with this version yet
- Native mode: our PC has no Resizable BAR, so nobody of us has seen it build render.pack yet
- AMD Radeon, Intel Arc, HDR, XeSS and mods in a real game
- Joining a server with FasterMP

This is a fan project. It is not connected to Rockstar Games or Take-Two.
