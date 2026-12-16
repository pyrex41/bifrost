(target "pack.shen")
(insert-before pack.exclude pack.entry)
(define pack.exclude
  Name -> (element? Name ["bifrost-image" "bifrost"]))

(insert-before pack.command pack.launch)
(define pack.command
  Root Caller Args ->
    (do (set *bf-root* Root)
        (bf.image-args [Root Caller (fs.join Root "bifrost") | Args])))

(target "front.shen")
(replace-expressions bf.stop
  (match (shen-jit.exit Code))
  (with (do (pack.clean (value *bf-root*)) (shen-jit.exit Code))))

(target "tools.shen")
(replace-expressions bf.env-command
  (match (value *bf-self*))
  (with (pack.self)))
