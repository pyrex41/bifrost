\\ Observation = [normalized timeout? ok? marker-found? moved-bucket?].
\\ Skips are absent. Preserve the order of the active ports.
(define bf.same
  _ [] -> true
  X [[X | _] | Rest] -> (bf.same X Rest)
  _ _ -> false)

(define bf.any-timeout
  [] -> false
  [[_ true | _] | _] -> true
  [_ | Rest] -> (bf.any-timeout Rest))

(define bf.policy
  "hush" true _ -> pinned
  "hush" false Rows -> (bf.policy "agreement" false Rows)
  "agreement" _ Rows -> timeout where (bf.any-timeout Rows)
  "agreement" Known [[X | _] | Rest] ->
    (if (bf.same X Rest) agree (if Known pinned mismatch))
  "marker" _ _ -> marker
  "output" _ _ -> golden
  "version" _ _ -> version
  "clean-exit" _ _ -> clean
  "divergence-table" _ _ -> documented
  _ _ _ -> unknown)

(define bf.status
  timeout _ [_ Timed | _] -> (if Timed "FAIL" "PASS")
  marker _ [_ Timed _ Found _] -> (if (or Timed (not Found)) "FAIL" "PASS")
  golden G [X Timed | _] -> (if (or Timed (not (= X G))) "FAIL" "PASS")
  agree _ [_ _ _ Found Moved] -> (if (and Found (not Moved)) "PASS" "FAIL")
  pinned _ [_ _ _ _ Moved] -> (if Moved "FAIL" "DIVERGE")
  documented _ _ -> "DIVERGE"
  Mode _ [_ _ Ok | _] -> (if Ok "PASS" "FAIL") where (or (= Mode clean) (= Mode version))
  _ _ _ -> "FAIL")

(define bf.cells
  _ _ [] -> []
  Mode G [Row | Rows] -> [(bf.status Mode G Row) | (bf.cells Mode G Rows)])

(define bf.verdict
  [] -> "PASS"
  ["FAIL" | _] -> "FAIL"
  ["DIVERGE" | Xs] -> (if (element? "FAIL" Xs) "FAIL" "DIVERGE")
  [_ | Xs] -> (bf.verdict Xs))

(define bf.judge
  _ _ _ [] -> ["PASS" skipped []]
  Expect Golden Known Rows ->
    (let Mode (bf.policy Expect Known Rows)
         Cells (bf.cells Mode Golden Rows)
         [(bf.verdict Cells) Mode Cells]))
