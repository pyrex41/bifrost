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

(define bf.skill-selection
  All [] -> All
  All [X | Xs] -> (bf.skill-validate All [X | Xs] [X | Xs]))

(define bf.skill-validate
  _ [] Original -> Original
  All [X | Xs] Original -> (bf.skill-validate All Xs Original) where (element? X All)
  _ [X | _] _ -> [unknown X])

(define bf.skill-path
  "claude" _ -> ".claude/skills"
  "codex" _ -> ".agents/skills"
  "pi" true -> ".pi/skills"
  "pi" false -> ".pi/agent/skills"
  "opencode" true -> ".opencode/skills"
  "opencode" false -> ".config/opencode/skills"
  _ _ -> "")

(define bf.skill-targets
  [] _ -> []
  [T | Ts] Project -> [[T (bf.skill-path T Project)] | (bf.skill-targets Ts Project)])

(define bf.skill-plan
  "" _ _ -> missing
  "raw" _ "" -> missing-dir
  "raw" _ Dir -> [["raw" Dir]]
  _ _ Dir -> unexpected-dir where (not (= Dir ""))
  "all" P _ -> (bf.skill-targets ["claude" "codex" "pi" "opencode"] P)
  T P _ -> unknown where (= "" (bf.skill-path T P))
  T P _ -> (bf.skill-targets [T] P))

\\ Preserve the requested order across mixed names, repeats and "all".
(define bf.port-selection
  [] _ Acc -> (reverse Acc)
  ["all" | Xs] Known Acc -> (bf.port-selection Xs Known (bf.include-ports Known Acc))
  [X | Xs] Known Acc -> (bf.port-selection Xs Known Acc) where (element? X Acc)
  [X | Xs] Known Acc -> (bf.port-selection Xs Known [X | Acc]) where (element? X Known)
  [X | _] _ _ -> [unknown X])

(define bf.include-ports
  [] Acc -> Acc
  [Name | Xs] Acc -> (bf.include-ports Xs (if (element? Name Acc) Acc [Name | Acc])))

(define bf.prefer
  "" "" Default -> Default
  "" Env _ -> Env
  Flag _ _ -> Flag)

(define bf.commit-id
  "" N -> (= N 40)
  _ 40 -> false
  S N -> (bf.commit-id (tlstr S) (+ N 1))
    where (element? (string->n S) [48 49 50 51 52 53 54 55 56 57 65 66 67 68 69 70 97 98 99 100 101 102])
  _ _ -> false)

\\ Replace {out} in one argument without splitting its value or re-reading
\\ any braces in the substituted path.
(define bf.recipe-arg
  S Out "" Acc -> (bf.recipe-arg S Out "{out}" (cn Acc Out))
  "" _ Pattern Acc -> (cn Acc (bf.consumed "{out}" Pattern))
  S Out Pattern Acc -> (bf.recipe-arg (tlstr S) Out (tlstr Pattern) Acc)
    where (= (pos S 0) (pos Pattern 0))
  S Out "{out}" Acc -> (bf.recipe-arg (tlstr S) Out "{out}" (cn Acc (pos S 0)))
  S Out Pattern Acc -> (bf.recipe-arg S Out "{out}" (cn Acc (bf.consumed "{out}" Pattern))))

(define bf.consumed
  S S -> ""
  S Tail -> (cn (pos S 0) (bf.consumed (tlstr S) Tail)))

(define bf.recipe-args
  [] _ -> []
  [X | Xs] Out -> [(bf.recipe-arg X Out "{out}" "") | (bf.recipe-args Xs Out)])

(define bf.recipe
  _ _ [] -> []
  Dir Out [Step | Steps] -> [[Dir (bf.recipe-args Step Out) []] | (bf.recipe Dir Out Steps)])

\\ Each step is [cwd argv guard]. A successful guard skips its fetch.
(define bf.checkout
  _ _ "" _ -> []
  Dir Remote Ref Existing ->
    (let Prefix ["git" "-C" Dir]
         Tags (if Existing [["" (append Prefix ["fetch" "--tags" "--quiet" "origin"]) []]] [])
         Probe (append Prefix ["cat-file" "-e" (cn Ref "^{commit}")])
         Fetch (if (and (bf.commit-id Ref 0) (not (= Remote "")))
                   [["" (append Prefix ["fetch" "--quiet" Remote Ref]) Probe]] [])
         (append Tags (append Fetch [["" (append Prefix ["checkout" Ref]) []]]))))

(define bf.git-plan
  Dir Remote Ref Existing Out Steps ->
    (let Clone (if Existing [] [["" ["git" "clone" "--" Remote Dir] []]])
         (append Clone (append (bf.checkout Dir Remote Ref Existing) (bf.recipe Dir Out Steps)))))

(define bf.registry-platform
  "windows" -> "win32"
  "darwin" -> "darwin"
  _ -> "linux")

(define bf.default-launchers
  [] Tail -> Tail
  ["" | Xs] Tail -> (bf.default-launchers Xs Tail)
  [Path | Xs] Tail -> ["registry" Path | (bf.default-launchers Xs Tail)])

(define bf.launcher-plan
  Name Override Defaults ->
    (let Last (if (= Name "shen-lua") ["probe" "shen"] [])
         Paths (bf.default-launchers Defaults Last)
         (if (= Override "") Paths ["caller" Override | Paths])))

(define bf.missing-launcher
  "" -> (bf.missing-launcher "?")
  Env -> (bf.concat ["launcher not found (set $" Env " or build it)"]))

\\ Both launchers use the same case-sensitive Markdown suffix and preserve
\\ the source walk order. A raw installation never copies non-Markdown files.
(define bf.skill-files
  false Files -> Files
  true [] -> []
  true [F | Fs] -> [F | (bf.skill-files true Fs)] where (bf.markdown-name F)
  true [_ | Fs] -> (bf.skill-files true Fs))

(define bf.markdown-name
  ".md" -> true
  "" -> false
  Name -> (bf.markdown-name (tlstr Name)))

(define bf.skill-action
  true false _ -> refuse
  _ _ true -> preview
  true true false -> replace
  false _ false -> create)

\\ IO receives one operation on a private staging directory. An empty
\\ string means success. If restoration fails, leave the backup intact.
(define bf.publish-skill
  replace IO -> (bf.skill-steps [copy backup place] IO false)
  create IO -> (bf.skill-steps [copy place] IO false))

(define bf.skill-steps
  [] IO _ -> (IO discard)
  [Step | Rest] IO Saved ->
    (let Problem (IO Step)
         (if (= Problem "")
             (bf.skill-steps Rest IO (= Step backup))
             (bf.skill-recover Problem IO Saved))))

(define bf.skill-recover
  Problem IO false ->
    (let Cleanup (IO discard)
         (if (= Cleanup "") Problem (cn Problem (cn "; cleanup failed: " Cleanup))))
  Problem IO true ->
    (let Error (IO restore)
         (if (= Error "") (bf.skill-recover Problem IO false)
             (cn Problem (cn "; restore failed: " Error)))))

\\ The compatibility launcher historically verifies pinned kernels, Lua
\\ and Git builds after installation. The image checks every new launcher.
(define bf.check-install
  "" _ _ _ -> false
  (@s "bounded-" _) _ _ _ -> false
  _ _ _ true -> true
  _ "shen-lua" _ _ -> true
  _ _ "git-build" _ -> true
  _ _ _ _ -> false)

\\ A decision is [exit-code stdout stderr]. Only -1 continues to a backend.
(define bf.begin-install
  Name _ _ false Bin true ->
    [0 (bf.concat [Name " is already installed (" Bin "). Use --force to reinstall."]) ""]
    where (not (= Bin ""))
  Name Kernel Status Force Bin _ ->
    (let Warning (if (or Force (= Bin "")) ""
                    (bf.concat ["bifrost: existing " Name " launcher at " Bin " is not kernel " Kernel
                                "; installing one"]))
         (if (and (not Force) (= Status "experimental"))
             [2 "" (bf.concat [Warning (if (= Warning "") "" (n->string 10)) "bifrost: " Name " is experimental and may not boot. Re-run with --force to try anyway."])]
             [-1 "" Warning])))

(define bf.install-env
  "" -> "BIFROST_?"
  Name -> Name)

(define bf.finish-install
  Name _ _ false _ _ -> [1 "" (bf.concat ["bifrost: install of " Name " failed."])]
  Name Env _ _ "" _ ->
    [1 "" (bf.concat ["bifrost: " Name " installed but launcher still not found; set $"
                      (bf.install-env Env) " to its path."])]
  Name Env Kernel _ Bin false ->
    [1 "" (bf.concat ["bifrost: " Name " installed at " Bin " but does not report kernel " Kernel
                      "; set $" Env " to the current launcher."])]
  Name _ _ _ Bin true -> [0 (bf.concat ["installed " Name " -> " Bin]) ""])

\\ A failed guard permits the step. A failed command ends the recipe.
(define bf.run-recipe
  [] _ -> true
  [[Dir Args Guard] | Rest] IO ->
    (if (and (cons? Guard) (IO [guard "" Guard]))
        (bf.run-recipe Rest IO)
        (if (and (cons? Args) (IO [run Dir Args]))
            (bf.run-recipe Rest IO) false)))

\\ A lookup returns the quoted name of a missing executable, or "".
\\ The override may require a completely different set of tools.
(define bf.missing-tool
  [] _ -> ""
  [Tool | Rest] Lookup ->
    (let Missing (Lookup Tool)
         (if (= Missing "") (bf.missing-tool Rest Lookup) Missing)))

(define bf.check-backend
  Name Env ["" _ _] _ _ ->
    [2 "" (bf.concat ["bifrost: no install method known for " Name
                      ". Build it manually and point $" (bf.install-env Env) " at the launcher."])]
  Name _ [Method Needs Args] Quoted Lookup ->
    (let Missing (bf.missing-tool Needs Lookup)
         Start (bf.concat ["installing " Name " via " Method " ..."])
         (cond ((not (= Missing ""))
                 [2 "" (bf.concat ["bifrost: " Name " needs " Missing " on PATH to install via " Method
                                    ". Install " Missing " first."])])
               ((or (= Method "git-build") (cons? Args)) [-1 Start ""])
               (true [2 Start (cn "bifrost: unknown install method " Quoted)]))))

(define bf.git-problem
  Name _ "" _ _ _ ->
    (bf.concat ["bifrost: " Name " has no git-build recipe in adapters.json"])
  Name Key Dir "" _ false ->
    (bf.concat ["bifrost: " Name " not cloned at " Dir " and no git remote known (pass --git URL or set " Key "_GIT)"])
  _ _ _ (@s "-" _) _ _ -> "bifrost: invalid git ref or remote"
  _ _ _ _ (@s "-" _) _ -> "bifrost: invalid git ref or remote"
  _ _ _ _ _ _ -> "")

\\ Stop parsing at the first separator. Subsequent arguments belong to
\\ the command, including empty strings and any further separators.
(define bf.env-options
  ["--root" Root | Xs] _ Ps -> (bf.env-options Xs Root Ps)
  [(@s "--root=" Root) | Xs] _ Ps -> (bf.env-options Xs Root Ps)
  ["--" | Command] Root Ps -> [ready Root (reverse Ps) Command]
  [(@s "-" X) | _] _ _ -> [invalid (cn "-" X)]
  [P | Xs] Root Ps -> (bf.env-options Xs Root [P | Ps])
  [] Root Ps -> [ready Root (reverse Ps) []])

(define bf.env-command
  [] "" _ -> ["sh"]
  [] Shell Self -> (bf.env-command [Shell] "" Self)
  ["bifrost" | Args] _ Self -> [Self | Args] where (not (= Self ""))
  Cmd _ _ -> Cmd)

(define bf.env-input
  Dir -> (bf.concat ["path:" Dir "#toolchain"]))

(define bf.env-argv
  Directories Cmd Shell Self ->
    ["nix" "shell" | (append (map (fn bf.env-input) Directories)
                             ["--command" | (bf.env-command Cmd Shell Self)])])
