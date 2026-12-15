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
