[Français](README.fr.md)

# SHOBS

A shiny hunting dock for OBS on Windows. It detects encounters on one or more consoles, keeps the counters, and shows the Pokémon, its battle base and your statistics in your scenes. Available in English and French.

*This software is vibe coded with Claude.*

## Install

1. Download **[SHOBS.zip](https://github.com/cobaltpkmn/SHOBS/releases/latest/download/SHOBS.zip)** and unzip it somewhere permanent, for example `Documents\SHOBS`. Not in Program Files.
2. In OBS: **Tools > WebSocket Server Settings**, check "Enable WebSocket server".
3. **Tools > Scripts > +**: choose `SHOBS.lua`. The panel address appears on the right, copy it.
4. **Docks > Custom Browser Docks**: name it `SHOBS`, paste the address, then Apply.

SHOBS then starts and closes with OBS. The program is not signed with Microsoft, so Windows may show a warning the first time.

## Update

A banner appears in the dock when a new version is out. Click **Update** and it is installed the next time OBS starts. Hunts, counters and images live in `%APPDATA%\SHOBS` and are not touched.

## Features

- Counts encounters by image recognition, on several consoles at once, together or separately.
- Creates the sources in OBS: Pokémon, battle base, counter, date, statistics, encounter slots.
- Shiny button: stops the hunt and switches to the scene of the right console.
- Groups, hotkeys and Stream Deck.

The full manual is in [README.txt](README.txt).

## Privacy

SHOBS runs on your computer and sends no data. It connects to GitHub to download the sprites you show and to look for updates. Every update is signed, and refused if the signature or a file does not match.

## Build

With Go 1.27.5:

```
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-H windowsgui -s -w" -o SHOBS.exe .
```

## Credits

- Data (encounter rates, names, Pokémon sprites): [PokeAPI](https://github.com/PokeAPI).
- Base sprites: ripped by Sunday-Domeko.
- Encounter calculation: Angeflo, based on the idea of Pokémon Encounter Calculator.
- Other images (overlay, sprites and more): cobaltpkmn.
- Vibe coded: the code was partially written and corrected with Claude.
- Pokémon, its names and graphics belong to Nintendo, Creatures Inc., GAME FREAK and The Pokémon Company. This is a fan project, not affiliated with them.
