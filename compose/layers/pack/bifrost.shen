(target "pack.shen")
(insert-before pack.executable pack.unpack)
(define pack.executable
  Path -> (element? (fs.name Path) ["bifrost-image" "bifrost"]))

(insert-before pack.command pack.launch)
(define pack.command
  Root Caller Args ->
    [(fs.join Root "bifrost-image") Root Caller (fs.join Root "bifrost") | Args])
