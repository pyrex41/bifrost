\\ Count recursive calls while preserving fib's returned value.
(target "fib.shen")
(replace-expressions fib
  (match (+ (fib (- N 1)) (fib (- N 2))))
  (with (do (set *bifrost-trace-count*
                (+ (trap-error (value *bifrost-trace-count*)
                               (/. E 0)) 1))
            (original-expression))))
