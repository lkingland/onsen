-- A stand-in for Hyprland's Lua host: it runs a composed hyprland.lua and
-- prints every call the config makes, in order, one per line: the name and
-- the arguments.
--   HOME=<scratch home> OMARCHY_PATH=<composed tree> lua hl.lua <hyprland.lua>
--
-- Hyprland's require reports a module that fails to load among its config
-- errors and carries on, so the stand-in's does too, as an "error" line.

-- What hl.config has set so far, by dotted key, for hl.get_config.
local set = {}
local function remember(prefix, values)
  for key, value in pairs(values) do
    if type(value) == "table" then
      remember(prefix .. key .. ".", value)
    else
      set[prefix .. key] = value
    end
  end
end

local function text(value)
  local kind = type(value)
  if kind == "function" then
    return "function"
  elseif kind ~= "table" then
    return kind == "string" and string.format("%q", value) or tostring(value)
  elseif getmetatable(value) and getmetatable(value).call then
    return getmetatable(value).call
  end
  local keys, parts = {}, {}
  for key in pairs(value) do
    keys[#keys + 1] = key
  end
  table.sort(keys, function(a, b)
    return tostring(a) < tostring(b)
  end)
  for _, key in ipairs(keys) do
    parts[#parts + 1] = tostring(key) .. "=" .. text(value[key])
  end
  return "{" .. table.concat(parts, ", ") .. "}"
end

-- api is hl, or anything reached from it (hl.dsp.window) or returned by it.
local function api(name)
  return setmetatable({}, {
    call = name,
    __index = function(self, key)
      local value = api(name .. "." .. tostring(key))
      rawset(self, key, value)
      return value
    end,
    __call = function(_, ...)
      local args = table.pack(...)
      if name == "hl.get_config" then
        return set[args[1]]
      elseif name == "hl.config" then
        remember("", args[1])
      end
      for i = 1, args.n do
        args[i] = text(args[i])
      end
      local call = name .. "(" .. table.concat(args, ", ") .. ")"
      -- A dispatcher does nothing until a call is handed it.
      if name:match("^hl%.dsp%.") then
        return setmetatable({}, { call = call })
      end
      io.stdout:write((call:gsub("\n", "\\n")), "\n")
      if name:match("^hl%.get_.*s$") then
        return {}
      elseif not name:match("^hl%.get_") then
        return api(call)
      end
    end,
  })
end
hl = api("hl")

local load_module = require
function require(module)
  local ok, value = pcall(load_module, module)
  if ok then
    return value
  end
  io.stdout:write("error ", (tostring(value):gsub("\n", " ")), "\n")
  return {}
end

-- What the config prints is not a call.
function print() end

dofile(arg[1])
