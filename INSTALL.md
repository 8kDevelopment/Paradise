# How to install Paradise, step by step

Take it slowly. There are **10 small steps**, and Paradise shows you the next one: **the big purple button on the Home page is always what comes next.** You cannot break your game with this. Paradise never changes your game files.

**Time:** about 10 minutes, and then one long first start.

## Before you start

Tick these off first:

- [ ] Windows 10 or 11, 64-bit
- [ ] A graphics card with ray tracing: NVIDIA RTX 20 or newer, AMD RX 6000 or newer, or Intel Arc
- [ ] The newest driver for that card, from NVIDIA, AMD or Intel
- [ ] 16 GB of memory or more
- [ ] 20 GB of free space on your Windows drive
- [ ] Your own copy of the game. It is not included, and we can't help you find it

## Step 1: Download

Download **[Paradise-Full.zip](https://github.com/8kDevelopment/Paradise/releases/download/v2.1.0/Paradise-Full.zip)**. That is the only file you need. Tequila, the engine that runs the game, is already inside.

You can ignore the files with "source" in the name. They are for developers.

## Step 2: Extract the zip

1. Open your **Downloads** folder.
2. **Right-click** `Paradise-Full.zip` and choose **Extract All**.
3. Choose a place, for example `C:\Games`, and press **Extract**.

**You should see:** a folder named `Paradise`, with `Paradise.exe` and a folder `Tequila` in it.

> Don't open Paradise from inside the zip, and don't put it in your game folder.

## Step 3: Open Paradise

Double-click `Paradise.exe`.

Windows may show a blue window, "Windows protected your PC". That is because the program is not code signed. If you got the zip from this GitHub page, press **More info**, then **Run anyway**.

**You should see:** the Home page of Paradise.

## Step 4: Check Tequila

Look at the bottom left corner. It should say **Tequila 1.1.0** with a **green dot**.

Red dot? Press the purple button **Connect Tequila**, then **Set up for me**, and wait until it is done.

## Step 5: Connect your game

1. Press the purple button **Connect the game**.
2. Go to your game folder and choose **`game_scarlett_master.exe`**.

**You should see:** two green dots at the bottom left.

![The Home page with the button Connect the game](docs/step5-game.png)

## Step 6: Install the runtime files

If the purple button now says **Install runtime files**, press it and wait. These files come straight from NVIDIA, AMD, Intel and Microsoft, and Paradise checks every one.

The button says **Play** already? Then skip this step.

![The Home page with the button Install runtime files](docs/step6-files.png)

## Step 7: Look at the Launch check

Click **Play** in the menu on the left and look at **Launch check**.

| Dot | What it means |
|---|---|
| Green | All good |
| Yellow | A tip. You can play |
| Red | Has to be fixed first. Press the button beside it |

**NVIDIA card?** Press **Set** at **NVIDIA profile** once, and say **Yes** when Windows asks.

![The Play page with the Launch check](docs/step7-check.png)

## Step 8: Pick your graphics

Click **Graphics**, then **Presets**, and press one:

| Your graphics card has | Start with |
|---|---|
| 6 GB of memory | Low |
| 8 GB of memory | Medium |
| 12 GB or more | High |

You can change it at any time. If you are not sure about **Engine mode**, leave it on **Classic**.

![The presets on the Graphics page](docs/step8-presets.png)

## Step 9: Press Play

1. Close your browser and other big programs. The next step needs your processor.
2. Go to **Home** and press **Play**.
3. If Paradise asks "Prepare the shaders first?", press **Play anyway**. It is the shorter way in. The game can stop for a few seconds in new places at the beginning.

![The question about the shaders](docs/step10-shaders.png)

## Step 10: Wait. This is normal!

The first start builds **shaders** for your graphics card. **It is not frozen and not broken.**

- You see a dark screen with a bar, "Compiling shaders".
- Your processor works at 100%, and your PC can feel slow.
- It can take from some minutes to more than an hour. An old 4-core processor is on the slow side.
- **Leave the game open** until the bar is gone.
- Did you close it? No problem. Finished shaders are kept, and the next start goes on from there.

The next starts are shorter, because finished shaders are kept.

**That's it. Have fun!** In the game, **F10** opens Tequila's menu.

---

# You already have Paradise

**From Paradise 2.0.0**

1. Download and extract **Paradise-Full.zip** into a new folder. **Keep the old folder**, because Paradise goes on using the Tequila in it.
2. Open the new `Paradise.exe`.
3. Press **Update** at "Tequila 1.1.0 is available."

Your settings are backed up first. Mods and saves stay. The next start builds changed shaders again (step 10).

![The update line on the Home page](docs/update.png)

**From Paradise 1**

Do all 10 steps. Your saves and graphics settings stay. Add your mods again in the Mod Manager. The old engine folder is not needed any more.

**Going back:** open **Engine, Versions** for an older Tequila, or **Settings, Updates** for an older Paradise.

---

# Extras

## Mods

1. Open **Mod Manager** and press **Add file**.
2. Choose the zip of the mod and press **Install**.
3. Does something go wrong? Press **Undo**, or switch off **Load mods**.

A mod is a program with full access to your PC. Use only mods you trust.

## Native mode

Native makes a Windows program from your own game. It needs game version 1.0.2.1, **Resizable BAR** switched on in the BIOS, and about 11 GB of free space. The first start builds render.pack once. That can take several minutes, up to half an hour on some PCs. If your PC cannot do it, Paradise says why and uses Classic.

## Online servers with ParadiseMP

1. Do the 10 steps first, so that the game starts.
2. In Paradise, open **Mod Manager**, press **Add file** and choose the FasterMP zip. FasterMP is made by other people and is not included.
3. Download **[ParadiseMP.zip](https://github.com/8kDevelopment/Paradise/releases/tag/mp-v0.6.1)** and extract it.
4. Open `ParadiseMP.exe`. All four checks should be green. A red one tells you what to do.
5. Choose a server and press **Play**.

## Join a server

- **From the list:** press **Play**. If the owner added the server's fingerprint, and the server is on FasterMP's public list, the game joins by itself.
- **By address or invite code:** type `host:port` or a code like `sixm-ab12-cd34-ef56` and press **Connect**.
- **Not joined by itself?** In the game press **F8**, open **Direct connect** and enter the address. ParadiseMP already copied it.

The mod asks for your player name in the game. Your mod needs the same version as the server.

## Show your own servers (for server owners)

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

## Run a server on your own PC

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

---

# If something goes wrong

| What you see | What to do |
|---|---|
| "Windows protected your PC" | Step 3: **More info**, then **Run anyway**, if the zip is from this GitHub page |
| "Compiling shaders" for a long time | Normal at the first start. Leave it open, and close other programs |
| Play is blocked | Open the **Play** page. Fix everything with a red dot |
| I can't find `game_scarlett_master.exe` | It is in the folder of your own copy of the game. Paradise can't bring it |
| Native starts Classic instead | Paradise says why. Often Resizable BAR is off in the BIOS |
| Low FPS | Choose a lower preset, or a lower resolution |
| Broken picture or a crash | Switch **Load mods** off and use **Classic** |
| The new Tequila is worse for me | **Engine, Versions**, and go back to the older one |
| `yours is build ...` or `HTTP 451` when you join a server | Your FasterMP is too old. Get the newest one from [fastermp.app](https://fastermp.app/download) and add it again |

**Still stuck?** Open **Engine, Diagnostics** and press **Save crash report**. Send us the zip and write what you were doing. Your name, PC name, IP addresses and passwords are taken out. Nothing is sent by itself.

# Not tested yet

- On our own PC (RTX 5050, Ryzen 5 1400) the update, going back and the start in Classic work, up to the shader screen. We have not played through the story world with this version yet
- Native mode and Benchmark V2: our PC has no Resizable BAR, so we could not run them
- AMD Radeon, Intel Arc, HDR, OptiScaler, controllers, and mods inside the running game
- Joining a server with FasterMP

# Credit

**[Tequila](https://github.com/recompdev/tequila)** is made by **[recompdev](https://github.com/recompdev)** (GPL-3.0). All credit for running the game on Windows goes to recompdev and the people named in its [ATTRIBUTION](https://github.com/recompdev/tequila/blob/main/ATTRIBUTION.md). Paradise is the launcher around it. The Tequila files in Paradise-Full.zip are the official ones, unchanged. Thank you, recompdev!

This is a fan project. It is not connected to Rockstar Games or Take-Two.
