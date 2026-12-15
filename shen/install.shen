\\ Adapter data stays as strings so arbitrary user names never become symbols.
(define bf.select-kernel
  _ _ "" -> keep
  "" _ _ -> keep
  Current _ Current -> keep
  Current _ Wanted -> keep where (= Current (cn "bounded-" (cn Wanted "-subset")))
  _ Keys Wanted -> (if (element? Wanted Keys) merge unsupported))

(define bf.active-impl
  Override _ _ _ -> [Override override] where (not (= Override ""))
  "" Project _ _ -> [Project project] where (not (= Project ""))
  "" "" Global _ -> [Global global] where (not (= Global ""))
  "" "" "" Names -> ["shen-cl" default] where (element? "shen-cl" Names)
  "" "" "" [Name | _] -> [Name default]
  _ _ _ _ -> ["" default])

(define bf.backend
  "brew" Package _ _ -> [["brew"] ["brew" "install" Package]]
  "npm" Package _ _ -> [["npm"] ["npm" "install" "-g" Package]]
  "luarocks" Package Lua Version ->
    (let Tail (if (= Version "") [] [Version])
         Args ["install" Package | Tail]
         Options (if (= Lua "") Args [(cn "--lua-version=" Lua) | Args])
         [["luarocks"] ["luarocks" | Options]])
  "git-build" _ _ _ -> [["git"] []]
  _ _ _ _ -> [[] []])

(define bf.install-plan
  Name Override [Default Needs Package Lua Version] ->
    (let Method (if (= Override "") Default Override)
         Plan (bf.backend Method (if (= Package "") Name Package) Lua Version)
         Tools (if (= Method Default) Needs (hd Plan))
         [Method Tools (hd (tl Plan))]))
