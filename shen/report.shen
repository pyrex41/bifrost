\\ Pure benchmark policy.  The native host owns clocks and process execution.
\\ This module owns sample ordering, robust summary statistics and comparison.

(define bf.report.insert
  X [] -> [X]
  X [Y | Ys] -> [X Y | Ys] where (<= X Y)
  X [Y | Ys] -> [Y | (bf.report.insert X Ys)])

(define bf.report.sort
  [] -> []
  [X | Xs] -> (bf.report.insert X (bf.report.sort Xs)))

(define bf.report.median
  [] -> 0
  Xs -> (bf.report.median-sorted (bf.report.sort Xs)))

(define bf.report.median-sorted
  [X] -> X
  [X Y] -> (/ (+ X Y) 2)
  [_ | Xs] -> (bf.report.median-sorted (bf.report.drop-last Xs)))

(define bf.report.drop-last
  [_] -> []
  [X | Xs] -> [X | (bf.report.drop-last Xs)])

(define bf.report.minmax
  [] -> [0 0]
  [X | Xs] -> (bf.report.minmax-h X X Xs))

(define bf.report.minmax-h
  Lo Hi [] -> [Lo Hi]
  Lo Hi [X | Xs] -> (bf.report.minmax-h (if (< X Lo) X Lo)
                                         (if (> X Hi) X Hi) Xs))

(define bf.report.stats
  Xs -> [(bf.report.median Xs) | (bf.report.minmax Xs)])

(define bf.report.ratio
  A B -> (if (= B 0) 0 (/ A B)))
