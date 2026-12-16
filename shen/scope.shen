\\ Treat tokens as opaque strings. Only bound references become numbers,
\\ so a free user symbol can never collide with a canonical name.
(define bf.scope-id
  X [] _ -> X
  X [X | _] N -> N
  X [_ | Tail] N -> (bf.scope-id X Tail (+ N 1)))

(define bf.scope-body
  [] _ -> []
  [X | Xs] Env -> [(bf.scope X Env) | (bf.scope-body Xs Env)])

(define bf.scope
  ["defun" Name Params Body] _ ->
    ["defun" Name (length Params) (bf.scope Body Params)]
    where (or (= Params []) (cons? Params))
  ["let" Name Value Body] Env ->
    ["let" (bf.scope Value Env) (bf.scope Body [Name | Env])]
  ["lambda" Name Body] Env ->
    ["lambda" (bf.scope Body [Name | Env])]
  ["quote" Data] _ -> ["quote" Data]
  [] _ -> []
  [X | Xs] Env -> (bf.scope-body [X | Xs] Env)
  X Env -> (bf.scope-id X Env 0))

\\ Parse generated KL as inert data. A stack holds each enclosing list
\\ in reverse order. An empty result means no complete program.
(define bf.parse
  Chars -> (bf.scan Chars "" false [] []))

(define bf.token
  "" Acc -> Acc
  S Acc -> [S | Acc])

(define bf.space
  C -> (element? (string->n C)
       [9 10 11 12 13 32 133 160 5760 8192 8193 8194 8195 8196 8197 8198 8199 8200 8201 8202 8232 8233 8239 8287 12288]))

(define bf.scan
  [] S false Acc [] -> (reverse (bf.token S Acc))
  [] _ _ _ _ -> []
  [C | Cs] S true Acc Stack -> (bf.scan Cs "" false [(cn S C) | Acc] Stack) where (= C (n->string 34))
  [C | Cs] S true Acc Stack -> (bf.scan Cs (cn S C) true Acc Stack)
  ["(" | Cs] S false Acc Stack -> (bf.scan Cs "" false [] [(bf.token S Acc) | Stack])
  [")" | Cs] S false Acc [Outer | Stack] -> (bf.scan Cs "" false [(reverse (bf.token S Acc)) | Outer] Stack)
  [")" | _] _ false _ [] -> []
  [C | Cs] S false Acc Stack -> (bf.scan Cs C true (bf.token S Acc) Stack) where (= C (n->string 34))
  [C | Cs] S false Acc Stack -> (bf.scan Cs "" false (bf.token S Acc) Stack) where (bf.space C)
  [C | Cs] S false Acc Stack -> (bf.scan Cs (cn S C) false Acc Stack))

(define bf.forms
  [] -> true
  [[_ | _] | Xs] -> (bf.forms Xs)
  _ -> false)

(define bf.users
  [] Acc -> (reverse Acc)
  [[Tag] | _] _ -> [] where (= Tag (bf.quoted "user"))
  [[Tag | Items] | Xs] Acc -> (bf.user-items Items Xs Acc) where (= Tag (bf.quoted "user"))
  [_ | Xs] Acc -> (bf.users Xs Acc))

(define bf.quoted
  S -> (cn (n->string 34) (cn S (n->string 34))))

(define bf.user-items
  [] Xs Acc -> (bf.users Xs Acc)
  [Item | Rest] Xs Acc -> (bf.user-name (tlstr Item) "" Rest Xs Acc)
    where (and (string? Item) (= (pos Item 0) (n->string 34)))
  _ _ _ -> [])

(define bf.user-name
  S Name Rest Xs Acc -> (bf.user-items Rest Xs [Name | Acc])
    where (and (= S (n->string 34))
           (and (not (= Name "kernel.kl")) (and (not (element? Name Acc)) (bf.kl-name Name))))
  "" _ _ _ _ -> []
  S _ _ _ _ -> [] where (element? (string->n S) [0 34 47 92])
  S Name Rest Xs Acc -> (bf.user-name (tlstr S) (cn Name (pos S 0)) Rest Xs Acc))

(define bf.kl-name
  ".kl" -> true
  "" -> false
  S -> (bf.kl-name (tlstr S)))
