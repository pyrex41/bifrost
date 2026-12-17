(define bf.dispatch
  bench [_ | Args] W -> (bf.bench-options W (bf.image-flags "bench" Args))
  env [_ | Args] _ -> (bf.env-run (bf.env-options Args (bf.environment "BIFROST_PORTS_ROOT" "") []))
  skills ["skills" | Rest] W -> (bf.skills Rest W)
  Action [Verb | Args] _ -> (bf.dispatch-options Verb (bf.image-flags Verb Args))
    where (element? Action [launch install build use impls])
  matrix Args W -> (bf.options Args W ["shen-scheme" "shen-jit"] [] matrix false)
  _ [Verb | _] _ -> (bf.usage (cn "unsupported image command " Verb)))

(define bf.usage
  Text -> (do (pr (bf.concat ["bifrost " Text (n->string 10)]) (sterror)) (bf.stop 2)))

(define bf.unwrap
  (:result.ok Value) -> Value
  (:result.err E) -> (simple-error (io.error-message E)))

(define bf.project
  -> (fs.join (value *bf-caller*) ".bifrost-impl"))

(define bf.config-path
  Base [] -> (fs.join Base "impl")
  Base [Name | Tail] -> (bf.config-path (fs.join Base Name) Tail))

(define bf.global
  -> (let Parts (bf.config-parts (value *bf-platform*) (bf.config-environment))
          Root (bf.resolve (value *bf-caller*) (hd Parts) (value *bf-caller*))
          (bf.config-path Root (tl Parts))))

(define bf.pin
  Name Path ->
    (let Ports (bf.registered)
         Found (if (element? Name (map (fn hd) Ports)) true (bf.usage (cn "unknown impl " Name)))
         Ready (bf.unwrap (fs.mkdirs (fs.parent Path)))
         Saved (write-to-file Path (cn Name (n->string 10)))
         Printed (output "active impl set to ~A (~A)~%" Name Path)
         (if (= "" (bf.lookup Name Ports ""))
             (pr (bf.concat ["note: " Name " is not installed yet — `bifrost install " Name "`" (n->string 10)]) (sterror))
             done)))

(define bf.read-pin
  Path -> (trap-error (bf.trim (read-file-as-string Path)) (/. E "")))

(define bf.active
  Override Ports -> (bf.active-impl Override (bf.read-pin (bf.project)) (bf.read-pin (bf.global)) (map (fn hd) Ports)))

(define bf.source
  override -> "--impl"
  project -> ".bifrost-impl"
  global -> (bf.global)
  default -> "default")

(define bf.registered
  -> (let Base (bf.registry-base)
          Names (bf.adapter-names)
          (map (bf.discover Base) Names)))

(define bf.image-flags
  Verb Args -> (bf.require-flags (bf.parse-options (cn "bifrost " Verb) Args ["--"])))

(define bf.require-flags
  ["ok" Options Files] -> [Options Files]
  ["error" Message] -> (do (pr Message (sterror)) (bf.stop 2))
  ["quote" Before Value After] ->
    (do (pr (bf.concat [Before (json.stringify Value []) After]) (sterror)) (bf.stop 2)))

(define bf.enabled
  Key Options -> (= "true" (bf.option Key Options)))

(define bf.dispatch-options
  "use" [O [Name]] -> (bf.pin Name (if (bf.enabled "project" O) (bf.project) (bf.global)))
  "use" _ -> (bf.usage "use: need an impl name")
  "impls" [O []] -> (bf.impls (bf.enabled "versions" O))
  "impls" _ -> (bf.usage "impls: expected --versions")
  "install" [O [Name]] ->
    (bf.install-port Name (bf.option "method" O) (bf.option "git" O) (bf.option "ref" O)
                     (bf.enabled "force" O)) where (not (= Name ""))
  "install" _ -> (bf.usage "install: need an impl name")
  "build" [O [File Out]] ->
    (bf.foreground [(bf.shaker) (if (bf.enabled "run" O) "run" "build") File Out
                    "--target" (bf.option "target" O)]) where (not (= "" (bf.option "target" O)))
  "build" _ -> (bf.usage "build FILE OUTDIR --target T [--run]")
  V [O Files] -> (bf.launch V (bf.option "impl" O) (bf.option "expr" O) (bf.enabled "raw" O) Files))

(define bf.launch
  "run" _ _ _ [] -> (bf.usage "run: need a .shen file")
  "eval" _ "" _ _ -> (bf.usage "eval: need -e EXPR")
  Verb Override Expr Raw Files ->
    (let Ports (bf.registered)
         Choice (bf.active Override Ports)
         Name (hd Choice)
         Bin (bf.lookup Name Ports "")
         Config (bf.get (value *bf-adapters*) Name [])
         Mode (if (= Verb "run") "script" Verb)
         File (if (= Files []) "" (bf.resolve (value *bf-caller*) (hd Files) ""))
         Case [object ["expr" Expr] ["program" File]]
         Args (bf.get Config Mode [])
         (if (= Bin "") (bf.usage (cn Name " is not available"))
             (bf.invoke Verb Name (bf.source (hd (tl Choice))) Raw (bf.front-command Config Bin Args Case)))))

(define bf.front-command
  Config Bin Template Case ->
    (let Prefix (bf.get Config "launcher" [])
         File (if (= "" (bf.get Case "program" "")) "" (bf.program Case))
         Literal (if (= File "") "{literal}" (bf.quoted (bf.literal-body File)))
         Values [Bin (bf.get Case "expr" "") File Literal]
         (bf.expand-argv (bf.with-launcher Prefix Template) Values)))

(define bf.exit
  (:process.exited 0) -> done
  (:process.exited Code) -> (bf.stop Code)
  _ -> (bf.stop 1))

(define bf.wait
  Child [] -> (bf.wait Child (bf.unwrap (process.wait Child 1000)))
  Child [Status] -> (do (bf.unwrap (process.close Child)) (bf.exit Status)))

(define bf.invoke
  "repl" Name Source _ [Bin | Args] ->
    (do (pr (bf.concat ["# bifrost repl on " Name " (" Source ")" (n->string 10)]) (sterror))
        (bf.wait (bf.unwrap (process.spawn Bin Args [[cwd (value *bf-caller*)]])) []))
  _ Name _ Raw [Bin | Args] ->
    (bf.emit Name Raw (process.run Bin Args (buffer.new 0)
        [[cwd (value *bf-caller*)] [timeout 10000] [stdout-limit 4194304] [stderr-limit 1048576]])))

(define bf.emit
  Name _ (:result.err (@p E _)) -> (error "~A: ~A" Name (io.error-message E))
  _ Raw (:result.ok R) ->
    (let Text (cn (buffer.string (process.output-bytes R)) (buffer.string (process.error-bytes R)))
         S (if Raw Text (bf.text Text))
         Printed (if (= S "") done (pr (if (= (hd (reverse (explode S))) (n->string 10)) S (cn S (n->string 10))) (stoutput)))
         (bf.exit (process.status R))))

(define bf.impl-row
  Live [Name Bin] ->
    (let Config (bf.get (value *bf-adapters*) Name [])
         Kernel (if (and Live (not (= Bin ""))) (bf.version Config Bin) (bf.get Config "kernel" ""))
         Why (if (= "" (bf.get Config "unavailable" ""))
                  (bf.missing-launcher (bf.get Config "env" ""))
                  (cn "unsupported kernel " (bf.get Config "unavailable" "")))
         [Name Kernel (bf.get Config "status" "") Bin Why]))

(define bf.version
  Config Bin -> (bf.version-try Config Bin [(bf.get Config "version" []) (bf.get Config "eval" [])]))

(define bf.version-try
  _ _ [] -> "?"
  Config Bin [T | Ts] -> (bf.version-try Config Bin Ts) where (element? T [[] null])
  Config Bin [T | Ts] ->
    (let Cmd (bf.front-command Config Bin T [object ["expr" "(version)"]])
         Result (process.run (hd Cmd) (tl Cmd) (buffer.new 0) [[cwd (value *bf-caller*)] [timeout 30000]])
         Text (trap-error (bf.text (buffer.string (process.output-bytes (bf.success Result)))) (/. E ""))
         V (bf.numeric (explode Text) "")
         (if (= V "") (bf.version-try Config Bin Ts) V)))

(define bf.numeric
  [] V -> V
  [" " | _] V -> V
  [X | Xs] V -> (bf.numeric Xs V) where (= X (n->string 34))
  [X | Xs] V -> (bf.numeric Xs (cn V X)) where (element? X ["0" "1" "2" "3" "4" "5" "6" "7" "8" "9" "."])
  _ _ -> "")

(define bf.impls
  Live -> (let Ports (bf.registered)
               Choice (bf.active "" Ports)
               Rows (map (bf.impl-row Live) Ports)
               (bf.print-lines (bf.impl-table (hd Choice) (bf.source (hd (tl Choice))) Live Rows))))

(define bf.adapter-names
  -> (bf.filter (/. K (not (= (pos K 0) "_"))) (map (fn hd) (tl (value *bf-adapters*)))))

(define bf.stop
  Code -> (shen-jit.exit Code))
