SHOBS - SHINY HUNTING DOCK FOR OBS
(Notice en français : LISEZMOI.txt)

INSTALL (only once)
1. Unzip the folder somewhere permanent, for example Documents\SHOBS.
   Not in Program Files: SHOBS must be able to write to its folder.
2. OBS > Tools > WebSocket Server Settings: check "Enable WebSocket server".
3. OBS > Tools > Scripts > +: choose SHOBS.lua.
   The "Panel address" appears on the right: copy it.
4. OBS > Docks > Custom Browser Docks: name it "SHOBS", paste the address, Apply.
From then on, SHOBS starts and closes with OBS.
To use it in French: Settings tab > SHOBS language.

CREATE A HUNT
New hunt > choose the OBS source > Capture the image to detect.
Go to an encounter, click Freeze, go back if needed, then frame a detail that never changes
(battle menu text, HP box), without the Pokémon or the background.

SEVERAL CONSOLES
- Same counter: add the consoles to the same hunt.
- Separate counters: one hunt per console. They run at the same time.

POKÉMON, BASE AND COUNTER ON SCREEN
Choose the Pokémon in the hunt. When you save, SHOBS creates the sources
"Sprite - Pokémon (SHOBS)", "Counter - Hunt (SHOBS)" and "Overlay - Hunt (SHOBS)" in the
current scene. Move and resize them in the OBS preview like any other source.
Overlay tab: add or edit Pokémon, bases, imported images and text (font, all caps, colors,
outline, animation). Each item creates its own OBS source.
Next hunt: "Reuse those of..." keeps the same sources in the same place.

SHINY!
Press "Shiny" on a running hunt: it stops, keeps its counter and stays in the list.
Choose the console from the images: OBS switches to the scene you picked, shows that console
and hides the others. The console must already be in that scene. Your webcam and everything
else are left alone. You choose the scene once; it is remembered for the group.
"Cancel" restarts the hunt. "Back to" returns to the previous scene.

CONSOLES (SEVERAL DS)
Consoles tab: match each source with its console, then lock it. If a console's ID changes
when you restart its capture software, SHOBS gives it back to its source. Always start the
captures in the same order. Two consoles swapped? Pick the right one: they switch places.
"+ Add a console" creates its source in the current scene. Click a name to rename the console
everywhere in OBS. "Delete" removes it from the list or from OBS.

GROUPS
Drag a hunt to move it or to put it in a group. Grab it anywhere except on its buttons.
The gear button renames the group, sets its game, adds a hunt, moves it up or ungroups it
(the hunts are kept). "Start" starts the whole group.

COLOR
Picked at random from the sprite's main colors. Click the hunt's name to choose another one.

ENCOUNTER SLOTS
Click a hunt's name, then open "Encounter Slots". Choose the game, location and encounter
type: the Pokémon and their rates are filled in. For your own location: Location > "Custom",
type its name, then add the Pokémon and their rates. The percentages take into account the
time of day, season, swarms, Poké Radar, radio, GBA cartridge, Repel and the abilities Static,
Magnet Pull, Keen Eye and Intimidate. When Repel is active,
its level is shown in the box (see the Overlay tab). You can edit everything. "Save and show the
location in OBS" creates the box on screen.

DATE, TIME AND STATISTICS
Overlay tab: "Show date and time" in one click.
In a text: {hours}:{minutes}:{seconds}, {day} {weekday} {month} {monthnum} {year},
{count} {name} {pokemon} {rate} {chance} {duration} {perhour} {area} {total}.
Time only runs while the hunt is running; setting the counter to 0 resets it.

THRESHOLD
The bar shows the live match, the white line is the threshold.
An encounter is missed: lower the threshold. A false one is counted: raise it, or frame an
area with more text.

HOTKEYS / STREAM DECK
OBS > Settings > Hotkeys, search for "SHOBS". Then use the same keys in a Stream Deck
"Hotkey" action. Numbers 1 to 6 follow the order of the list.
"SHOBS - shiny on console 1 to 4" switches scene without opening the dock.

YOUR DATA
It is in %APPDATA%\SHOBS, outside the program folder: replacing the program deletes nothing.
One backup per day is kept in "sauvegardes". Settings tab > Open folder.

EXPORT / IMPORT
Settings > "Export" creates a .shobs file in Downloads with your hunts, groups, locations and
images. "Import" adds it to your hunts or replaces everything (a copy is kept). Then, if needed,
Overlay > "Recreate missing sources in OBS".

UPDATES
When a new version is out, a banner appears in the Hunts tab. Click "Update": it is installed
the next time OBS starts. Your data is kept.
A problem? Close OBS and rename SHOBS-ancien.exe to SHOBS-maj.exe: the previous version comes
back the next time OBS starts.

PRIVACY
SHOBS talks to OBS on your computer. It uses the Internet to download the sprites you show
(public PokeAPI library on GitHub), then keeps them, and to look for updates on GitHub.
No data is sent. It reads the WebSocket password from the OBS settings so you don't have to
type it. The code is at https://github.com/cobaltpkmn/SHOBS
Pokémon sprites belong to The Pokémon Company. Full credits are in the Credits tab.
