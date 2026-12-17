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
        Override (if (= Env "") "" (bf.environment Env ""))
        Plan (if (= "" (bf.get Config "unavailable" ""))
                 (bf.launcher-plan Name Override (bf.get Config "default_paths" [])) [])
        [Name (bf.locate Base Config Plan)]))

(define bf.locate
  _ _ [] -> ""
  _ Config ["probe" Command] -> (trap-error (bf.lua-path Config Command) (/. E ""))
  Base Config [Origin Path | Rest] ->
    (let Dir (if (= Origin "caller") (value *bf-caller*) Base)
         Hit (bf.find-path Dir [Path])
         (if (= "" Hit) (bf.locate Base Config Rest) Hit)))

(define bf.probe-text
  Bin Args ->
    (let R (process.run Bin Args (buffer.new 0)
              [[cwd (value *bf-caller*)] [timeout 15000] [stdout-limit 65536] [stderr-limit 65536]])
         (bf.text (buffer.string (process.output-bytes (bf.success R))))))

(define bf.lua-candidate
  _ "" -> ""
  Config Path -> (if (and (= "shen-lua" (bf.probe-text Path ["-e" "(port)"])) (bf.current Config Path))
                     Path ""))

(define bf.lua-path
  Config Command ->
    (let Path (bf.probe-text "sh" ["-c" "command -v c#34;$1c#34;" "sh" Command])
         (if (and (not (= Path "")) (= (pos Path 0) "/")) (bf.lua-candidate Config Path) "")))

(define bf.registry-base
  -> (let Caller (value *bf-caller*)
                File (if (= "" (value *bf-registry*))
                         (bf.find-path Caller (append (fs.getenv "BIFROST_ADAPTERS") ["adapters.json"]))
                         (value *bf-registry*))
                Base (bf.registry File Caller)
                Fields (map (fn bf.effective) (tl (value *bf-adapters*)))
                Updated (set *bf-adapters* [object | Fields])
                Base))

(define bf.ports
  Names -> (map (bf.discover (bf.registry-base)) Names))

\\ Match filepath.Abs for launcher names while retaining symlinks.
(define bf.clean-path
  Root -> Root where (= Root (fs.parent Root))
  Path -> (let Base (bf.clean-path (fs.parent Path))
               Leaf (fs.name Path)
               (cond ((= Leaf "..") (fs.parent Base))
                     ((= Leaf ".") Base)
                     (true (fs.join Base Leaf)))))

\\ Adapter overrides update individual keys inside install and build too.
(define bf.merge-config
  [object | Base] [object | Fields] -> [object | (bf.overlay Base Fields)]
  _ Value -> Value)

(define bf.overlay
  Base [] -> Base
  Base [[Key Value] | Rest] ->
    (let Previous (bf.lookup Key Base [])
         Tail (bf.filter (/. Pair (not (= Key (hd Pair)))) Base)
         (bf.overlay [[Key (bf.merge-config Previous Value)] | Tail] Rest)))

(define bf.effective
  [(@s "_" Name) Data] -> [(cn "_" Name) Data]
  [Name Raw] ->
    (let OS (bf.get (bf.get Raw "os_overrides" []) (bf.registry-platform (value *bf-platform*)) [object])
         Config (bf.merge-config Raw OS)
         Choices (bf.get Config "kernels" [object])
         Keys (map (fn hd) (tl Choices))
         Want (bf.environment "SHEN_KERNEL" "")
         Act (bf.select-kernel (bf.get Config "kernel" "") Keys Want)
         [Name (bf.config-for Act Config Choices Want)]))

(define bf.config-for
  keep Config _ _ -> Config
  unsupported Config _ Want -> [object ["unavailable" Want] ["status" (bf.get Config "status" "?")]]
  merge Config Choices Want ->
    (let Override (bf.get Choices Want [object])
         Base (bf.merge-config Config [object ["kernel" Want]])
         (bf.merge-config Base Override)))

(define bf.config-environment
  -> ["" (bf.environment "XDG_CONFIG_HOME" "") (bf.environment "HOME" "")])
