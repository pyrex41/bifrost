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

(define bf.skill-verdict
  "reject" _ _ true true _ -> ""
  "reject" _ _ true false Why -> (cn "failed, but not with a type error: " Why)
  "reject" _ true _ _ _ -> "accepted, but the block is marked <!-- reject -->"
  "reject" _ _ _ _ _ -> "an earlier block of the file did not load"
  _ true _ _ _ _ -> ""
  _ _ _ _ _ _ -> "did not load under (tc +)")
