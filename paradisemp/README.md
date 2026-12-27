# ParadiseMP 0.4.0

The server launcher for Paradise. It contains no game files and no multiplayer mod.

## Play

1. Extract the whole zip. Keep `ParadiseMP.exe` and `Paradise.exe` in one folder. Put that folder next to your `vodka-win64` folder, or put both files inside your Paradise Core folder.
2. Open `ParadiseMP.exe`. The four checks under the picture should all be green: Paradise, Engine, Game, Multiplayer mod.
3. If one is red, the text under it says what to do. "Graphics and game settings" opens Paradise.
4. Press Play on a server.

A server with a fingerprint in the list is joined by itself. For any other server the address is copied: in the game press F8, open Direct connect and enter it. You can also paste an invite code such as `sixm-ab12-cd34-ef56`.

The multiplayer mod is FasterMP (`sixm.dll` and `sixm_host.dll`), made by other people. Both files go in the `mods` folder of the engine. Your player name is asked by the mod, in the game.

Windows may show a SmartScreen warning because the program isn't code signed.

## Run your own server

The **Host** page runs FasterMP servers on this PC: console, resources, database, listing, settings, backups and files. The server program is made by other people and is not included. ParadiseMP asks for its zip once.

A running server goes on when the window is closed. Opening ParadiseMP again shows it. Everything is kept in `%LocalAppData%\ParadiseMP`.

## Show your own servers

1. Copy `feed.example.json`, fill in your servers and news, and host it at an `https://` address.
2. Put a file named `paradise.json` beside `ParadiseMP.exe`:

       {
         "feed_url": "https://your-site.com/feed.json",
         "website": "https://your-site.com"
       }

3. Give players both files together.

For each server:

- `address`: `host:port`, or an invite code.
- `fingerprint`: the 64 letters and digits of the server's certificate. With it, the game joins by itself. The server must also be on the mod's public list, with the same address. Leave it empty if you don't have it.
- `mode`: `free` if the server's name on that list ends in "(free roam)", `story` if it ends in "(story mode)", otherwise `any`.
- `status_url`: optional, a page that returns `{"players": 7, "max_players": 64}`.

For update notices, raise `update.version` in the feed and set `update.url` to your download page. The launcher opens that page. It never installs anything by itself.

## Build it

Needs Go 1.24 or newer and nothing else.

    go test ./...
    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o ParadiseMP.exe .

Player settings and the log are kept in `%AppData%\ParadiseMP`.
