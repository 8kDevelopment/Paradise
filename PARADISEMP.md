# ParadiseMP: every version

The server launcher. Its source is in [paradisemp](paradisemp). How to install it is in [INSTALL.md](INSTALL.md).

## 0.6.1 TEST
### What changed
- Comes with Paradise 2.1.0 and works with Tequila 1.1.0
- New install guide, step by step

## 0.6.0 TEST
### What changed
- Works with Paradise 2 and Tequila
- Finds Tequila and your game through Paradise, or in a Tequila folder beside it
- Comes with Paradise 2.0.0

## 0.5.3
### What changed
- Comes with Paradise 1.26.0: Upscaling quality, less input delay on Intel Arc, and a memory check before the game
- ParadiseMP itself works the same as 0.5.2

## 0.5.2
### What changed
- Comes with Paradise 1.25.0: the Real FPS switch is on the first page and works on every graphics card
- ParadiseMP itself works the same as 0.5.1

## 0.5.1
### What changed
- Comes with Paradise 1.24.0: Real FPS mode for Intel Arc, news about new Arc engines, and clearer crash reports
- ParadiseMP itself works the same as 0.5.0

## 0.5.0
### What changed
- Warns you when your FasterMP mod is too old to update itself ("yours is build 197", "HTTP 451"), and says how to fix it
- Compares your game with your own server: the Host page and Play here tell you when the builds don't fit
- Your server gets processor time before the game once it has loaded, so scripts such as chat and races should no longer be stopped while you play on the same PC
- Stopping a server right after it started lets it close properly
- Comes with Paradise 1.23.0, which gets our own engine for Intel Arc

## 0.4.1
### Changed
- Comes with Paradise 1.22.0, which saves a crash report when the game crashes
- ParadiseMP itself works the same as 0.4.0

## 0.4.0
### Added
- Database tab: see the server's databases, back them up, go back to an older copy
- Import a .sql file from phpMyAdmin, HeidiSQL or mysqldump
- MySQL and MariaDB settings with a connection test. They only show if your server program can use them
### Fixed
- Backups are complete, even if the server was running. It stops for a moment and starts again

## 0.3.0
Not released on its own. Everything in it is in 0.4.0.
### Added
- Host page: make and run FasterMP servers on your own PC, more than one if you like
- Console with commands
- Resources: turn scripts on or off, restart them, import a zip
- Listing: name, description, tags and logo, and the lines for your own server list
- Settings: who can join, port, players, welcome message, time, weather, traffic, police, anticheat
- Backups and files, and an invite code to copy
- A server keeps running when you close the window. Open ParadiseMP again to see it

## 0.2.0
### Added
- Play starts the game through Paradise, with your own graphics, mods and saves
- Four checks show if Paradise, the engine, the game and the multiplayer mod are ready, and what to do if not
- Connect with an address or an invite code
- Joins by itself when the server list has the server's fingerprint
- Play without a server
- A button that opens Paradise for graphics and game settings
### Changed
- Player name, program and launch options are only needed if you start another program

## 0.1.0
The first version, not released here: server list, favorites, news, connect by address, and starting a program of your choice.
