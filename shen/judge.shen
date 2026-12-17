\\ Observation = [normalized timeout? ok? marker-found? table-value-or-[]].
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

(define bf.verdict
  [] -> "PASS"
  ["FAIL" | _] -> "FAIL"
  ["DIVERGE" | Xs] -> (if (element? "FAIL" Xs) "FAIL" "DIVERGE")
  [_ | Xs] -> (bf.verdict Xs))

(define bf.moved
  _ false _ -> false
  "hush" true [_ _ _ _ []] -> true
  _ true [_ _ _ _ []] -> false
  _ true [X _ _ _ Want] -> (not (= X Want))
  _ _ _ -> false)

(define bf.prepare-row
  E K [X T Ok Found Want] -> [X T Ok Found (bf.moved E K [X T Ok Found Want])]
  _ _ Row -> Row)

(define bf.cells
  _ _ _ _ [] -> []
  Mode G E K [Row | Rows] -> [(bf.status Mode G (bf.prepare-row E K Row)) | (bf.cells Mode G E K Rows)])

(define bf.judge
  _ _ _ [] -> ["PASS" skipped []]
  Expect Golden Known Rows ->
    (let Mode (bf.policy Expect Known Rows)
         Cells (bf.cells Mode Golden Expect Known Rows)
         [(bf.verdict Cells) Mode Cells]))

(define bf.separate
  _ [] -> ""
  _ [S] -> S
  Sep [S | Ss] -> (cn S (cn Sep (bf.separate Sep Ss))))

\\ Native adapters supply quoted values to preserve their byte escaping.
(define bf.problem
  golden [N X _] -> (bf.concat [N "=" X])
  pinned [N X W] -> (bf.concat [N "=" X " (table " W ")"])
  agree [N X W] -> (bf.concat [N "=" X " left documented bucket " W "; "])
  _ [N _ _] -> N)

(define bf.problems
  _ _ _ [] [] [] -> []
  Mode E K [Row | Rows] [Label | Labels] [Cell | Cells] ->
    (let Rest (bf.problems Mode E K Rows Labels Cells)
         Include (if (or (= Mode agree) (= Mode pinned)) (bf.moved E K Row) (= Cell "FAIL"))
         (if Include [(bf.problem Mode Label) | Rest] Rest)))

(define bf.known-detail
  Why Buckets -> (bf.concat ["KNOWN DIVERGENCE [" Why "]: " Buckets]))

(define bf.hush-detail
  V "" Buckets -> (cn "disagreement under -q/*hush* file write: " Buckets) where (= V "FAIL")
  _ "" Buckets -> Buckets
  _ Why Buckets -> (bf.known-detail Why Buckets))

(define bf.marker-note
  [[_ _ _ true _] | _] _ -> ""
  _ Marker -> (bf.concat ["ports AGREE but marker " Marker " absent (suite did not report success on any port)"]))

(define bf.diagnose
  [_ skipped _] _ _ _ _ -> "SKIPPED: every implementation reported an unavailable capability (exit 3)"
  [V _ _] ["hush" Why | _] _ _ Buckets -> (bf.hush-detail V Why Buckets)
  ["PASS" _ _] _ _ _ _ -> ""
  [_ Mode Cells] [E Why Marker Golden Contains Doc] Rows Labels Buckets ->
    (let Issues (bf.problems Mode E (not (= Why "")) Rows Labels Cells)
         Names (bf.separate ", " Issues)
         (cond
           ((= Mode timeout) (cn "timeout on: " Names))
           ((= Mode marker) (bf.concat ["marker " Marker " missing on: " Names]))
           ((= Mode golden) (bf.concat ["golden=" Golden "; mismatches: " Names]))
           ((= Mode agree) (cn (bf.marker-note Rows Marker) (bf.concat Issues)))
           ((= Mode pinned)
             (cn (if (= Issues []) "" (bf.concat ["left documented bucket: " Names "; "]))
                 (bf.known-detail Why Buckets)))
           ((= Mode mismatch) Buckets)
           ((= Mode version) (cn "version must contain " Contains))
           ((= Mode clean) "REPL did not exit cleanly on EOF (hang/timeout)")
           ((= Mode documented) Doc)
           (true (cn "unknown expect " E)))))
