\\ Child tools run with argv vectors, in the caller's directory unless
\\ a build recipe has selected its own checkout.
(define bf.foreground
  [Bin | Args] -> (bf.wait (bf.unwrap (process.spawn Bin Args [[cwd (value *bf-caller*)]])) []))

(define bf.env-run
  [invalid Flag] -> (bf.usage (cn "env: invalid flag " Flag))
  [ready _ [] _] -> (bf.usage "env: need at least one port")
  [ready Root Requested Cmd] ->
    (let Base (bf.registry-base)
         Abs (bf.clean-path (bf.resolve (value *bf-caller*) Root (fs.parent Base)))
         Names (bf.adapter-names)
         Selected (bf.env-selection (bf.port-selection Requested Names []))
         Inputs (map (bf.toolchain Abs) Selected)
         Args (bf.env-argv Inputs Cmd (bf.environment "SHELL" "") (value *bf-self*))
         (bf.foreground Args)))

(define bf.env-selection
  [unknown X] -> (bf.usage (cn "env: unknown port " X))
  Names -> Names)

(define bf.toolchain
  Root Port -> (let Dir (fs.join Root Port)
                   (if (bf.unwrap (fs.exists? (fs.join Dir "flake.nix")))
                       Dir
                       (bf.usage (cn "env: no port flake at " Dir)))))

(define bf.shaker
  -> (let Caller (value *bf-caller*)
          Root (bf.resolve Caller (bf.environment "BIFROST_YGGDRASIL_DIR" "../yggdrasil") "")
          Paths (append (fs.getenv "BIFROST_YGGDRASIL_BIN") (fs.getenv "YGGDRASIL_BIN"))
          Ygg (bf.find-path Caller (append Paths [(fs.join Root ".bin/yggdrasil") (fs.join Root "yggdrasil")]))
          (if (= Ygg "") "yggdrasil" Ygg)))

(define bf.install-port
  Name Method Git Ref Force ->
    (let Base (bf.registry-base)
         Config (bf.get (value *bf-adapters*) Name [])
         Valid (if (= Config []) (bf.usage (cn "install: unknown impl " Name)) true)
         Supported (if (= "" (bf.get Config "unavailable" "")) true (bf.usage "install: unsupported kernel"))
         Bin (hd (tl (bf.discover Base Name)))
         Note (pr "bifrost: note: mutable install backends are a fallback; prefer `bifrost env PORT -- COMMAND`c#10;" (sterror))
         Decision (bf.begin-install Name (bf.get Config "kernel" "") (bf.get Config "status" "")
                                    Force Bin (and (not Force) (bf.current Config Bin)))
         (if (= (bf.install-message Decision) -1)
             (bf.install-via Base Name Config Method Git Ref) done)))

(define bf.install-message
  [Code Out Err] ->
    (let Warning (if (= Err "") done (pr (cn Err (n->string 10)) (sterror)))
         Notice (if (= Out "") done (output "~A~%" Out))
         (if (> Code 0) (bf.stop Code) Code)))

(define bf.current
  _ "" -> false
  Config Bin -> (bf.kernel-probe (bf.get Config "kernel" "") Config Bin))

(define bf.kernel-probe
  K _ _ -> true where (not (bf.check-install K "" "" true))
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
         Start (bf.install-message (bf.check-backend Name (bf.get Config "env" "") Plan
                                                     (json.stringify (hd Plan) []) (fn bf.need-tool)))
         Steps (bf.steps Name Config Git Ref Spec Plan)
         Built (bf.run-recipe Steps (fn bf.step))
         Bin (if Built (hd (tl (bf.discover Base Name))) "")
         (bf.install-message (bf.finish-install Name (bf.get Config "env" "") (bf.get Config "kernel" "")
                                               Built Bin (bf.current Config Bin)))))

(define bf.steps
  Name Config Git Ref Spec ["git-build" _ _] ->
    (let Build (bf.get Config "build" [])
         Key (bf.get Config "env" "")
         Remote (bf.prefer Git (bf.environment (cn Key "_GIT") "") (bf.get Spec "git" ""))
         Pin (bf.prefer Ref (bf.environment (cn Key "_REF") "") (bf.get Spec "ref" ""))
         Dir (bf.get Build "cwd" "")
         Commands (bf.get Build "steps" [(bf.get Build "argv" [])])
         Valid (if (or (= Dir "") (or (= Commands []) (= Commands [[]])))
                   (bf.usage "install: missing build recipe") true)
         Existing (bf.unwrap (fs.exists? (fs.join (bf.resolve (value *bf-caller*) Dir "") ".git")))
         Problem (bf.git-problem Name Key Dir Remote Pin Existing)
         (if (= Problem "") (bf.git-plan Dir Remote Pin Existing (bf.get Build "out" "") Commands)
             (bf.install-message [2 "" Problem])))
  _ _ _ _ _ [_ _ Args] -> [["" Args []]])

(define bf.need-tool
  Name -> (if (bf.guard ["sh" "-c" "command -v c#34;$1c#34;" "sh" Name])
              "" (json.stringify Name [])))

(define bf.guard
  [] -> false
  [Bin | Args] -> (trap-error
    (do (bf.success (process.run Bin Args (buffer.new 0)
         [[cwd (value *bf-caller*)] [timeout 30000] [stdout-limit 65536] [stderr-limit 65536]])) true)
      (/. E false)))

(define bf.step
  [guard _ Args] -> (bf.guard Args)
  [run Cwd [Bin | Args]] ->
    (let Caller (value *bf-caller*)
         Dir (bf.resolve Caller Cwd Caller)
         Shown (pr (make-string "  $ ~A~%" (bf.separate " " [Bin | Args])) (sterror))
         Child (bf.unwrap (process.spawn Bin Args [[cwd Dir] [stdin null]]))
         (do (bf.wait Child []) true)))
