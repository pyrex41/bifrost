(define bf.resolve
  _ "" Default -> Default
  _ (@s "/" Path) _ -> (cn "/" Path)
  Base "." _ -> Base
  Base Path _ -> (fs.join Base Path))

(define bf.suite-file
  Dir (@p _ directory) -> []
  Dir (@p Name _) -> (bf.read-cases (fs.join Dir Name)) where (= ".json" (fs.extension Name))
  _ _ -> [])

(define bf.directory
  Dir (:result.ok Entries) -> (mapcan (bf.suite-file Dir) Entries)
  Dir (:result.err E) -> (error "reading ~A failed: ~A" Dir (io.error-message E)))

(define bf.suite-cases
  null "" -> (value *bf-corpus*)
  null Dir -> (bf.directory Dir (fs.entries Dir []))
  [] _ -> []
  [X | Rest] _ -> [X | Rest]
  _ _ -> (simple-error "cases must be an array"))

(define bf.configure
  Work Caller -> (do (set *bf-caller* Caller)
                     (set *bf-registry* "")
                     (set *bf-root* Work)
                     (set *bf-default* Work)
                     (set *bf-programs* (fs.join Work "programs"))
                     (set *bf-name* "")
                     (set *bf-prefixes* [])
                     (set *bf-cases* (value *bf-corpus*))))

(define bf.load-suite
  File ->
   (let Path (bf.resolve (value *bf-caller*) File "")
        Base (fs.parent Path)
        M (json.parse (read-file-as-string Path) [])
        Valid (if (= (hd M) object) true (simple-error "expected suite object"))
        Adapters (set *bf-registry* (bf.resolve Base (bf.get M "adapters" "") ""))
        Root (bf.resolve Base (bf.get M "root" "") Base)
        Dir (bf.resolve Base (bf.get M "cases_dir" "") "")
        Name (bf.get M "name" "")
        (do (set *bf-name* (if (= Name "") (fs.name Base) Name))
            (set *bf-root* Root)
            (set *bf-default* (bf.resolve Base (bf.get M "default_cwd" "") Root))
            (set *bf-programs* (bf.resolve Base (bf.get M "programs_dir" "") Root))
            (set *bf-prefixes* (bf.get M "strip_line_prefixes" []))
            (set *bf-cases* (bf.suite-cases (bf.get M "cases" null) Dir)))))

(define bf.extra
  _ [] -> false
  Line [P | Ps] -> (or (bf.starts (explode P) Line) (bf.extra Line Ps)))

(define bf.find-path
  _ [] -> ""
  Base ["" | Xs] -> (bf.find-path Base Xs)
  Base [Path | Xs] ->
   (let File (bf.resolve Base Path "")
        (if (= (:result.ok true) (fs.exists? File)) (bf.clean-path File) (bf.find-path Base Xs))))

(define bf.registry
  "" Caller -> Caller
  Path _ -> (do (set *bf-adapters* (json.parse (read-file-as-string Path) []))
                (fs.parent Path)))

(define bf.discover
  Base Name ->
   (let Config (bf.get (value *bf-adapters*) Name [])
        Env (bf.get Config "env" "")
        Override (if (= Env "") "" (bf.find-path (value *bf-caller*) (fs.getenv Env)))
        Binary (if (= Override "") (bf.find-path Base (bf.get Config "default_paths" [])) Override)
        [Name Binary]))

(define bf.registry-base
  -> (let Caller (value *bf-caller*)
                File (if (= "" (value *bf-registry*))
                         (bf.find-path Caller (append (fs.getenv "BIFROST_ADAPTERS") ["adapters.json"]))
                         (value *bf-registry*))
                (bf.registry File Caller)))

(define bf.ports
  Names -> (map (bf.discover (bf.registry-base)) Names))

\\ Match filepath.Abs for launcher names while retaining symlinks.
(define bf.clean-path
  "/" -> "/"
  Path -> (let Base (bf.clean-path (fs.parent Path))
               Leaf (fs.name Path)
               (cond ((= Leaf "..") (fs.parent Base))
                     ((= Leaf ".") Base)
                     (true (fs.join Base Leaf)))))
