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

(define bf.export-limits
  [Ms []] -> [[timeout Ms]]
  [Ms Env] -> [[timeout Ms] [environment Env]])

(define bf.export
  Work Ygg File [Name Bin] ->
    (let Dir (bf.scratch (fs.temp-directory Work "shake-"))
         Adapter (bf.get (value *bf-adapters*) Name [])
         Prefix (bf.get Adapter "launcher" [])
         Host (bf.separate " " (append Prefix [Bin]))
         Plan (bf.export-plan Name File Dir Host)
         Limits (bf.export-limits (tl Plan))
         R (process.run Ygg (hd Plan) (buffer.new 0)
              [[stdout-limit 1048576] [stderr-limit 1048576] | Limits])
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

(define bf.parity-file
  Root Source ->
    (let File (bf.resolve Root Source "")
         Bundled (fs.join (fs.parent (value *bf-self*)) Source)
         (if (and (= Source "tests/fib.shen")
                  (= (bf.environment "BIFROST_YGGDRASIL_DIR" "") "")
                  (= (:result.ok false) (fs.exists? File))
                  (= (:result.ok true) (fs.exists? Bundled)))
             Bundled File)))

(define bf.parity
  Work Ports C ->
    (let Caller (value *bf-caller*)
         Root (bf.resolve Caller (bf.environment "BIFROST_YGGDRASIL_DIR" "../yggdrasil") "")
         Ygg (bf.shaker)
         Source (bf.parity-source (json.parse (bf.get C "shake_files" "[c#34;tests/fib.shenc#34;]") []))
         File (if (= Source "") (simple-error "shake_files requires one entry point")
                                (bf.parity-file Root Source))
         Builds (map (bf.repeat-build Work Ygg File) Ports)
         Name (bf.get C "name" "")
         Same (= agree (bf.parity-policy Builds))
         V (if Same "PASS" "FAIL")
         Detail (if Same "kernel and manifests identical, scoped user code equivalent"
                         "Yggdrasil artifacts differ across hosts")
         [[Name (bf.size Name) V (map (/. Ignored V) Ports) Detail] (map (/. Ignored "repeated") Ports)]))

\\ Compatibility with builder-capable Yggdrasil releases.
(define bf.target
  _ [] -> ""
  Name [[Target Name] | _] -> Target
  Name [_ | Xs] -> (bf.target Name Xs))

(define bf.deploy-result
  (:result.ok R) _ -> ["no-tool" skipped false] where (= (process.status R) (:process.exited 3))
  (:result.ok R) Marker ->
    (let Text (bf.text (buffer.string (process.output-bytes R)))
         [Text true (bf.includes (explode Marker) (explode Text))])
    where (process.success? R)
  (:result.ok R) _ ->
    (let Reason (buffer.string (process.error-bytes R))
         [(if (= Reason "") "build/run-failed" Reason) false false])
  (:result.err E) _ -> [(make-string "~A" E) false false])

(define bf.deploy-port
  _ _ _ "" -> ["" skipped false]
  W Ygg C Target ->
    (let Out (bf.scratch (fs.temp-directory W "deploy-"))
         Args (bf.deploy-command (bf.program C) (fs.join Out Target) Target)
         R (process.run Ygg Args (buffer.new 0)
            [[cwd (value *bf-caller*)] [timeout 1200000] [stdout-limit 4194304] [stderr-limit 1048576]])
         (bf.deploy-result R (bf.get C "marker" ""))))

(define bf.deploy-row
  W Ygg C Targets [Name _] ->
    (append (bf.deploy-port W Ygg C (bf.target Name Targets)) [Name]))

(define bf.deploy
  W Ports C ->
    (let Name (bf.get C "name" "")
         Ygg (bf.shaker)
         Rows (map (bf.deploy-row W Ygg C (bf.deploy-targets)) Ports)
         Active (bf.deploy-active Rows)
         Names (map (/. R [(bf.deploy-name R) []]) Active)
         Buckets (map (bf.bucket-text "") (bf.buckets Names Active))
         Marker (json.stringify (bf.get C "marker" "") [])
         Report (bf.deploy-report Rows Marker (bf.separate "; " Buckets))
         [[Name (bf.size Name) | Report] (map (fn hd) Rows)]))
