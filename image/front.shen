(define bf.dispatch
  bench [_ | Args] W -> (bf.bench-options Args W "10" "500" "500ms" "" false)
  install [_ | Args] _ -> (bf.port-options Args "" "" "" false "")
  build [_ | Args] _ -> (bf.build-options Args "" "build" [])
  env [_ | Args] _ -> (bf.env-options Args (bf.environment "BIFROST_PORTS_ROOT" "") [])
  skills ["skills" | Rest] W -> (bf.skills Rest W)
  launch [Verb | Rest] W -> (bf.launch-options Verb Rest "" "" false [])
  use ["use" "--project" Name] _ -> (bf.pin Name (bf.project))
  use ["use" Name "--project"] _ -> (bf.pin Name (bf.project))
  use ["use" Name] _ -> (bf.pin Name (bf.global))
  use _ _ -> (bf.usage "use: need an impl name")
  impls ["impls"] _ -> (bf.impls false)
  impls ["impls" "--versions"] _ -> (bf.impls true)
  impls _ _ -> (bf.usage "impls: expected --versions")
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

(define bf.launch-options
  V ["--impl" Name | Xs] _ E R Files -> (bf.launch-options V Xs Name E R Files)
  V [(@s "--impl=" Name) | Xs] _ E R Files -> (bf.launch-options V Xs Name E R Files)
  V ["--raw" | Xs] I E _ Files -> (bf.launch-options V Xs I E true Files)
  "eval" [Flag Expr | Xs] I _ R Files -> (bf.launch-options "eval" Xs I Expr R Files)
    where (element? Flag ["-e" "--expr" "-expr" "--e"])
  "eval" [(@s "--expr=" Expr) | Xs] I _ R Files -> (bf.launch-options "eval" Xs I Expr R Files)
  V ["--" | Xs] I E R Files -> (bf.launch V I E R (append (reverse Files) Xs))
  _ [(@s "-" Bad) | _] _ _ _ _ -> (bf.usage (cn "unknown option -" Bad))
  V [X | Xs] I E R Files -> (bf.launch-options V Xs I E R [X | Files])
  V [] I E R Files -> (bf.launch V I E R (reverse Files)))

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
         Tokens (if (bf.starts Prefix Template) Template (append Prefix Template))
         (map (/. X (if (= X "{bin}") Bin (hd (bf.argv [X] Case)))) Tokens)))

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
