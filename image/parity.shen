\\ Keep each build in a fresh directory. Read the results as data only.
(define bf.environment
  Name Default -> (let Values (fs.getenv Name)
    (if (or (= Values []) (= (hd Values) "")) Default (hd Values))))

(define bf.scratch
  (:result.ok Dir) -> Dir
  (:result.err Error) -> (simple-error (io.error-message Error)))

(define bf.output-file
  Dir Name -> (let Path (fs.join Dir Name)
                   Data (read-file-as-string Path)
                   (if (= Data "") (error "empty artifact ~A" Path) Data)))

(define bf.user-code
  [Name Data] ->
    (let Forms (bf.parse (explode Data))
         (if (or (= Forms []) (not (bf.forms Forms)))
             (error "malformed user artifact ~A" Name)
             [Name (bf.scope-body Forms [])])))

(define bf.artifacts
  Dir ->
    (let Kernel (bf.output-file Dir "kernel.kl")
         Manifest (bf.output-file Dir "yggdrasil.manifest")
         Report (bf.output-file Dir "yggdrasil.manifest.txt")
         Users (bf.users (bf.parse (explode Manifest)) [])
         (if (= Users []) (simple-error "missing or invalid user records")
             [Kernel Manifest Report (map (/. Name [Name (bf.output-file Dir Name)]) Users)])))

(define bf.export-ok
  (:result.err E) Name -> (error "cannot run Yggdrasil on ~A: ~A" Name E)
  (:result.ok R) Name -> (if (process.success? R) true
    (error "Yggdrasil failed on ~A: ~A" Name (buffer.string (process.error-bytes R)))))

(define bf.export
  Work Ygg File [Name Bin] ->
    (let Dir (bf.scratch (fs.temp-directory Work "shake-"))
         R (process.run Ygg ["shake" File Dir "--host" Bin] (buffer.new 0)
              [[timeout 120000] [stdout-limit 1048576] [stderr-limit 1048576]])
         Ok (bf.export-ok R Name)
         (bf.artifacts Dir)))

(define bf.repeat-build
  Work Ygg File Port ->
    (let First (bf.export Work Ygg File Port)
         Second (bf.export Work Ygg File Port)
         (if (= First Second) (bf.scoped First)
             (error "non-deterministic export from ~A" (hd Port)))))

(define bf.scoped
  [Kernel Manifest Report Users] ->
    [Kernel Manifest Report (map (fn bf.user-code) Users)])

(define bf.identical
  _ [] -> true
  X [X | Xs] -> (bf.identical X Xs)
  _ _ -> false)

(define bf.parity
  Work Ports C ->
    (let Caller (value *bf-caller*)
         Root (bf.resolve Caller (bf.environment "BIFROST_YGGDRASIL_DIR" "../yggdrasil") "")
         Path (bf.environment "BIFROST_YGGDRASIL_BIN" (bf.environment "YGGDRASIL_BIN" ""))
         Ygg (bf.find-path Caller [Path (fs.join Root ".bin/yggdrasil") (fs.join Root "yggdrasil")])
         Found (if (= Ygg "") (simple-error "missing Yggdrasil launcher") true)
         File (bf.resolve Root (hd (json.parse (bf.get C "shake_files" "[]") [])) "")
         Builds (map (bf.repeat-build Work Ygg File) Ports)
         Name (bf.get C "name" "")
         Same (bf.identical (hd Builds) (tl Builds))
         V (if Same "PASS" "FAIL")
         Detail (if Same "kernel and manifests identical, scoped user code equivalent"
                         "Yggdrasil artifacts differ across hosts")
         [[Name (bf.size Name) V (map (/. Ignored V) Ports) Detail] (map (/. Ignored "repeated") Ports)]))
