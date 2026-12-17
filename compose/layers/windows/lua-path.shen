(target "suite.shen")

\\ Read the wide environment from either entry point before changing roots.
(replace-expressions bf.configure
  (match (set *bf-caller* Caller))
  (with (let Env (json.parse (read-file-as-string (fs.join Work "environment.json")) [])
             (do (set *bf-windows-path* (hd Env))
                 (set *bf-windows-config* (tl Env))
                 (set *bf-caller* Caller)))))

(override bf.config-environment)
(define bf.config-environment
  -> (let Vars (value *bf-windows-config*) [(hd Vars) "" (hd (tl Vars))]))

\\ Only inspect absolute Windows PATH entries. Ignore relative and empty
\\ entries so a caller's directory cannot supply an implicit launcher.
(insert-before bf.drive-rooted bf.lua-path)
(define bf.drive-rooted
  (@s _ ":" C _) -> (element? C ["/" (n->string 92)])
  _ -> false)

(insert-before bf.windows-entry bf.lua-path)
(define bf.windows-entry
  Dir File -> (let Path (fs.join Dir File)
                   (if (= (:result.ok true) (fs.exists? Path)) Path ""))
              where (bf.drive-rooted Dir)
  _ _ -> "")

(insert-before bf.windows-search bf.lua-path)
(define bf.windows-search
  "" Dir File -> (bf.windows-entry Dir File)
  (@s ";" Rest) Dir File ->
    (let Hit (bf.windows-entry Dir File)
         (if (= "" Hit) (bf.windows-search Rest "" File) Hit))
  (@s C Rest) Dir File -> (bf.windows-search Rest (cn Dir C) File))

\\ Windows native executables can be launched directly without sh or cmd.
(override bf.lua-path)
(define bf.lua-path
  Config Command ->
    (bf.lua-candidate Config (bf.windows-search (value *bf-windows-path*) "" (cn Command ".exe"))))
