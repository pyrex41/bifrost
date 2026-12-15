\\ Line records hold [text trimmed runtime? jvm? definition? extra?].
\\ The host uses byte-preserving string primitives even for malformed UTF-8.
(define bf.clean-lines
  [] Acc -> Acc
  [[_ _ true _ _ _] | Xs] [[_ ""] | Acc] -> (bf.clean-lines Xs Acc)
  [[_ _ true _ _ _] | Xs] Acc -> (bf.clean-lines Xs Acc)
  [[_ _ _ true _ _] | Xs] Acc -> (bf.clean-lines Xs Acc)
  [[_ _ _ _ true _] | Xs] Acc -> (bf.clean-lines Xs Acc)
  [[_ _ _ _ _ true] | Xs] Acc -> (bf.clean-lines Xs Acc)
  [[_ "" _ _ _ _] | Xs] [] -> (bf.clean-lines Xs [])
  [[Text Trim _ _ _ _] | Xs] Acc -> (bf.clean-lines Xs [[Text Trim] | Acc]))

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
