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
