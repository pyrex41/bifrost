(define bf.lookup
  K [[K X] | _] _ -> X
  K [_ | Xs] D -> (bf.lookup K Xs D)
  _ [] D -> D)

(define bf.get
  [_ | Fields] K D -> (bf.lookup K Fields D)
  _ _ D -> D)

(define bf.read-cases
  Path -> (bf.get (json.parse (read-file-as-string Path) []) "cases" []))

(set *bf-adapters* (json.parse (read-file-as-string "adapters.json") []))

(define bf.starts
  [] _ -> true
  [X | Xs] [X | Ys] -> (bf.starts Xs Ys)
  _ _ -> false)

(define bf.includes
  _ [] -> false
  X Ys -> true where (bf.starts X Ys)
  X [_ | Ys] -> (bf.includes X Ys))

(define bf.strip
  [" " | Xs] -> (bf.strip Xs)
  [X | Xs] -> (bf.strip Xs) where (element? X [(n->string 9) (n->string 13)])
  Xs -> Xs)

(define bf.record
  Rev -> (let Text (reverse (bf.strip Rev))
              Trim (bf.strip Text)
              [(bf.concat Text) (bf.concat Trim)
               (bf.starts (explode "run time:") Trim) false
               (and (bf.starts (explode "(fn ") Trim) (= (hd (reverse Trim)) ")")) false]))

(define bf.lines
  [] Rev -> [(bf.record Rev)]
  [X | Xs] Rev -> [(bf.record Rev) | (bf.lines Xs [])] where (= X (n->string 10))
  [X | Xs] Rev -> (bf.lines Xs [X | Rev]))

(define bf.join
  [] -> ""
  [X] -> X
  [X | Xs] -> (cn X (cn (n->string 10) (bf.join Xs))))

(define bf.text
  S -> (bf.join (bf.normalize (bf.lines (explode S) []))))

(define bf.argv
  [] _ -> []
  ["{expr}" | Rest] C -> [(bf.get C "expr" "") | (bf.argv Rest C)]
  ["{file}" | Rest] C -> [(cn "programs/" (bf.get C "program" "")) | (bf.argv Rest C)]
  [X | Rest] C -> [X | (bf.argv Rest C)])

(define bf.command
  "special-hush" _ _ -> ["eval" "-q" "-l" "hush.shen"]
  "repl-eof" Adapter C -> (bf.command "repl" Adapter C)
  Mode Adapter C -> (bf.argv (tl (bf.get Adapter Mode [])) C))

(define bf.observe
  (:result.err (@p E _)) _ _ _ -> (error "child process failed ~A" (io.error-message E))
  (:result.ok R) Mode C Path ->
    (let Raw (buffer.string (process.output-bytes R))
         Ok (process.success? R)
         (cond ((not Ok) (error "child failed ~A" (buffer.string (process.error-bytes R))))
               ((= Mode "repl-eof") ["" true])
               ((= Mode "special-hush") [(if (= "" (read-file-as-string Path)) "empty" "written") true])
               ((= Mode "version") [Raw (bf.includes (explode (bf.get C "contains" "")) (explode Raw))])
               (true [(bf.text Raw) true]))))

(define bf.run-port
  [Name Bin] C Work ->
    (let Mode (bf.get C "mode" "")
         Path (cn Work (cn "/" (cn Name ".out")))
         Prep (if (= Mode "special-hush")
                 (write-to-file (cn Work "/hush.shen")
                    (cn "(let S (open c#34;" (cn Name ".outc#34; out) (do (pr c#34;helloc#34; S) (close S)))"))) [])
         Args (bf.command Mode (bf.get (value *bf-adapters*) Name []) C)
         R (process.run Bin Args (buffer.new 0)
             [[cwd Work] [timeout 10000] [stdout-limit 65536] [stderr-limit 65536]])
         Pair (bf.observe R Mode C Path)
         Norm (hd Pair)
         Want (bf.get (bf.get C "table" []) Name (if (= Mode "special-hush") missing Norm))
         [Norm false (hd (tl Pair)) true (not (= Want Norm))]))

(define bf.result
  "special-hush" Rows C -> (hd (bf.judge "hush" "" (not (= "" (bf.get C "known_divergence" ""))) Rows))
  _ Rows C -> (hd (bf.judge (bf.get C "expect" "") (bf.get C "golden" "")
                     (not (= "" (bf.get C "known_divergence" ""))) Rows)))

(define bf.image-case
  Ports Work C ->
   (let Name (bf.get C "name" "")
        Rows (map (/. P (bf.run-port P C Work)) Ports)
        Status (bf.result (bf.get C "mode" "") Rows C)
        Print (output "~A ~A~%" Status Name)
        Detail (if (= Status "FAIL") (output "~A~%" Rows) [])
        [Name Status]))

(define bf.require-port
  Bin Token ->
    (let R (process.run Bin ["--version"] (buffer.new 0)
               [[timeout 5000] [stdout-limit 4096] [stderr-limit 4096]])
         Banner (hd (bf.observe R "version" [] ""))
         (if (and (bf.starts (explode "43.7 ") (explode Banner))
                  (bf.includes (explode Token) (explode Banner)))
             true (error "unexpected host ~A for ~A" Banner Token))))

(define bf.image-main
  -> (bf.image-run (tl (value *argv*))))

(define bf.image-run
  [Work Jit Scheme | Only] ->
   (let J (bf.require-port Jit "shen-jit")
        S (bf.require-port Scheme "chez-scheme")
        Ports [["shen-jit" Jit] ["shen-scheme" Scheme]]
        Cases (bf.filter (/. C (and (not (bf.get C "heavy" false))
                     (and (element? "43.7" (bf.get C "kernels" ["43.7"]))
                          (or (= Only []) (element? (bf.get C "name" "") Only))))) (value *bf-corpus*))
        Valid (if (or (= Only []) (= (length Only) (length Cases))) true
                  (simple-error "unknown, repeated or unavailable case"))
        Rows (map (/. C (bf.image-case Ports Work C)) Cases)
        Summary (bf.summary Rows 0 [] [])
        Report (output "Executed ~A cases on two ports~%" (length Rows))
        (if (or (= Rows []) (not (= [] (bf.last Summary)))) (simple-error "matrix failed") done)))

(define bf.filter
  _ [] -> []
  P [X | Xs] -> [X | (bf.filter P Xs)] where (P X)
  P [_ | Xs] -> (bf.filter P Xs))

(define bf.last
  [X] -> X
  [_ | Xs] -> (bf.last Xs))
