(define bf.route
  ["skills" | _] -> skills
  [Verb | _] -> launch where (or (= Verb "run") (or (= Verb "eval") (= Verb "repl")))
  ["impls" | _] -> impls
  ["use" | _] -> use
  ["env" | _] -> env
  ["install" | _] -> install
  ["build" | _] -> build
  ["bench" | _] -> bench
  _ -> matrix)

(define bf.flag-name
  "" -> ""
  S -> (bf.flag-name (tlstr S)) where (= "-" (pos S 0))
  S -> S)

(define bf.takes-value
  _ [] -> false
  X [X | _] -> true
  X [_ | Xs] -> (bf.takes-value X Xs))

(define bf.reorder
  Args Flags Pos -> (bf.order Args Flags Pos []))

\\ The Go launcher historically strips the separator before parsing.
\\ The image keeps it so a filename starting with a dash is still data.
(define bf.order
  [] _ Pos _ -> (reverse Pos)
  ["--" | Xs] _ Pos Marker -> (append (reverse Pos) (append Marker Xs))
  [X | Xs] Flags Pos Marker -> (bf.order Xs Flags [X | Pos] Marker)
    where (or (= X "") (or (= X "-") (not (= "-" (pos X 0)))))
  [X Y | Xs] Flags Pos Marker -> [X Y | (bf.order Xs Flags Pos Marker)]
    where (bf.takes-value (bf.flag-name X) Flags)
  [X | Xs] Flags Pos Marker -> [X | (bf.order Xs Flags Pos Marker)])

(define bf.concat
  [] -> ""
  [S | Rest] -> (cn S (bf.concat Rest)))

(define bf.skill-load
  File true -> (bf.concat ["(do (tc -) " (bf.skill-load File false) " (tc +))"])
  File false -> (bf.concat ["(load " (n->string 34) File (n->string 34) ")"]))

(define bf.skill-check-body
  [[File U]] "reject" Q ->
    (bf.concat ["(trap-error (do " (bf.skill-load File U)
        " (output " Q "~%BIFROST-SKILL-ACCEPTED~%" Q ")) (/. E (output "
        Q "~%BIFROST-SKILL-REJECTED ~A~%" Q " (error-to-string E)))))"])
  [[File U]] _ Q -> (bf.concat [(bf.skill-load File U) " (output " Q "~%BIFROST-SKILL-OK~%" Q "))"])
  [[File U] | More] Mode Q ->
    (bf.concat [(bf.skill-load File U) " " (bf.skill-check-body More Mode Q)]))

(define bf.skill-check
  Rows Mode -> (bf.concat ["(do (tc +) " (bf.skill-check-body Rows Mode (n->string 34))]))

(define bf.after-prefix
  "" S -> [S]
  _ "" -> []
  P S -> (bf.after-prefix (tlstr P) (tlstr S)) where (= (pos P 0) (pos S 0))
  _ _ -> [])

(define bf.type-error
  "" -> false
  S -> true where (cons? (bf.after-prefix "type error" S))
  S -> (bf.type-error (tlstr S)))

(define bf.reject-record
  [] Rest -> Rest
  [Why] Rest -> [[rejected Why] | Rest])

\\ A protocol record occupies a line. A port may echo the expression
\\ containing the markers, or produce both a marker and a failing exit.
(define bf.skill-records
  [] -> []
  ["BIFROST-SKILL-OK" | Rest] -> [ok | (bf.skill-records Rest)]
  ["BIFROST-SKILL-ACCEPTED" | Rest] -> [accepted | (bf.skill-records Rest)]
  ["BIFROST-SKILL-REJECTED" | Rest] -> [[rejected ""] | (bf.skill-records Rest)]
  [Line | Rest] -> (bf.reject-record (bf.after-prefix "BIFROST-SKILL-REJECTED " Line)
                                     (bf.skill-records Rest)))

(define bf.skill-verdict
  Mode [X X | Rest] -> (bf.skill-verdict Mode [X | Rest])
  _ [_ _ | _] -> "ambiguous skill check result"
  "reject" [[rejected Why]] -> "" where (bf.type-error Why)
  "reject" [[rejected Why]] -> (cn "failed, but not with a type error: " Why)
  "reject" [accepted] -> "accepted, but the block is marked <!-- reject -->"
  "reject" _ -> "an earlier block of the file did not load"
  _ [ok] -> ""
  _ _ -> "did not load under (tc +)")

(define bf.skill-result
  _ _ Issue _ -> Issue where (not (= Issue ""))
  Mode Lines _ Success -> (let Why (bf.skill-verdict Mode (bf.skill-records Lines))
                               (if (and (= Why "") (not Success)) "host exited unsuccessfully" Why)))

(define bf.skill-row
  File Line Mode Untyped Why ->
    (bf.concat [(if (= Why "") "PASS " "FAIL ") File ":" (str Line)
                " (" (if Untyped "untyped" Mode) ")" (if (= Why "") "" (cn ": " Why))]))

\\ Select path components here. Each host joins them with native separators.
(define bf.config-parts
  "windows" ["" _ Home] -> [Home "AppData" "Roaming" "bifrost"]
  "windows" [AppData _ _] -> [AppData "bifrost"]
  _ [_ "" Home] -> [Home ".config" "bifrost"]
  _ [_ Xdg _] -> [Xdg "bifrost"])

(define bf.option-spec
  "bifrost bench" -> [
    "benchtime" "string" "500ms" "Go benchmark duration per sample"
    "iterations" "int" "500" "shen-joy VM runs per sample"
    "json" "bool" "false" "emit machine-readable JSON"
    "output" "string" "" "write Markdown report to this path"
    "samples" "int" "10" "independent samples per runtime"]
  "bifrost run" -> [
    "impl" "string" "" "port to use (overrides pin/default)"
    "raw" "bool" "false" "print launcher output verbatim (skip normalisation)"]
  "bifrost repl" -> [
    "impl" "string" "" "port to use (overrides pin/default)"
    "raw" "bool" "false" "print launcher output verbatim (skip normalisation)"]
  "bifrost eval" -> [
    "e" "string" "" "expression to evaluate"
    "expr" "string" "" "expression to evaluate"
    "impl" "string" "" "port to use (overrides pin/default)"
    "raw" "bool" "false" "print launcher output verbatim (skip normalisation)"]
  "bifrost impls" -> [
    "versions" "bool" "false" "probe each available port's kernel version live"]
  "bifrost use" -> [
    "project" "bool" "false" "pin in ./.bifrost-impl instead of the global default"]
  "bifrost install" -> [
    "force" "bool" "false" "reinstall even if present; allow experimental"
    "git" "string" "" "git remote to build from (git-build; for forks)"
    "method" "string" "" "override install method (brew/npm/luarocks/git-build)"
    "ref" "string" "" "git branch/tag to build (git-build)"]
  "bifrost build" -> [
    "run" "bool" "false" "run the artifact after building"
    "target" "string" "" "yggdrasil target (lisp/lua/go/rust/js/julia)"]
  "bifrost skills install" -> [
    "dir" "string" "" "destination for --target raw"
    "dry-run" "bool" "false" "print what would be written"
    "force" "bool" "false" "replace skills that are already installed"
    "project" "string" "" "install into this project instead of $HOME"
    "target" "string" "" "claude, codex, pi, opencode, all or raw"]
  "bifrost skills check" -> [
    "dir" "string" "" "check the skills in this directory instead of the embedded ones"
    "impl" "string" "" "port to use (overrides pin/default)"
    "v" "bool" "false" "print each port's output"]
  "bifrost" -> [
    "heavy" "bool" "false" "include heavy (yggdrasil) cases"
    "impls" "string" "" "comma-separated subset of impls to drive"
    "json" "bool" "false" "emit machine-readable JSON"
    "list" "bool" "false" "list impls + cases and exit"
    "only" "string" "" "run only these cases (comma-separated)"
    "qualify" "bool" "false" "require every selected port to participate in every case"
    "shake" "bool" "false" "diff standalone artifacts per target (deploy-path parity)"
    "suite" "string" "" "run a project's bifrost.suite.json instead of the corpus"])

(define bf.value-options
  [] -> []
  [Name Kind _ _ | More] -> [Name | (bf.value-options More)] where (not (= Kind "bool"))
  [_ _ _ _ | More] -> (bf.value-options More))

(define bf.command-flags
  Name Args -> (bf.parse-options Name Args []))

(define bf.parse-options
  Name Args Marker ->
    (let Spec (bf.option-spec Name)
         Flags (if (= Name "bifrost") Args (bf.order Args (bf.value-options Spec) [] Marker))
         (bf.finish-flags Name Spec (ygg.flags Flags Spec []))))

(define bf.finish-flags
  Name Spec [integer Key Raw Tail Values] ->
    (let Result (bf.read-count Raw)
         (if (= (hd Result) "ok")
             (bf.finish-flags Name Spec
               (ygg.flags Tail Spec [Key (hd (tl Result)) | Values]))
             ["quote" "invalid value " Raw
              (ygg.cat [" for flag -" Key ": " (hd Result) (n->string 10) (ygg.help Name Spec)])]))
  "bifrost bench" Spec [ok Values Files] -> ["ok" (append Values (bf.defaults Spec)) Files]
  Name Spec Result -> (ygg.decoded Name Spec Result))

(define bf.defaults
  [] -> []
  [K _ V _ | More] -> [K V | (bf.defaults More)])

(define bf.option
  _ [] -> ""
  K [K Value | _] -> Value
  K [_ _ | Tail] -> (bf.option K Tail))

\\ Parse counts as decimal digits, least significant first. Never put the
\\ whole integer in a host number. Floating point loses precision above
\\ 2^53 and the native image has a narrower fixnum range.
(define bf.read-count
  (@s "-" Rest) -> (bf.count-base Rest true)
  (@s "+" Rest) -> (bf.count-base Rest false)
  S -> (bf.count-base S false))

(define bf.count-base
  (@s "0" C Rest) Neg -> (bf.digits Rest 16 Neg prefix []) where (element? C ["x" "X"])
  (@s "0" C Rest) Neg -> (bf.digits Rest 2 Neg prefix []) where (element? C ["b" "B"])
  (@s "0" C Rest) Neg -> (bf.digits Rest 8 Neg prefix []) where (element? C ["o" "O"])
  (@s "0" Rest) Neg -> (bf.digits Rest 8 Neg digit [0])
  S Neg -> (bf.digits S 10 Neg start []))

(define bf.digits
  "" _ Neg digit Ds -> (bf.count-result Neg (reverse Ds))
  "" _ _ _ _ -> ["parse error"]
  (@s "_" Rest) Base Neg State Ds ->
    (if (element? State [prefix digit]) (bf.digits Rest Base Neg separator Ds) ["parse error"])
  (@s C Rest) Base Neg _ Ds ->
    (let D (bf.digit (string->n C))
         (if (< D Base)
             (let Next (bf.accumulate Ds Base D)
                  (if (bf.exceeds (reverse Next) "18446744073709551615")
                      ["value out of range"]
                      (bf.digits Rest Base Neg digit Next)))
             ["parse error"])))

(define bf.digit
  N -> (- N 48) where (and (>= N 48) (<= N 57))
  N -> (- N 55) where (and (>= N 65) (<= N 70))
  N -> (- N 87) where (and (>= N 97) (<= N 102))
  _ -> 16)

(define bf.accumulate
  [] _ N -> [N] where (< N 10)
  [] Base N -> (bf.carry [] Base N 0)
  [D | Ds] Base N -> (bf.carry Ds Base (+ (* D Base) N) 0))

(define bf.carry
  Ds Base N C -> (bf.carry Ds Base (- N 10) (+ 1 C)) where (>= N 10)
  [] _ N 0 -> [N]
  Ds Base N C -> [N | (bf.accumulate Ds Base C)])

(define bf.exceeds
  Ds Max -> (bf.digits-above Ds Max false))

(define bf.digits-above
  [] "" Greater -> Greater
  [] _ _ -> false
  _ "" _ -> true
  [D | Ds] (@s C Cs) Greater ->
    (let N (- (string->n C) 48)
         (bf.digits-above Ds Cs (if (= D N) Greater (> D N)))))

(define bf.count-result
  _ [0] -> ["ok" "0"]
  Neg Ds ->
    (let Max (if Neg "9223372036854775808" "9223372036854775807")
         (if (bf.exceeds Ds Max) ["value out of range"]
             ["ok" (cn (if Neg "-" "") (bf.decimal Ds))])))

(define bf.decimal
  [] -> ""
  [D | Ds] -> (cn (n->string (+ 48 D)) (bf.decimal Ds)))
