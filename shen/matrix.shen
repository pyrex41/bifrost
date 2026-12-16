\\ Emit indices in input order, preserving repeated names in project suites.
(define bf.select-cases
  [] _ _ Acc -> (reverse Acc)
  [[_ _ true] | Rows] false Only Acc -> (bf.select-cases Rows false Only Acc)
  [[I Name _] | Rows] Heavy Only Acc ->
    (bf.select-cases Rows Heavy Only
      (if (or (= Only []) (element? Name Only)) [I | Acc] Acc)))

(define bf.executor
  "special-hush" _ _ -> hush
  _ "yggdrasil-parity" _ -> parity
  "script" _ true -> shake
  _ _ _ -> evaluate)

(define bf.summary
  [] Pass Div Fail -> [Pass (reverse Div) (reverse Fail)]
  [[_ "PASS"] | Rows] Pass Div Fail -> (bf.summary Rows (+ Pass 1) Div Fail)
  [[Name "DIVERGE"] | Rows] Pass Div Fail -> (bf.summary Rows Pass [Name | Div] Fail)
  [[Name _] | Rows] Pass Div Fail -> (bf.summary Rows Pass Div [Name | Fail]))

\\ Text report shared by the native launcher and the saved image.
\\ Names carry byte widths to preserve alignment for project-defined names.
(define bf.width
  [] N -> N
  [[_ Size | _] | Xs] N -> (bf.width Xs (if (> Size N) Size N)))

(define bf.pad
  S Size W -> (cn S (bf.repeat " " (- W Size))))

(define bf.headings
  [] _ -> "verdict"
  [[Name Size | _] | Xs] W -> (cn (bf.pad Name Size W) (bf.headings Xs W)))

(define bf.cell
  "DIVERGE" -> "DVRG"
  "SKIP" -> "----"
  "" -> "----"
  X -> X)

(define bf.columns
  [] _ -> ""
  [X | Xs] W -> (cn (bf.pad (bf.cell X) 4 W) (bf.columns Xs W)))

(define bf.table-rows
  [] _ _ -> []
  [[Name Size Verdict Cells _] | Xs] N W ->
    [(bf.concat [(bf.pad Name Size N) (bf.columns Cells W) Verdict]) | (bf.table-rows Xs N W)])

(define bf.details
  [] _ _ -> []
  [[Name _ V _ Detail] | Xs] V Mark ->
    [(bf.concat [Mark Name ": " Detail]) | (bf.details Xs V Mark)]
  [_ | Xs] V Mark -> (bf.details Xs V Mark))

(define bf.section
  _ [] -> []
  Title Lines -> ["" Title | Lines])

(define bf.skipped
  [] -> []
  [[Name Why] | Xs] -> [(bf.concat ["  - " Name ": " Why]) | (bf.skipped Xs)])

(define bf.status-rows
  [] -> []
  [[Name _ V | _] | Xs] -> [[Name V] | (bf.status-rows Xs)])

(define bf.footer
  Count [Pass Div Fail] ->
    (bf.concat ["SUMMARY: " (str Pass) " pass, " (str (length Div))
                " diverge (known), " (str (length Fail)) " FAIL  across " (str Count) " impls"]))

(define bf.complete
  [] -> []
  [[Name Size "" Cells Detail] | Xs] ->
    [[Name Size "FAIL" Cells Detail] | (bf.complete Xs)]
  [Row | Xs] -> [Row | (bf.complete Xs)])

(define bf.table
  Ports Input Skipped ->
    (let Rows (bf.complete Input)
         N (+ 2 (bf.width Rows 4))
         W (+ 1 (bf.width Ports 9))
         Count (length Ports)
         Bar (bf.repeat "=" 78)
         Line (bf.repeat "-" (+ N (+ (* W Count) 7)))
         Header (cn (bf.pad "case" 4 N) (bf.headings Ports W))
         Summary (bf.summary (bf.status-rows Rows) 0 [] [])
         Missing (bf.section "SKIPPED IMPLEMENTATIONS (launcher not found; reported, not failed):"
                             (bf.skipped Skipped))
         Div (bf.section "KNOWN DIVERGENCES (documented differences; do NOT fail the run):"
                         (bf.details Rows "DIVERGE" "  * "))
         Fail (bf.details Rows "FAIL" "  ! ")
         Tail (append Missing (append Div (append (bf.section "FAILURES:" Fail)
                       ["" (bf.footer Count Summary) Bar])))
         [(length Fail) ["" Bar "BIFROST MATRIX  (impl x case)" Bar Header Line
                           | (append (bf.table-rows Rows N W) [Line | Tail])]]))

(define bf.list-row
  [Name N Mode M Expect Heavy] ->
   (bf.concat ["  " (bf.pad Name N 26) " " (bf.pad Mode M 8) " " Expect
               (if Heavy " [heavy]" "")]))

(define bf.list-port
  [Name N Path true] -> (bf.concat ["  [available] " (bf.pad Name N 12) " " Path])
  [Name N Why false] -> (bf.concat ["  [skipped]   " (bf.pad Name N 12) " " Why]))

(define bf.list-ports
  [] -> []
  [X | Xs] -> [(bf.list-port X) | (bf.list-ports Xs)])

(define bf.list-rows
  [] -> []
  [X | Xs] -> [(bf.list-row X) | (bf.list-rows Xs)])

(define bf.listing
  Ports Rows -> ["Implementations:" |
     (append (bf.list-ports Ports)
        ["" (bf.concat ["Cases (" (str (length Rows)) "):"]) | (bf.list-rows Rows)])])

(define bf.impl-rows
  _ [] -> []
  Active [[Name Kernel Status Bin Why] | Rest] ->
    (let Installed (not (= Bin ""))
         State (if Installed "installed" "missing")
         Version (if (and Installed (not (= Kernel ""))) Kernel "-")
         Info (if Installed (if (= Name Active) (cn Bin " *") Bin) Why)
         Label (if (= Status "") "?" Status)
         [(bf.concat [(bf.field Name 13) (bf.field State 11) (bf.field Version 8)
                      (bf.field Label 12) Info]) | (bf.impl-rows Active Rest)]))

(define bf.impl-table
  Active Source Live Rows ->
    (let Rule (bf.repeat "-" 78)
         Suffix (if Live "  [--versions probed live]" "")
         Footer (bf.concat ["active impl: " Active " (" Source ")" Suffix])
         ["impl          state       kernel   status       launcher/why" Rule |
           (append (bf.impl-rows Active Rows) [Rule Footer])]))

\\ The historical Yggdrasil run protocol has no Wasm target.
(define bf.deploy-targets
  -> [["c" "shen-c"] ["erlang" "shen-erl"] ["go" "shen-go"] ["jit" "shen-jit"]
      ["joy" "shen-joy"] ["js" "ShenScript"] ["julia" "shen-julia"]
      ["lisp" "shen-cl"] ["lua" "shen-lua"] ["rust" "shen-rust"]
      ["scheme" "shen-scheme"] ["swift" "shen-swift"] ["truffle" "shen-truffle"]])

(define bf.deploy-command
  Program Dir Target -> ["run" Program Dir "--target" Target])

\\ Deployment rows contain output, success or skipped, marker presence and name.
(define bf.deploy-active
  [] -> []
  [[_ skipped _ _] | Rest] -> (bf.deploy-active Rest)
  [Row | Rest] -> [Row | (bf.deploy-active Rest)])

(define bf.deploy-errors
  [] -> []
  [[Text false _ Name] | Rest] ->
    [(bf.concat [Name "(" Text ")"]) | (bf.deploy-errors Rest)]
  [_ | Rest] -> (bf.deploy-errors Rest))

(define bf.deploy-policy
  _ [_ | _] -> failed
  [] _ -> insufficient
  [_] _ -> insufficient
  [[Text _ Found _] | Rest] _ ->
    (if (bf.same Text Rest) (if Found agree absent) mismatch))

(define bf.deploy-cell
  _ [_ skipped _ _] -> "SKIP"
  failed [_ true _ _] -> "PASS"
  agree _ -> "PASS"
  _ _ -> "FAIL")

(define bf.deploy-name
  [_ _ _ Name] -> Name)

(define bf.deploy-note
  failed _ Errors _ _ -> (cn "artifact build/run failed: " (bf.separate ", " Errors))
  insufficient _ _ _ _ -> "fewer than two buildable targets"
  mismatch _ _ _ Buckets -> (cn "shaken artifacts DISAGREE: " Buckets)
  absent _ _ Marker _ -> (bf.concat ["shaken artifacts agree but marker " Marker " absent"])
  agree Active _ _ _ ->
    (bf.concat ["shaken artifacts BYTE-IDENTICAL across " (str (length Active))
                " targets (" (bf.separate ", " (map (fn bf.deploy-name) Active)) ")"]))

(define bf.deploy-report
  Rows Marker Buckets ->
    (let Active (bf.deploy-active Rows)
         Errors (bf.deploy-errors Active)
         Policy (bf.deploy-policy Active Errors)
         [(if (= Policy agree) "PASS" "FAIL") (map (bf.deploy-cell Policy) Rows)
          (bf.deploy-note Policy Active Errors Marker Buckets)]))

\\ Both launchers provide one complete export per participating host.
(define bf.parity-policy
  [First Second | Rest] -> (bf.compare-exports First [Second | Rest])
  _ -> insufficient)

(define bf.compare-exports
  _ [] -> agree
  X [X | Rest] -> (bf.compare-exports X Rest)
  [K M R _] [[K M R _] | _] -> users
  [K M _ _] [[K M _ _] | _] -> report
  _ _ -> artifacts)

\\ A shake invocation takes one entry point, including any leading loads.
(define bf.parity-source
  [File] -> File where (string? File)
  _ -> "")

(define bf.export-plan
  Name File Dir Host ->
    (let Extra (if (= Name "shen-lua") ["--eval-style" "positional"] [])
         Args ["shake" File Dir "--host" Host | Extra]
         (if (= Name "shen-julia")
             [Args 600000 [["YGGDRASIL_LONG_HOST" "1"]]]
             [Args 300000 []])))

\\ Qualification is opt-in. Every selected port must contribute to every row.
(define bf.complete-selection
  [] -> true
  [X | Rest] -> (and (not (= X "")) (and (not (element? X Rest)) (bf.complete-selection Rest))))

(define bf.has-selection
  Requested Selected ->
    (and (bf.complete-selection Requested)
         (and (= (length Requested) (length Selected))
              (bf.covered Requested Selected))))

(define bf.covered
  [] _ -> true
  [X | Rest] Selected -> (and (element? X Selected) (bf.covered Rest Selected)))

(define bf.coverage
  Ports Wanted Requested Selected ->
    (cond ((or (< (length Ports) 2) (not (bf.complete-selection Ports))) "qualification requires distinct available ports")
          ((and (not (= Wanted [])) (not (bf.has-selection Wanted Ports))) "qualification requires every requested port")
          ((or (= Selected []) (not (bf.complete-selection Selected))) "qualification requires distinct active cases")
          ((and (not (= Requested [])) (not (bf.has-selection Requested Selected))) "qualification requires every requested case")
          (true "")))

(define bf.coverage-verdict
  "FAIL" _ Detail -> ["FAIL" Detail]
  V Cells Detail -> [V Detail] where (and (> (length Cells) 1) (bf.all-participate Cells))
  _ _ _ -> ["FAIL" "qualification requires every selected port to participate"])

(define bf.all-participate
  [] -> true
  ["PASS" | Rest] -> (bf.all-participate Rest)
  ["DIVERGE" | Rest] -> (bf.all-participate Rest)
  _ -> false)

\\ A matching value printed before failure cannot qualify an execution.
(define bf.process-error
  _ true _ -> "process timed out"
  _ _ true -> "output truncated"
  0 false false -> ""
  Code _ _ -> (cn "exit " (str Code)))

\\ Expand placeholders in the template only. Values can contain literal
\\ placeholder text, whitespace and quotes and still occupy one argument.
(define bf.starts
  [] _ -> true
  [X | Xs] [X | Ys] -> (bf.starts Xs Ys)
  _ _ -> false)

(define bf.with-launcher
  Prefix Args -> Args where (bf.starts Prefix Args)
  Prefix Args -> (append Prefix Args))

(define bf.expand-token
  "" _ -> ""
  "{bin}" [Bin | _] -> Bin
  "{expr}" [_ Expr | _] -> Expr
  "{file}" [_ _ File _] -> File
  "{literal}" [_ _ _ Literal] -> Literal
  (@s "{bin}" S) V -> (cn (hd V) (bf.expand-token S V))
  (@s "{expr}" S) V -> (cn (hd (tl V)) (bf.expand-token S V))
  (@s "{file}" S) V -> (cn (hd (tl (tl V))) (bf.expand-token S V))
  (@s "{literal}" S) V -> (cn (hd (tl (tl (tl V)))) (bf.expand-token S V))
  (@s Ch S) V -> (cn Ch (bf.expand-token S V)))

(define bf.expand-argv
  [] _ -> []
  [X | Xs] Values -> [(bf.expand-token X Values) | (bf.expand-argv Xs Values)])

\\ Missing and explicitly empty templates have distinct meanings.
(define bf.adapter-args
  "script" [Bin _ File Literal] [_ Script _ _] -> (bf.expand-argv Script [Bin "{expr}" File Literal])
  "eval" [Bin Expr | _] [Eval | _] -> (bf.expand-argv Eval [Bin Expr "{file}" "{literal}"])
  "version" [Bin | _] [Eval _ false _] -> (bf.expand-argv Eval [Bin "(version)" "{file}" "{literal}"])
  "version" [Bin | _] [_ _ Version _] -> (bf.expand-argv Version [Bin "{expr}" "{file}" "{literal}"])
  "repl-eof" [Bin | _] [_ _ _ Repl] -> (bf.expand-argv Repl [Bin "{expr}" "{file}" "{literal}"]) where (not (= Repl false))
  _ [Bin | _] [Eval | _] -> (bf.expand-argv Eval [Bin "{expr}" "{file}" "{literal}"]))

(define bf.adapter-command
  Mode Values Templates Prefix ->
    (bf.with-launcher Prefix (bf.adapter-args Mode Values Templates)))
