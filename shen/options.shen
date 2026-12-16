

\\ Primitive-only membership for option values and global-name validation.
(define ygg.member
  _ [] -> false
  C [C | _] -> true
  C [_ | Cs] -> (ygg.member C Cs))

\\ Keep the schema in help order. The only interpolation delegated to
\\ the host is quoting a rejected boolean in its diagnostic convention.
(define ygg.decoded
  _ _ [ok | Values] -> ["ok" | Values]
  Mode Spec [bad Message] ->
    ["error" (ygg.cat [Message (ygg.help Mode Spec)])]
  Mode Spec [invalid Name Value] ->
    ["quote" "invalid boolean value " Value
      (ygg.cat [" for -" Name ": parse error" (n->string 10) (ygg.help Mode Spec)])])
(define ygg.help
  Mode Spec -> (ygg.cat ["Usage of " Mode ":" (n->string 10) (ygg.help-flags Spec)]))

(define ygg.help-flags
  [K "int" Default Help | Rest] ->
    (ygg.cat ["  -" K " int" (n->string 10) "    " (n->string 9) Help " (default " Default ")"
              (n->string 10) (ygg.help-flags Rest)])
  ["v" "bool" _ Help | Rest] ->
    (ygg.cat ["  -v" (n->string 9) Help (n->string 10) (ygg.help-flags Rest)])
  [] -> ""
  [Name Kind Default Help | Tail] ->
    (ygg.cat ["  -" Name (if (= Kind "string") " string" "")
              (n->string 10) "    " (n->string 9) Help
              (if (or (= Kind "bool") (= Default "")) ""
                  (ygg.cat [" (default " (n->string 34) Default (n->string 34) ")"]))
              (n->string 10) (ygg.help-flags Tail)]))

(define ygg.bad
  Reason Name -> [bad (ygg.cat [Reason Name (n->string 10)])])

(define ygg.unknown-flag
  "h" -> [bad ""]
  "help" -> [bad ""]
  Name -> (ygg.bad "flag provided but not defined: -" Name))

(define ygg.before-equals
  "" -> ""
  S -> "" where (= (pos S 0) "=")
  S -> (cn (pos S 0) (ygg.before-equals (tlstr S))))

(define ygg.flags
  [] Spec Values -> (ygg.fields Spec Values [])
  ["--" | Tail] Spec Values -> (ygg.fields Spec Values Tail)
  [X | Xs] Spec Values -> (ygg.fields Spec Values [X | Xs])
    where (or (= X "") (or (= X "-") (if (= "-" (pos X 0)) false true)))
  [X | Xs] Spec Values ->
    (let Body (tlstr X)
         Key (if (= "-" (pos Body 0)) (tlstr Body) Body)
         (if (or (= (pos Key 0) "-") (= (pos Key 0) "="))
             (ygg.bad "bad flag syntax: " X)
             (ygg.find-flag Key Xs Spec Values Spec))))

\\ Match the bounded schema names without copying a long option value.
(define ygg.find-flag
  K _ _ _ [] -> (ygg.unknown-flag (ygg.before-equals K))
  K Xs Spec Vs [K Kind _ _ | _] -> (ygg.take-flag Kind K [] Xs Spec Vs)
  K Xs Spec Vs [Name Kind _ _ | Tail] ->
    (let S (ygg.suffix Name K)
         (if (if (= S "") false (= (pos S 0) "="))
             (ygg.take-flag Kind Name [(tlstr S)] Xs Spec Vs)
             (ygg.find-flag K Xs Spec Vs Tail))))

(define ygg.take-flag
  "int" K [] [V | Rest] Spec Vs -> [integer K V Rest Vs]
  "int" K [V] Rest Spec Vs -> [integer K V Rest Vs]
  "string" "e" [] [V | Rest] Spec Vs -> (ygg.flags Rest Spec ["expr" V | Vs])
  "string" "e" [V] Rest Spec Vs -> (ygg.flags Rest Spec ["expr" V | Vs])
  "string" K [] [V | Rest] Spec Vs -> (ygg.flags Rest Spec [K V | Vs])
  "string" K [V] Rest Spec Vs -> (ygg.flags Rest Spec [K V | Vs])
  "bool" K [] Rest Spec Vs -> (ygg.flags Rest Spec [K "true" | Vs])
  "bool" K [V] Rest Spec Vs -> (ygg.flags Rest Spec [K "true" | Vs])
    where (ygg.member V ["1" "t" "T" "true" "True" "TRUE"])
  "bool" K [V] Rest Spec Vs -> (ygg.flags Rest Spec [K "false" | Vs])
    where (ygg.member V ["0" "f" "F" "false" "False" "FALSE"])
  "bool" K [V] _ _ _ -> [invalid K V]
  _ K _ _ _ _ -> (ygg.bad "flag needs an argument: -" K))
(define ygg.fields
  _ Values Args -> [ok Values Args])

(define ygg.suffix
  "" S -> S
  _ "" -> ""
  P S -> (ygg.suffix (tlstr P) (tlstr S)) where (= (pos P 0) (pos S 0))
  _ _ -> "")

\\ Assemble external driver expressions using data literals. Protect the
\\ reader's c#N; character syntax as well as embedded double quotes.
(define ygg.cat
  [] -> ""
  [S | Ss] -> (cn S (ygg.cat Ss)))
