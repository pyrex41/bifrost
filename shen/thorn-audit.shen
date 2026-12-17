\\ Adapted from PR 28's tests/bench/thorn_compile.py. Keep each proof,
\\ and let search errors propagate instead of reporting an unproved goal.
(set bifrost.query 0)
(define bifrost.strict X _ -> X)
(let Body (ps <-kb)
     Trap (intern "trap-error")
     File [cn "proof-" [str [set bifrost.query [+ 1 [value bifrost.query]]]]]
     (if (and (= 1 (occurrences Trap Body)) (= 1 (occurrences "prf.txt" Body)))
         (eval-kl (subst bifrost.strict Trap (subst File "prf.txt" Body)))
         (error "unexpected THORN query definition")))
