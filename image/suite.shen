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
        Adapters (if (= "" (bf.get M "adapters" "")) true (simple-error "custom adapters require the full CLI"))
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
