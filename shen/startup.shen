\\ Dispatch and listing must work before the rest of the controller loads.
\\ Keep this module limited to primitive calls and local definitions.

(define bf.route
  ["skills" | _] -> skills
  [Verb | _] -> launch where (or (= Verb "run") (or (= Verb "eval") (= Verb "repl")))
  ["impls" | _] -> impls
  ["use" | _] -> use
  ["env" | _] -> env
  ["install" | _] -> install
  ["build" | _] -> build
  ["bench" | _] -> bench
  ["prove" | _] -> prove
  _ -> matrix)

(define bf.after-prefix
  "" S -> [S]
  _ "" -> []
  P S -> (bf.after-prefix (tlstr P) (tlstr S)) where (= (pos P 0) (pos S 0))
  _ _ -> [])

(define bf.repeat
  _ N -> "" where (<= N 0)
  S N -> (bf.chunks S N S 1))

(define bf.chunks
  _ N Chunk N -> Chunk
  S N Chunk Size -> (bf.chunks S N (cn Chunk Chunk) (* 2 Size)) where (<= (* 2 Size) N)
  S N Chunk Size -> (cn Chunk (bf.repeat S (- N Size))))

\\ The two launchers supply resolved binaries or the discovery error.
(define bf.fill
  "" Width -> (bf.repeat " " Width)
  S Width -> "" where (<= Width 0)
  S Width -> (bf.fill (tlstr S) (- Width 1)))

(define bf.field
  S Width -> (cn S (cn (bf.fill S Width) " ")))

\\ Both launchers feed complete lines and stop at the first description
\\ or the closing delimiter. A description in the body does not count.
(define bf.skill-header
  "before" "---" -> ["inside"]
  "before" _ -> ["before"]
  "inside" "---" -> ["done" ""]
  "inside" Line -> (let Match (bf.after-prefix "description:" Line)
                        (if (= [] Match) ["inside"] ["done" (hd Match)])))

\\ The original listing uses 100 bytes, including one truncation slot.
\\ Supply the display glyph at the adapter boundary. Some ports read
\\ source bytes as characters and would encode the UTF-8 literal twice.
(define bf.skill-label
  [] _ _ -> ""
  [X] _ _ -> X
  _ 0 Ellipsis -> Ellipsis
  [X | Xs] N Ellipsis -> (cn X (bf.skill-label Xs (- N 1) Ellipsis)))

(define bf.skill-list-row
  Name Bytes Ellipsis -> (cn (bf.field Name 24) (bf.skill-label Bytes 99 Ellipsis)))

\\ Read takes a definition out of the pending set before returning it.
\\ Repeated references and recursive calls therefore terminate.
(define bf.link
  [] _ Acc -> Acc
  [Head | Tail] Read Acc -> (bf.link Tail Read (bf.link Head Read Acc))
  Name Read Acc ->
    (let Form (Read Name)
         (if (= Form []) Acc (bf.link Form Read [Form | Acc]))))
