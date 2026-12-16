(define bf.route
  ["skills" | _] -> skills
  [Verb | _] -> launch where (or (= Verb "run") (or (= Verb "eval") (= Verb "repl")))
  ["impls" | _] -> impls
  ["use" | _] -> use
  ["env" | _] -> env
  ["install" | _] -> install
  ["build" | _] -> build
  ["bench" | _] -> bench
  _ -> matrix)

(define bf.flag-name
  "" -> ""
  S -> (bf.flag-name (tlstr S)) where (= "-" (pos S 0))
  S -> S)

(define bf.takes-value
  _ [] -> false
  X [X | _] -> true
  X [_ | Xs] -> (bf.takes-value X Xs))

(define bf.reorder
  [] _ Pos -> (reverse Pos)
  ["--" | Xs] _ Pos -> (append (reverse Pos) Xs)
  [X | Xs] Flags Pos -> (bf.reorder Xs Flags [X | Pos])
    where (or (= X "") (or (= X "-") (not (= "-" (pos X 0)))))
  [X Y | Xs] Flags Pos -> [X Y | (bf.reorder Xs Flags Pos)]
    where (bf.takes-value (bf.flag-name X) Flags)
  [X | Xs] Flags Pos -> [X | (bf.reorder Xs Flags Pos)])

(define bf.concat
  [] -> ""
  [S | Rest] -> (cn S (bf.concat Rest)))

(define bf.skill-load
  File true -> (bf.concat ["(do (tc -) " (bf.skill-load File false) " (tc +))"])
  File false -> (bf.concat ["(load " (n->string 34) File (n->string 34) ")"]))

(define bf.skill-check-body
  [[File U]] "reject" Q ->
    (bf.concat ["(trap-error (do " (bf.skill-load File U)
        " (output " Q "~%BIFROST-SKILL-ACCEPTED~%" Q ")) (/. E (output "
        Q "~%BIFROST-SKILL-REJECTED ~A~%" Q " (error-to-string E)))))"])
  [[File U]] _ Q -> (bf.concat [(bf.skill-load File U) " (output " Q "~%BIFROST-SKILL-OK~%" Q "))"])
  [[File U] | More] Mode Q ->
    (bf.concat [(bf.skill-load File U) " " (bf.skill-check-body More Mode Q)]))

(define bf.skill-check
  Rows Mode -> (bf.concat ["(do (tc +) " (bf.skill-check-body Rows Mode (n->string 34))]))

(define bf.after-prefix
  "" S -> [S]
  _ "" -> []
  P S -> (bf.after-prefix (tlstr P) (tlstr S)) where (= (pos P 0) (pos S 0))
  _ _ -> [])

(define bf.type-error
  "" -> false
  S -> true where (cons? (bf.after-prefix "type error" S))
  S -> (bf.type-error (tlstr S)))

(define bf.reject-record
  [] Rest -> Rest
  [Why] Rest -> [[rejected Why] | Rest])

\\ A protocol record occupies a line. A port may echo the expression
\\ containing the markers, or produce both a marker and a failing exit.
(define bf.skill-records
  [] -> []
  ["BIFROST-SKILL-OK" | Rest] -> [ok | (bf.skill-records Rest)]
  ["BIFROST-SKILL-ACCEPTED" | Rest] -> [accepted | (bf.skill-records Rest)]
  ["BIFROST-SKILL-REJECTED" | Rest] -> [[rejected ""] | (bf.skill-records Rest)]
  [Line | Rest] -> (bf.reject-record (bf.after-prefix "BIFROST-SKILL-REJECTED " Line)
                                     (bf.skill-records Rest)))

(define bf.skill-verdict
  Mode [X X | Rest] -> (bf.skill-verdict Mode [X | Rest])
  _ [_ _ | _] -> "ambiguous skill check result"
  "reject" [[rejected Why]] -> "" where (bf.type-error Why)
  "reject" [[rejected Why]] -> (cn "failed, but not with a type error: " Why)
  "reject" [accepted] -> "accepted, but the block is marked <!-- reject -->"
  "reject" _ -> "an earlier block of the file did not load"
  _ [ok] -> ""
  _ _ -> "did not load under (tc +)")

(define bf.skill-result
  _ _ Issue _ -> Issue where (not (= Issue ""))
  Mode Lines _ Success -> (let Why (bf.skill-verdict Mode (bf.skill-records Lines))
                               (if (and (= Why "") (not Success)) "host exited unsuccessfully" Why)))

(define bf.skill-row
  File Line Mode Untyped Why ->
    (bf.concat [(if (= Why "") "PASS " "FAIL ") File ":" (str Line)
                " (" (if Untyped "untyped" Mode) ")" (if (= Why "") "" (cn ": " Why))]))

\\ Select path components here. Each host joins them with native separators.
(define bf.config-parts
  "windows" ["" _ Home] -> [Home "AppData" "Roaming" "bifrost"]
  "windows" [AppData _ _] -> [AppData "bifrost"]
  _ [_ "" Home] -> [Home ".config" "bifrost"]
  _ [_ Xdg _] -> [Xdg "bifrost"])
