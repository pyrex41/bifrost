\\ Lines are [original trimmed]. Only annotations outside fences count.
(define bf.fence
  "" -> []
  S -> (bf.run-length S (pos S 0) 0) where (element? (string->n S) [96 126])
  _ -> [])

(define bf.run-length
  "" C N -> [C N ""]
  S C N -> (bf.run-length (tlstr S) C (+ N 1)) where (= (pos S 0) C)
  S C N -> [C N S])

(define bf.language
  "" -> false
  S -> (bf.language (tlstr S)) where (bf.space (pos S 0))
  S -> (bf.match-shen S [["s" "S"] ["h" "H"] ["e" "E"] ["n" "N"]]))

(define bf.match-shen
  "" [] -> true
  S [] -> (bf.space (pos S 0))
  "" _ -> false
  S [Letters | Rest] -> (and (element? (pos S 0) Letters) (bf.match-shen (tlstr S) Rest)))

(define bf.blocks
  Lines -> (bf.outside Lines 1 "" []))

(define bf.outside
  [] _ _ Acc -> [0 (reverse Acc)]
  [[_ ""] | Xs] I Prev Acc -> (bf.outside Xs (+ I 1) Prev Acc)
  [[_ S] | Xs] I Prev Acc -> (bf.open-fence (bf.fence S) S Xs I Prev Acc))

(define bf.open-fence
  [C N Info] _ Xs I Prev Acc ->
    (bf.inside Xs (+ I 1) C N I (bf.language Info) Prev Acc []) where (>= N 3)
  _ S Xs I _ Acc -> (bf.outside Xs (+ I 1) S Acc))

(define bf.closes
  [C Size ""] C N -> (>= Size N)
  _ _ _ -> false)

(define bf.block-mode
  "<!-- skip -->" -> "skip"
  "<!-- reject -->" -> "reject"
  _ -> "accept")

(define bf.inside
  [] _ _ _ Start _ _ _ _ -> [Start []]
  [[_ Trim] | Rest] I C N Start Shen Prev Acc Body ->
    (let Code (if (= Body []) (n->string 10) (bf.concat (reverse Body)))
         Block [Start (bf.block-mode Prev) (= Prev "<!-- fresh -->") (= Prev "<!-- untyped -->") Code]
         (bf.outside Rest (+ I 1) "" (if Shen [Block | Acc] Acc)))
    where (bf.closes (bf.fence Trim) C N)
  [[S _] | Rest] I C N Start Shen Prev Acc Body ->
    (bf.inside Rest (+ I 1) C N Start Shen Prev Acc
      (if Shen [(n->string 10) S | Body] Body)))

\\ Replay only accepted blocks from this file since fresh.
(define bf.programs
  [] _ -> []
  [[_ "skip" | _] | Rest] Prior -> (bf.programs Rest Prior)
  [B | Rest] Prior ->
    (let Mode (hd (tl B))
         Before (if (hd (tl (tl B))) [] Prior)
         Next (if (= Mode "accept") [B | Before] Before)
         [(reverse [B | Before]) | (bf.programs Rest Next)]))
