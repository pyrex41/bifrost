\\ The process adapter preserves the original bytes and supplies the
\\ trimmed line. Only recognized launcher notices are discarded.
(define bf.jvm-notice
  (@s "NOTE: Picked up " S) -> (bf.jvm-option S)
  (@s "Picked up " S) -> (bf.jvm-option S)
  _ -> false)

(define bf.jvm-option
  (@s "JAVA_TOOL_OPTIONS:" _) -> true
  (@s "_JAVA_OPTIONS:" _) -> true
  (@s "JDK_JAVA_OPTIONS:" _) -> true
  _ -> false)

\\ Optional kernel facilities can signal unavailable support in-band.
(define bf.skip-line
  [] -> false
  [(@s "BIFROST-SKIP:" _) | _] -> true
  [_ | Rest] -> (bf.skip-line Rest))

\\ Line records hold [text trimmed runtime? definition? extra?].
(define bf.clean-lines
  [] Acc -> Acc
  [[_ _ true _ _] | Xs] [[_ ""] | Acc] -> (bf.clean-lines Xs Acc)
  [[_ _ true _ _] | Xs] Acc -> (bf.clean-lines Xs Acc)
  [[_ _ _ true _] | Xs] Acc -> (bf.clean-lines Xs Acc)
  [[_ _ _ _ true] | Xs] Acc -> (bf.clean-lines Xs Acc)
  [[_ "" _ _ _] | Xs] [] -> (bf.clean-lines Xs [])
  [[_ Trim _ _ _] | Xs] Acc -> (bf.clean-lines Xs Acc) where (bf.jvm-notice Trim)
  [[Text Trim _ _ _] | Xs] Acc -> (bf.clean-lines Xs [[Text Trim] | Acc]))

(define bf.drop-echo
  [[_ ""] | Xs] -> (bf.drop-echo Xs)
  [[_ S] X | Xs] -> [X | Xs]
    where (or (= S "0") (or (= S "true") (or (= S "false") (= S "nil"))))
  Xs -> Xs)

(define bf.collapse
  [] Acc -> Acc
  [[_ ""] | Xs] ["" | Acc] -> (bf.collapse Xs ["" | Acc])
  [[S _] | Xs] Acc -> (bf.collapse Xs [S | Acc]))

(define bf.normalize
  Lines -> (bf.collapse (bf.drop-echo (bf.clean-lines Lines [])) []))
