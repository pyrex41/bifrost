(set *bf-languages*
  [["shen-cl" "Common Lisp"]
   ["shen-go" "Go"]
   ["shen-erl" "Erlang"]
   ["shen-rust" "Rust"]
   ["shen-lua" "Lua"]
   ["ShenScript" "JavaScript"]
   ["shen-julia" "Julia"]
   ["shen-swift" "Swift"]
   ["shen-truffle" "Java"]
   ["shen-c" "C"]])

(define bf.select-ports
  Names -> (let Ports (bf.filter (/. Name (element? Name Names)) (bf.adapter-names))
                (if (and (> (length Ports) 1) (= (length Ports) (length Names)))
                    Ports (simple-error "image requires distinct supported ports"))))

(define bf.probe
  [Name ""] -> (error "launcher missing for ~A" Name)
  ["shen-scheme" Bin] -> (bf.require-port Bin "chez-scheme")
  ["shen-jit" Bin] -> (bf.require-port Bin "shen-jit")
  ["shen-joy" _] -> (simple-error "shen-joy is a bounded image target, use bench")
  ["shen-wasm" Bin] ->
    (let R (process.run Bin ["eval" "(cn (version) (implementation))"] (buffer.new 0)
                   [[timeout 10000] [stdout-limit 4096] [stderr-limit 4096]])
         Text (bf.trim (buffer.string (process.output-bytes (bf.success R))))
         (if (bf.starts (explode "c#34;43.7Self-Hosted Shen 43.7 -> WasmGC ") (explode Text))
             true (error "unexpected host ~A for shen-wasm" Text)))
  [Name Bin] ->
    (let Adapter (bf.get (value *bf-adapters*) Name [])
         Case [object ["expr" "(make-string c#34;~A~Ac#34; (version) (language))"]]
         Cmd (bf.front-command Adapter Bin (bf.get Adapter "eval" []) Case)
         R (process.run (hd Cmd) (tl Cmd) (buffer.new 0)
                        [[timeout 30000] [stdout-limit 4096] [stderr-limit 4096]])
         Text (bf.trim (buffer.string (process.output-bytes (bf.success R))))
         Expected (cn (bf.environment "SHEN_KERNEL" "43.7") (bf.lookup Name (value *bf-languages*) "unsupported"))
         (if (= (bf.unquote (explode Text) Text) Expected) true (error "unexpected host ~A for ~A" Text Name))))

(define bf.literal-body
  "" -> ""
  (@s "c#" X) -> (bf.concat ["c" "#99;#" (bf.literal-body X)])
  (@s C X) -> (bf.concat ["c" "#34;" (bf.literal-body X)]) where (= C (n->string 34))
  (@s C X) -> (cn C (bf.literal-body X)))

(define bf.substitute
  "" _ -> ""
  (@s "{literal}" X) C -> (let File (bf.program C)
                             (cn (bf.quoted (bf.literal-body File)) (bf.substitute X C)))
  (@s Ch X) C -> (cn Ch (bf.substitute X C)))

(define bf.program
  C -> (bf.resolve (value *bf-programs*) (bf.get C "program" "") ""))

(define bf.remove-end
  [] Rest -> (bf.concat (reverse Rest))
  [X | Xs] [X | Ys] -> (bf.remove-end Xs Ys)
  _ _ -> (simple-error "missing script completion marker"))

(define bf.unquote
  [Q | Xs] Raw -> (bf.unquote-end Q (reverse Xs) Raw) where (= Q (n->string 34))
  _ Raw -> Raw)

(define bf.unquote-end
  Q [Q | Rest] _ -> (bf.concat (reverse Rest))
  Q [NL Q | Rest] _ -> (bf.concat (reverse Rest)) where (= NL (n->string 10))
  _ _ Raw -> Raw)

(define bf.decode
  "script" Adapter Raw -> (bf.remove-end (reverse (explode "bifrost.endc#10;")) (reverse (explode Raw)))
      where (not (= [] (bf.get Adapter "matrix_script" [])))
  "eval" Adapter Raw -> (bf.unquote (explode Raw) Raw) where (bf.get Adapter "quoted_eval" false)
  _ _ Raw -> Raw)

(define bf.before
  "" S -> (not (= S ""))
  _ "" -> false
  (@s C X) (@s C Y) -> (bf.before X Y)
  X Y -> (< (string->n X) (string->n Y)))

(define bf.ordered
  X [] -> [X]
  X [Y | Ys] -> [X Y | Ys] where (bf.before X Y)
  X [Y | Ys] -> [Y | (bf.ordered X Ys)])

(define bf.bucket
  V N [] -> [[V [N]]]
  V N [[V Names] | Rest] -> [[V (bf.ordered N Names)] | Rest]
  V N [[W Names] | Rest] -> [[V [N]] [W Names] | Rest] where (bf.before V W)
  V N [B | Rest] -> [B | (bf.bucket V N Rest)])

(define bf.buckets
  [] [] -> []
  [[Name _] | Ps] [[V | _] | Rs] -> (bf.bucket V Name (bf.buckets Ps Rs)))

(define bf.separate
  _ [] -> ""
  _ [S] -> S
  Sep [S | Ss] -> (cn S (cn Sep (bf.separate Sep Ss))))

(define bf.bucket-text
  Mode [Value Names] -> (bf.concat [(bf.show-value Mode Value) " <- " (bf.separate "," Names)]))

(define bf.skip-line
  [] -> false
  [[_ (@s "BIFROST-SKIP:" _) | _] | _] -> true
  [_ | Rest] -> (bf.skip-line Rest))

(define bf.participated
  [_ _ skipped | _] -> false
  _ -> true)

(define bf.active-ports
  [] [] -> []
  [_ | Ps] [[_ _ skipped | _] | Rest] -> (bf.active-ports Ps Rest)
  [P | Ps] [_ | Rest] -> [P | (bf.active-ports Ps Rest)])

(define bf.restore-skips
  [] [] -> []
  [[_ _ skipped | _] | Rest] Cells -> ["SKIP" | (bf.restore-skips Rest Cells)]
  [_ | Rest] [S | Ss] -> [S | (bf.restore-skips Rest Ss)])
