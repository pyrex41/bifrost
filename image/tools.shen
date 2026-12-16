\\ Child tools run with argv vectors, in the caller's directory unless
\\ a build recipe has selected its own checkout.
(define bf.foreground
  [Bin | Args] -> (bf.wait (bf.unwrap (process.spawn Bin Args [[cwd (value *bf-caller*)]])) []))

(define bf.env-options
  ["--root" Root | Xs] _ Ps -> (bf.env-options Xs Root Ps)
  [(@s "--root=" Root) | Xs] _ Ps -> (bf.env-options Xs Root Ps)
  ["--" | Command] Root Ps -> (bf.env-run Root (reverse Ps) Command)
  [(@s "-" X) | _] _ _ -> (bf.usage (cn "env: invalid flag -" X))
  [P | Xs] Root Ps -> (bf.env-options Xs Root [P | Ps])
  [] Root Ps -> (bf.env-run Root (reverse Ps) []))

(define bf.env-run
  _ [] _ -> (bf.usage "env: need at least one port")
  Root Requested Cmd ->
    (let Base (bf.registry-base)
         Abs (bf.clean-path (bf.resolve (value *bf-caller*) Root (fs.parent Base)))
         Names (bf.adapter-names)
         Selected (bf.env-selection (bf.port-selection Requested Names []))
         Inputs (map (bf.toolchain Abs) Selected)
         Args (append Inputs ["--command" | (bf.env-command Cmd)])
         (bf.foreground ["nix" "shell" | Args])))

(define bf.env-selection
  [unknown X] -> (bf.usage (cn "env: unknown port " X))
  Names -> Names)

(define bf.env-command
  [] -> [(bf.environment "SHELL" "sh")]
  ["bifrost" | Args] -> [(value *bf-self*) | Args]
  Cmd -> Cmd)

(define bf.toolchain
  Root Port -> (let Dir (fs.join Root Port)
                   (if (bf.unwrap (fs.exists? (fs.join Dir "flake.nix")))
                       (bf.concat ["path:" Dir "#toolchain"])
                       (bf.usage (cn "env: no port flake at " Dir)))))

(define bf.build-options
  ["--target" T | Xs] _ Mode Args -> (bf.build-options Xs T Mode Args)
  [(@s "--target=" T) | Xs] _ Mode Args -> (bf.build-options Xs T Mode Args)
  ["--run" | Xs] T _ Args -> (bf.build-options Xs T "run" Args)
  [(@s "-" X) | _] _ _ _ -> (bf.usage (cn "build: invalid flag -" X))
  [X | Xs] T Mode Args -> (bf.build-options Xs T Mode [X | Args])
  [] T Mode [Out File] -> (bf.foreground [(bf.shaker) Mode File Out "--target" T]) where (not (= T ""))
  _ _ _ _ -> (bf.usage "build FILE OUTDIR --target T [--run]"))

(define bf.shaker
  -> (let Caller (value *bf-caller*)
          Root (bf.resolve Caller (bf.environment "BIFROST_YGGDRASIL_DIR" "../yggdrasil") "")
          Paths (append (fs.getenv "BIFROST_YGGDRASIL_BIN") (fs.getenv "YGGDRASIL_BIN"))
          Ygg (bf.find-path Caller (append Paths [(fs.join Root ".bin/yggdrasil") (fs.join Root "yggdrasil")]))
          (if (= Ygg "") "yggdrasil" Ygg)))

(define bf.port-options
  [(@s "--method=" M) | Xs] _ G R F N -> (bf.port-options Xs M G R F N)
  [(@s "--git=" G) | Xs] M _ R F N -> (bf.port-options Xs M G R F N)
  [(@s "--ref=" R) | Xs] M G _ F N -> (bf.port-options Xs M G R F N)
  ["--method" M | Xs] _ G R F N -> (bf.port-options Xs M G R F N)
  ["--git" G | Xs] M _ R F N -> (bf.port-options Xs M G R F N)
  ["--ref" R | Xs] M G _ F N -> (bf.port-options Xs M G R F N)
  ["--force" | Xs] M G R _ N -> (bf.port-options Xs M G R true N)
  [(@s "-" X) | _] _ _ _ _ _ -> (bf.usage (cn "install: invalid option -" X))
  [Name | Xs] M G R F "" -> (bf.port-options Xs M G R F Name)
  [] M G R F Name -> (bf.install-port Name M G R F) where (not (= Name ""))
  _ _ _ _ _ _ -> (bf.usage "install: need an impl name"))

(define bf.install-port
  Name Method Git Ref Force ->
    (let Base (bf.registry-base)
         Config (bf.get (value *bf-adapters*) Name [])
         Valid (if (= Config []) (bf.usage (cn "install: unknown impl " Name)) true)
         Supported (if (= "" (bf.get Config "unavailable" "")) true (bf.usage "install: unsupported kernel"))
         Bin (hd (tl (bf.discover Base Name)))
         Note (pr "bifrost: note: mutable install backends are a fallback; prefer `bifrost env PORT -- COMMAND`c#10;" (sterror))
         (cond ((and (not Force) (bf.current Config Bin))
                (output "~A is already installed (~A). Use --force to reinstall.~%" Name Bin))
               ((and (not Force) (= "experimental" (bf.get Config "status" "")))
                (bf.usage (cn "install: experimental port needs --force: " Name)))
               (true (bf.install-via Base Name Config Method Git Ref)))))

(define bf.current
  _ "" -> false
  Config Bin -> (bf.kernel-probe (bf.get Config "kernel" "") Config Bin))

(define bf.kernel-probe
  "" _ _ -> true
  (@s "bounded-" _) _ _ -> true
  K Config Bin ->
    (let T (bf.get Config "eval" ["{bin}" "-e" "{expr}"])
         Cmd (bf.front-command Config Bin T [object ["expr" "(version)"]])
         R (process.run (hd Cmd) (tl Cmd) (buffer.new 0)
             [[cwd (value *bf-caller*)] [timeout 180000] [stdout-limit 65536] [stderr-limit 65536]])
         (trap-error (bf.matches-version K (buffer.string (process.output-bytes (bf.success R))))
            (/. E false))))

(define bf.matches-version
  Kernel Text -> (let Lines (bf.normalize (bf.lines (explode Text) []))
                      (and (cons? Lines) (element? (bf.trim (bf.last Lines)) [Kernel (bf.quoted Kernel)]))))

(define bf.install-via
  Base Name Config Method Git Ref ->
    (let Spec (bf.get Config "install" [])
         Settings [(bf.get Spec "method" "") (bf.get Spec "needs" []) (bf.get Spec "package" "")
                   (bf.get Spec "lua_version" "") (bf.get Spec "version" "")]
         Plan (bf.install-plan Name Method Settings)
         Steps (bf.steps Config Git Ref Spec Plan)
         Needed (map (fn bf.need-tool) (hd (tl Plan)))
         Start (output "installing ~A via ~A ...~%" Name (hd Plan))
         Built (map (fn bf.step) Steps)
         Bin (hd (tl (bf.discover Base Name)))
         (if (bf.current Config Bin) (output "installed ~A -> ~A~%" Name Bin)
             (error "installation did not produce a matching ~A launcher" Name))))

(define bf.steps
  Config Git Ref Spec ["git-build" _ _] ->
    (let Build (bf.get Config "build" [])
         Key (bf.get Config "env" "")
         Remote (bf.prefer Git (bf.environment (cn Key "_GIT") "") (bf.get Spec "git" ""))
         Pin (bf.prefer Ref (bf.environment (cn Key "_REF") "") (bf.get Spec "ref" ""))
         Dir (bf.get Build "cwd" "")
         Commands (bf.get Build "steps" [(bf.get Build "argv" [])])
         Valid (if (or (= Dir "") (or (= Commands []) (= Commands [[]])))
                   (bf.usage "install: missing build recipe") true)
         Existing (bf.unwrap (fs.exists? (fs.join (bf.resolve (value *bf-caller*) Dir "") ".git")))
         (if (or (and (not Existing) (= Remote "")) (or (bf.leading-dash Remote) (bf.leading-dash Pin)))
             (bf.usage "install: invalid git remote or ref")
             (bf.git-plan Dir Remote Pin Existing (bf.get Build "out" "") Commands)))
  _ _ _ _ [_ _ []] -> (bf.usage "install: missing or unknown method")
  _ _ _ _ [_ _ Args] -> [["" Args []]])

(define bf.leading-dash
  (@s "-" _) -> true
  _ -> false)

(define bf.need-tool
  Name -> (if (bf.guard ["sh" "-c" "command -v c#34;$1c#34;" "sh" Name])
              true (bf.usage (cn "install: missing tool " Name))))

(define bf.guard
  [] -> false
  [Bin | Args] -> (trap-error
    (do (bf.success (process.run Bin Args (buffer.new 0)
         [[cwd (value *bf-caller*)] [timeout 30000] [stdout-limit 65536] [stderr-limit 65536]])) true)
      (/. E false)))

(define bf.step
  [_ _ Guard] -> done where (bf.guard Guard)
  [Cwd [Bin | Args] _] ->
    (let Caller (value *bf-caller*)
         Dir (bf.resolve Caller Cwd Caller)
         Shown (pr (make-string "  $ ~A~%" (bf.separate " " [Bin | Args])) (sterror))
         Child (bf.unwrap (process.spawn Bin Args [[cwd Dir] [stdin null]]))
         (bf.wait Child [])))
