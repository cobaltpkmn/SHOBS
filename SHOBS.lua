-- SHOBS, panneau de shasse pour OBS : lance le détecteur avec OBS et ajoute les raccourcis clavier.
local obs = obslua
local ffi_ok, ffi = pcall(require, "ffi")
local windows = package.config:sub(1, 1) == "\\"
local dir = script_path()
local keys, seq = {}, 0
local commands = obs.os_get_config_path_ptr("SHOBS/commandes") or (dir .. "donnees/commandes")
local FR = (obs.os_quick_read_utf8_file(obs.os_get_config_path_ptr("SHOBS/langue.txt") or "") or ""):match("^fr") ~= nil
local function T(fr, en) return FR and fr or en end
local EXE = windows and "SHOBS.exe" or "shobs"

local function send(text)
  seq = seq + 1
  local folder = commands
  obs.os_mkdirs(folder)
  local f = string.format("%s/%d-%d-%06d.cmd", folder, os.time(), math.floor(os.clock() * 1000) % 100000, seq)
  local body = text .. ";"
  obs.os_quick_write_utf8_file(f, body, #body, false)
end

-- Mise à jour : un fichier « SHOBS-maj.exe » déposé ici remplace SHOBS.exe au démarrage d'OBS.
local function update()
  local new = dir .. "SHOBS-maj.exe"
  if windows and obs.os_file_exists(new) then
    -- l'ancienne version est gardée : pour y revenir, renomme SHOBS-ancien.exe en SHOBS-maj.exe
    local prev = dir .. "SHOBS-ancien.exe"
    obs.os_unlink(prev)
    obs.os_rename(dir .. EXE, prev)
    if not obs.os_file_exists(dir .. EXE) then obs.os_rename(new, dir .. EXE) end
    if not obs.os_file_exists(dir .. EXE) then obs.os_rename(prev, dir .. EXE) end
  end
  -- ancien nom du programme (avant SHOBS)
  if windows and obs.os_file_exists(dir .. EXE) and obs.os_file_exists(dir .. "Shasse.exe") then
    obs.os_unlink(dir .. "Shasse.exe")
  end
end

local function launch()
  update()
  if not windows then
    os.execute('"' .. dir .. EXE .. '" --obs >/dev/null 2>&1 &')
    return
  end
  if not ffi_ok then
    obs.script_log(obs.LOG_WARNING, T("Lancement automatique impossible : ouvre SHOBS.exe à la main.", "Could not start automatically: open SHOBS.exe yourself."))
    return
  end
  pcall(ffi.cdef, [[
    int MultiByteToWideChar(unsigned int, unsigned long, const char*, int, wchar_t*, int);
    void* ShellExecuteW(void*, const wchar_t*, const wchar_t*, const wchar_t*, const wchar_t*, int);
  ]])
  local function wide(s)
    local n = ffi.C.MultiByteToWideChar(65001, 0, s, -1, nil, 0)
    local b = ffi.new("wchar_t[?]", n)
    ffi.C.MultiByteToWideChar(65001, 0, s, -1, b, n)
    return b
  end
  local folder = dir:gsub("/", "\\")
  local r = ffi.load("shell32").ShellExecuteW(nil, wide("open"), wide(folder .. EXE), wide("--obs"), wide(folder), 0)
  if tonumber(ffi.cast("intptr_t", r)) <= 32 then
    obs.script_log(obs.LOG_WARNING, T("SHOBS.exe n'a pas pu démarrer. L'antivirus l'a peut-être bloqué.", "SHOBS.exe could not start. Your antivirus may have blocked it."))
  end
end

local function panel_url()
  local p = dir:gsub("\\", "/") .. "panneau.html"
  p = p:gsub("[^%w%-%._~/:]", function(c) return string.format("%%%02X", c:byte()) end)
  return "file:///" .. p:gsub("^/", "")
end

-- Les Pokémon et décors passent en mise à l'échelle « Point » à leur création.
-- Chaque élément est marqué : si tu choisis ensuite un autre filtre, il est respecté.
local function set_point(item)
  if obs.obs_sceneitem_is_group(item) then
    local sub = obs.obs_sceneitem_group_enum_items(item)
    if sub then
      for _, i in ipairs(sub) do set_point(i) end
      obs.sceneitem_list_release(sub)
    end
    return
  end
  local src = obs.obs_sceneitem_get_source(item)
  if src == nil or (obs.obs_source_get_unversioned_id(src) ~= "browser_source" and obs.obs_source_get_unversioned_id(src) ~= "image_source") then return end
  local cfg = obs.obs_source_get_settings(src)
  local pixel = obs.obs_data_get_string(cfg, "shasse_type") == "pixel"
  obs.obs_data_release(cfg)
  if not pixel then return end
  local mark = obs.obs_sceneitem_get_private_settings(item)
  if not obs.obs_data_get_bool(mark, "shasse_point") then
    obs.obs_sceneitem_set_scale_filter(item, obs.OBS_SCALE_POINT)
    obs.obs_data_set_bool(mark, "shasse_point", true)
  end
  obs.obs_data_release(mark)
end

local function point_all()
  local scenes = obs.obs_frontend_get_scenes()
  if not scenes then return end
  for _, s in ipairs(scenes) do
    local items = obs.obs_scene_enum_items(obs.obs_scene_from_source(s))
    if items then
      for _, i in ipairs(items) do set_point(i) end
      obs.sceneitem_list_release(items)
    end
  end
  obs.source_list_release(scenes)
end

-- OBS met en pause une capture de fenêtre masquée. Les consoles des shasses lancées sont gardées actives,
-- pour que leurs rencontres soient comptées même quand une autre scène est affichée.
local held = {} -- nom -> référence faible : la source peut être renommée ou supprimée entre-temps
local function let_go(name)
  local s = obs.obs_weak_source_get_source(held[name])
  if s ~= nil then
    obs.obs_source_dec_showing(s)
    obs.obs_source_release(s)
  end
  obs.obs_weak_source_release(held[name])
  held[name] = nil
end

local function release_all()
  local names = {}
  for name, _ in pairs(held) do names[#names + 1] = name end
  for _, name in ipairs(names) do let_go(name) end
end

local function keep_awake()
  local want, old = {}, {}
  local text = obs.os_quick_read_utf8_file(obs.os_get_config_path_ptr("SHOBS/veille.txt")) or ""
  for name in text:gmatch("[^\r\n]+") do want[name] = true end
  for name, _ in pairs(held) do if not want[name] then old[#old + 1] = name end end
  for name, _ in pairs(want) do
    if not held[name] then
      local s = obs.obs_get_source_by_name(name)
      if s ~= nil then
        obs.obs_source_inc_showing(s)
        held[name] = obs.obs_source_get_weak_source(s)
        obs.obs_source_release(s)
      end
    end
  end
  for _, name in ipairs(old) do let_go(name) end
end

-- Retire une console supprimée de toutes les scènes, groupes compris (le serveur WebSocket ne sait pas le faire).
local function remove_source()
  local name = (obs.os_quick_read_utf8_file(obs.os_get_config_path_ptr("SHOBS/retirer.txt")) or ""):match("^[^\r\n]+")
  if not name then return end
  local function clean(items)
    for _, i in ipairs(items or {}) do
      if obs.obs_sceneitem_is_group(i) then
        local sub = obs.obs_sceneitem_group_enum_items(i)
        clean(sub)
        if sub then obs.sceneitem_list_release(sub) end
      elseif obs.obs_source_get_name(obs.obs_sceneitem_get_source(i)) == name then
        obs.obs_sceneitem_remove(i)
      end
    end
  end
  local scenes = obs.obs_frontend_get_scenes()
  for _, s in ipairs(scenes or {}) do
    local items = obs.obs_scene_enum_items(obs.obs_scene_from_source(s))
    clean(items)
    if items then obs.sceneitem_list_release(items) end
  end
  if scenes then obs.source_list_release(scenes) end
end

local actions = {
  { "retirer", T("SHOBS : (interne) retirer une console supprimée", "SHOBS: (internal) remove a deleted console"), remove_source },
  { "veille", T("SHOBS : (interne) garder les consoles actives", "SHOBS: (internal) keep consoles active"), keep_awake },
  { "point", T("SHOBS : Pokémon et décors en échelle Point", "SHOBS: Point scaling for Pokémon and bases"), point_all },
  { "resume", T("SHOBS : reprendre la dernière session", "SHOBS: resume last session") },
  { "stopall", T("SHOBS : tout arrêter", "SHOBS: stop everything") },
  { "allplus", T("SHOBS : +1 sur les shasses actives", "SHOBS: +1 on active hunts") },
  { "allminus", T("SHOBS : -1 sur les shasses actives", "SHOBS: -1 on active hunts") },
}
actions[#actions + 1] = { "retour", T("SHOBS - shiny : revenir à la scène d'avant", "SHOBS - shiny: back to previous scene") }
for i = 1, 4 do
  actions[#actions + 1] = { "vedette " .. i, T("SHOBS - shiny sur la console ", "SHOBS - shiny on console ") .. i }
end
for i = 1, 6 do
  actions[#actions + 1] = { "toggle " .. i, T("SHOBS - shasse ", "SHOBS - hunt ") .. i .. T(" : démarrer / arrêter", ": start / stop") }
  actions[#actions + 1] = { "plus " .. i, T("SHOBS - shasse ", "SHOBS - hunt ") .. i .. " : +1" }
  actions[#actions + 1] = { "minus " .. i, T("SHOBS - shasse ", "SHOBS - hunt ") .. i .. " : -1" }
end

function script_description()
  return T("<h3>SHOBS</h3>Lance le détecteur avec OBS.<br>Les raccourcis se règlent dans Paramètres &gt; Raccourcis clavier (cherche « SHOBS »).",
    "<h3>SHOBS</h3>Starts the detector with OBS.<br>Set the hotkeys in Settings &gt; Hotkeys (search for SHOBS).")
end

function script_properties()
  local p = obs.obs_properties_create()
  obs.obs_properties_add_text(p, "url", T("Adresse du panneau", "Panel address"), obs.OBS_TEXT_DEFAULT)
  return p
end

function script_defaults(s) obs.obs_data_set_default_string(s, "url", panel_url()) end

function script_load(settings)
  obs.obs_data_set_string(settings, "url", panel_url())
  for _, a in ipairs(actions) do
    local key = "shasse_" .. a[1]:gsub(" ", "_")
    local id = obs.obs_hotkey_register_frontend(key, a[2], function(pressed)
      if pressed then
        if a[3] then a[3]() else send(a[1]) end
      end
    end)
    local saved = obs.obs_data_get_array(settings, key)
    obs.obs_hotkey_load(id, saved)
    obs.obs_data_array_release(saved)
    keys[key] = id
  end
  launch()
end

function script_save(settings)
  for key, id in pairs(keys) do
    local arr = obs.obs_hotkey_save(id)
    obs.obs_data_set_array(settings, key, arr)
    obs.obs_data_array_release(arr)
  end
end

function script_unload()
  release_all()
  send("quit")
end
