\\ fib.shen -- naive recursion; (fib 20) = 6765
(define fib
  0 -> 0
  1 -> 1
  N -> (do (set *bifrost-trace-count*
                (+ (trap-error (value *bifrost-trace-count*)
                               (/. E 0)) 1))
            (+ (fib (- N 1)) (fib (- N 2)))))

(do (print (fib 20)) (nl))
