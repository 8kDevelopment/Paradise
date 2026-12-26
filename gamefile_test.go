package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGameFile(t *testing.T) {
	exe := make([]byte, 4096)
	copy(exe, "MZ")
	exe[0x3c] = 0x80
	copy(exe[0x80:], "PE\x00\x00\x64\x86")
	exe[0x80+22] = 0x22
	d := t.TempDir()
	put := func(rel string, b []byte) string {
		p := filepath.Join(d, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, b, 0o644)
		return p
	}
	// What the player had: a web shortcut beside the game's folder.
	link := put("gta6/_GameDrive Releases and Updates.url", []byte("[InternetShortcut]\r\nURL=https://example.com\r\n"))
	if isGame(link) || gameNear(link) != "" {
		t.Error("a shortcut is no game")
	}
	bad := put("gta6/a/game_scarlett_master.exe", []byte("not a program"))
	if isGame(bad) || gameNear(link) != "" {
		t.Error("a broken file is no game")
	}
	game := put("gta6/GTA VI/game_scarlett_master.exe", exe)
	if !isGame(game) || gameNear(link) != game || gameNear(filepath.Join(d, "gta6", "gone.exe")) != game {
		t.Error(gameNear(link))
	}
	if !isGame(put("x/game_scarlett_master (1).exe", exe)) || isGame(put("x/setup.exe", exe)) || isGame(filepath.Join(d, "gta6")) || isGame("") || gameNear("") != "" {
		t.Error("names")
	}
	big := put("x/renamed.exe", exe)
	os.Truncate(big, 61<<20)
	eng, launch := put("e/vodka.exe", exe), put("e/vodka-launcher.exe", exe)
	os.Truncate(eng, 61<<20)
	if !isGame(big) || isGame(eng) || !isEngine(eng) || isEngine(launch) || engineNear(launch) != eng || isEngine(link) || isEngine(game) {
		t.Error("engine")
	}
	if !badGameLog("Error: malformed image: Unknown file magic") || badGameLog("fine") {
		t.Error("log")
	}
	if p := os.Getenv("REALGAME"); p != "" && !isGame(p) {
		t.Error("the real game is refused")
	}
	if p := os.Getenv("REALENGINE"); p != "" && !isEngine(p) {
		t.Error("the real engine is refused")
	}
}
