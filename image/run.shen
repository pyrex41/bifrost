(define bf.lookup
  K [[K X] | _] _ -> X
  K [_ | Xs] D -> (bf.lookup K Xs D)
  _ [] D -> D)

(define bf.get
  [_ | Fields] K D -> (bf.lookup K Fields D)
  _ _ D -> D)

(define bf.read-cases
  Path -> (bf.get (json.parse (read-file-as-string Path) []) "cases" []))

(set *bf-adapters* (json.parse (read-file-as-string "adapters.json") []))

(define bf.starts
  [] _ -> true
  [X | Xs] [X | Ys] -> (bf.starts Xs Ys)
  _ _ -> false)

(define bf.includes
  _ [] -> false
  X Ys -> true where (bf.starts X Ys)
  X [_ | Ys] -> (bf.includes X Ys))

(define bf.strip
  [" " | Xs] -> (bf.strip Xs)
  [X | Xs] -> (bf.strip Xs) where (element? X [(n->string 9) (n->string 10) (n->string 13)])
  Xs -> Xs)

(define bf.record
  Rev -> (let Text (reverse (bf.strip Rev))
              Trim (bf.strip Text)
              [(bf.concat Text) (bf.concat Trim)
               (bf.starts (explode "run time:") Trim) false
               (and (bf.starts (explode "(fn ") Trim) (= (hd (reverse Trim)) ")")) (bf.extra Trim (value *bf-prefixes*))]))

(define bf.lines
  [] Rev -> [(bf.record Rev)]
  [X | Xs] Rev -> [(bf.record Rev) | (bf.lines Xs [])] where (= X (n->string 10))
  [X | Xs] Rev -> (bf.lines Xs [X | Rev]))

(define bf.join
  [] -> ""
  [X] -> X
  [X | Xs] -> (cn X (cn (n->string 10) (bf.join Xs))))

(define bf.text
  S -> (bf.join (bf.normalize (bf.lines (explode S) []))))

(define bf.argv
  [] _ -> []
  ["{expr}" | Rest] C -> [(bf.get C "expr" "") | (bf.argv Rest C)]
  ["{file}" | Rest] C -> [(bf.program C) | (bf.argv Rest C)]
  [X | Rest] C -> [(bf.substitute X C) | (bf.argv Rest C)])

(define bf.command
  "special-hush" "shen-lua" Bin _ _ -> [Bin "-q" "hush.shen"]
  "special-hush" _ Bin A C -> (bf.front-command A Bin ["{bin}" "eval" "-q" "-l" "hush.shen"] C)
  "script" _ Bin A C -> (bf.front-command A Bin (bf.get A "matrix_script" (bf.get A "script" [])) C)
  "version" _ Bin A _ -> (bf.front-command A Bin (bf.get A "eval" []) [object ["expr" "(version)"]])
    where (element? (bf.get A "version" []) [[] null])
  "repl-eof" Name Bin A C -> (bf.command "repl" Name Bin A C)
  Mode _ Bin A C -> (bf.front-command A Bin (bf.get A Mode []) C) where (element? Mode ["repl" "version" "eval"])
  Mode _ _ _ _ -> (error "unsupported case mode ~A" Mode))

(define bf.child-error
  (:process.exited Code) -> (bf.process-error Code false false)
  _ -> "process interrupted")

(define bf.observe
  (:result.err (@p E _)) _ _ _ _ -> (error "child process failed ~A" (io.error-message E))
  (:result.ok R) Mode C Path Adapter ->
    (let Raw (buffer.string (process.output-bytes R))
         Ok (process.success? R)
         (cond ((= (process.status R) (:process.exited 3)) [(bf.text Raw) skipped])
               ((not Ok) (error "child failed ~A ~A" (bf.child-error (process.status R)) (buffer.string (process.error-bytes R))))
               ((= Mode "repl-eof") [(bf.text Raw) true])
               ((= Mode "special-hush") [(if (= "" (read-file-as-string Path)) "empty" "written") true])
               ((= Mode "version") [(bf.text Raw) (bf.includes (explode (bf.get C "contains" "")) (explode Raw))])
               (true [(bf.text (bf.decode Mode Adapter Raw)) true]))))

(define bf.run-port
  [Name Bin] C Work ->
    (let Mode (bf.get C "mode" "")
         Path (cn Work (cn "/" (cn Name ".out")))
         Prep (if (= Mode "special-hush")
                 (write-to-file (cn Work "/hush.shen")
                    (cn "(let S (open c#34;" (cn Name ".outc#34; out) (do (pr c#34;helloc#34; S) (close S)))"))) [])
         Adapter (bf.get (value *bf-adapters*) Name [])
         Cmd (bf.command Mode Name Bin Adapter C)
         Cwd (if (= Mode "special-hush") Work (bf.resolve (value *bf-root*) (bf.get C "cwd" "") (value *bf-default*)))
         R (process.run (hd Cmd) (tl Cmd) (buffer.new 0)
             [[cwd Cwd] [timeout 60000] [stdout-limit 65536] [stderr-limit 65536]])
         Pair (bf.observe R Mode C Path Adapter)
         Norm (hd Pair)
         Want (bf.get (bf.get C "table" []) Name [])
         Marker (bf.get C "marker" "")
         Eligible (if (bf.skip-line (bf.lines (explode Norm) [])) skipped (hd (tl Pair)))
         [Norm false Eligible (or (= Marker "") (bf.includes (explode Marker) (explode Norm))) Want]))

(define bf.show-value
  "special-hush" X -> X
  _ X -> (json.stringify X []))

(define bf.image-labels
  _ [] [] -> []
  Table [[Name _] | Ps] [[V | _] | Rs] ->
    [[Name (json.stringify V []) (json.stringify (bf.get Table Name "") [])] | (bf.image-labels Table Ps Rs)])

(define bf.image-detail
  ["PASS" | _] _ _ _ _ -> ""
  Answer E C Ports Rows ->
    (let Mode (bf.get C "mode" "")
         Text (map (bf.bucket-text Mode) (bf.buckets Ports Rows))
         Info [E (bf.get C "known_divergence" "") (json.stringify (bf.get C "marker" "") [])
               (json.stringify (bf.get C "golden" "") []) (json.stringify (bf.get C "contains" "") []) (bf.get C "doc" "")]
         (bf.diagnose Answer Info Rows (bf.image-labels (bf.get C "table" []) Ports Rows) (bf.separate "; " Text))))

(define bf.image-case
  Ports Work C ->
   (let Name (bf.get C "name" "")
        Mode (bf.get C "mode" "")
        Expect (if (= Mode "special-hush") "hush" (bf.get C "expect" ""))
        All (map (/. P (bf.run-port P C Work)) Ports)
        Rows (bf.filter (fn bf.participated) All)
        Active (bf.active-ports Ports All)
        Enough (if (< (length Rows) 2) (error "fewer than two participating ports for ~A" Name) true)
        Answer (bf.judge Expect (bf.get C "golden" "") (not (= "" (bf.get C "known_divergence" ""))) Rows)
        Status (hd Answer)
        [[Name (bf.size Name) Status (bf.restore-skips All (bf.last Answer)) (bf.image-detail Answer Expect C Active Rows)] (map (/. X (hd X)) All)]))

(define bf.success
  (:result.ok R) -> R where (process.success? R)
  _ -> (simple-error "host version probe failed"))

(define bf.require-port
  "" Token -> (error "launcher missing for ~A" Token)
  Bin Token ->
    (let R (process.run Bin ["--version"] (buffer.new 0)
               [[timeout 5000] [stdout-limit 4096] [stderr-limit 4096]])
         Banner (bf.trim (buffer.string (process.output-bytes (bf.success R))))
         (if (and (bf.starts (explode (cn (bf.environment "SHEN_KERNEL" "43.7") " ")) (explode Banner))
                  (bf.includes (explode Token) (explode Banner)))
             true (error "unexpected host ~A for ~A" Banner Token))))

(define bf.filter
  _ [] -> []
  P [X | Xs] -> [X | (bf.filter P Xs)] where (P X)
  P [_ | Xs] -> (bf.filter P Xs))

(define bf.last
  [X] -> X
  [_ | Xs] -> (bf.last Xs))

(define bf.size S -> (length (explode S)))

(define bf.csv
  "" Part -> [(bf.trim Part)]
  (@s "," Rest) Part -> [(bf.trim Part) | (bf.csv Rest "")]
  (@s C Rest) Part -> (bf.csv Rest (cn Part C)))

(define bf.trim
  S -> (bf.concat (bf.strip (reverse (bf.strip (reverse (explode S)))))))

(define bf.image-main
  -> (bf.image-args (tl (value *argv*))))

(define bf.image-args
  [Work Caller Self | Args] ->
    (do (set *bf-qualify* false) (set *bf-listed* false) (set *bf-shake* false) (set *bf-self* Self) (bf.configure Work Caller)
    (bf.dispatch (bf.route Args) Args Work)))

(define bf.options
  [] W Ports Only Format Heavy -> (bf.image-run W Ports Only Format Heavy)
  [(@s "--suite=" File) | Xs] W P O F H -> (bf.options ["--suite" File | Xs] W P O F H)
  ["--suite" File | Xs] W P O F H -> (do (bf.load-suite File) (bf.options Xs W P O F H))
  ["--json" | Xs] W P O _ H -> (bf.options Xs W P O json H)
  [(@s "--only=" Names) | Xs] W P O F H -> (bf.options ["--only" Names | Xs] W P O F H)
  [(@s "--impls=" Names) | Xs] W P O F H -> (bf.options ["--impls" Names | Xs] W P O F H)
  ["--list" | Xs] W P O _ H -> (do (set *bf-listed* true) (bf.options Xs W P O listing H))
  ["--verdicts" | Xs] W P O _ H -> (bf.options Xs W P O verdicts H)
  ["--qualify" | Xs] W P O F H -> (do (set *bf-qualify* true) (bf.options Xs W P O F H))
  ["--shake" | Xs] W P O F H -> (do (set *bf-shake* true) (bf.options Xs W P O F H))
  ["--heavy" | Xs] W P O F _ -> (bf.options Xs W P O F true)
  ["--only" Names | Xs] W P _ F H -> (bf.options Xs W P (bf.csv Names "") F H)
  ["--impls" Names | Xs] W P O F H ->
    (bf.options Xs W (bf.select-ports (bf.csv Names "")) O F H)
  [(@s "--" X) | _] _ _ _ _ _ -> (error "unsupported option --~A" X)
  Names W P [] _ H -> (if (value *bf-qualify*) (simple-error "qualification requires --only for case names")
                           (bf.image-run W P Names verdicts H))
  _ _ _ _ _ _ -> (simple-error "unexpected arguments"))

(define bf.list-input
  C -> (let Name (bf.get C "name" "") Mode (bf.get C "mode" "")
            [Name (bf.size Name) Mode (bf.size Mode) (bf.get C "expect" "") (bf.get C "heavy" false)]))

(define bf.port-input
  [Name ""] -> [Name (bf.size Name) "launcher missing" false]
  [Name Bin] -> [Name (bf.size Name) Bin true])

(define bf.print-lines
  [] -> done
  [S | Xs] -> (do (output "~A~%" S) (bf.print-lines Xs)))

(define bf.compatible
  C -> (let K (bf.environment "SHEN_KERNEL" "43.7") (element? K (bf.get C "kernels" [K]))))

(define bf.row
  W Ports C -> (bf.parity W Ports C)
    where (and (bf.compatible C) (= "yggdrasil-parity" (bf.get C "expect" "")))
  W Ports C -> (bf.deploy W Ports C)
    where (and (bf.compatible C) (= shake (bf.executor (bf.get C "mode" "") (bf.get C "expect" "") (value *bf-shake*))))
  W Ports C -> (bf.image-case Ports W C) where (bf.compatible C)
  _ Ports C -> (let Name (bf.get C "name" "") [[Name (bf.size Name) "PASS" (map (/. Ignored "SKIP") Ports) "skipped: no matching kernels"] []]))

(define bf.brief
  [Name _ Status _ Detail] -> (do (output "~A ~A~%" Status Name)
     (if (= Status "FAIL") (output "~A~%" Detail) done)))

(define bf.image-report
  verdicts Ports Rows [Failures _] ->
    (do (map (fn bf.brief) Rows)
        (output "Executed ~A cases on ~A ports~%" (length Rows) (cases (= 2 (length Ports)) "two" (= 3 (length Ports)) "three" true (str (length Ports))))
        (if (= Failures 0) done (simple-error "matrix failed")))
  matrix _ _ [Failures Lines] ->
    (do (bf.print-lines Lines) (if (= Failures 0) done (simple-error "matrix failed"))))

(define bf.qualify-record
  [[Name N V Cells Detail] Norms] ->
    (let Result (bf.coverage-verdict V Cells Detail)
         [[Name N (hd Result) Cells (hd (tl Result))] Norms]))

(define bf.dispatch-report
  listing _ Ports Cases ->
    (do (if (= "" (value *bf-name*)) done (output "Suite: ~A  (root ~A)~%~%" (value *bf-name*) (value *bf-root*)))
        (bf.print-lines (bf.listing (map (fn bf.port-input) Ports) (map (fn bf.list-input) Cases))))
  F W Ports Cases ->
   (let Probes (map (fn bf.probe) Ports)
        Active (bf.filter (fn bf.compatible) Cases)
        Valid (if (= Active []) (simple-error "no eligible cases") true)
        Raw (map (bf.row W Ports) (if (and (= F verdicts) (not (value *bf-qualify*))) Active Cases))
        Records (if (value *bf-qualify*) (map (fn bf.qualify-record) Raw) Raw)
        Json (if (= F json) (bf.json-report Ports Records) [])
        Rows (map (/. Record (hd Record)) Records)
        Table (bf.table (map (fn bf.port-input) Ports) Rows [])
        (bf.image-report (if (= F json) matrix F) Ports Rows Table)))

(define bf.image-run
  W Ports Only F Heavy ->
   (let Cases (bf.filter (/. C (and (or Heavy (not (bf.get C "heavy" false)))
                     (or (= Only []) (element? (bf.get C "name" "") Only)))) (value *bf-cases*))
        Valid (if (or (= Only []) (= (length Only) (length Cases))) true
                  (simple-error "unknown, repeated or unavailable case"))
        Problem (if (value *bf-qualify*)
                    (if (value *bf-listed*) "cannot qualify a listing"
                      (bf.coverage Ports Ports Only (map (/. C (bf.get C "name" "")) Cases))) "")
        (if (= Problem "") (bf.dispatch-report F W (bf.ports Ports) Cases)
                           (simple-error Problem))))

(define bf.json-cells
  _ _ [] -> []
  [[Port _] | Ps] [Status | Ss] [Norm | Ns] ->
    [[Port [object ["status" Status] ["norm" Norm]]] | (bf.json-cells Ps Ss Ns)])

(define bf.json-case
  Ports [[Name _ Verdict Cells Detail] Norms] ->
    [Name [object ["verdict" Verdict] ["detail" Detail]
                  ["impls" [object | (bf.json-cells Ports Cells Norms)]]]])

(define bf.json-report
  Ports Records ->
   (output "~A~%" (json.stringify
     [object ["available" (map (/. P (hd P)) Ports)]
             ["cases" [object | (map (bf.json-case Ports) Records)]]
             ["skipped" [object]]] [])))
