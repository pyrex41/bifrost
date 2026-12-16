(target "bench.shen")
(replace-expressions bf.bench-number
  (match (read-from-string Token))
  (with (read-from-string-unprocessed Token)))
