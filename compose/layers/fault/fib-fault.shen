\\ Deliberately wrong fixture. Bifrost must report this as a divergence.
(target "fib.shen")
(replace-rule fib
  (match 0 -> 0)
  (with 0 -> 1))
