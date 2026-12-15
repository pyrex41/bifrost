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
