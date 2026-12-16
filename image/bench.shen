(define bf.bench-options
  ["shen-joy-vs-shen-go" | R] W N I D O J -> (bf.bench-options R W N I D O J)
  ["--json" | R] W N I D O _ -> (bf.bench-options R W N I D O true)
  [(@s "--samples=" V) | R] W _ I D O J -> (bf.bench-options R W V I D O J)
  [(@s "--iterations=" V) | R] W N _ D O J -> (bf.bench-options R W N V D O J)
  [(@s "--benchtime=" V) | R] W N I _ O J -> (bf.bench-options R W N I V O J)
  [(@s "--output=" V) | R] W N I D _ J -> (bf.bench-options R W N I D V J)
  [K V | R] W N I D O J -> (bf.bench-options [(cn K (cn "=" V)) | R] W N I D O J)
    where (element? K ["--samples" "--iterations" "--benchtime" "--output"])
  [Bad | _] _ _ _ _ _ _ -> (bf.usage (cn "bench: invalid argument " Bad))
  [] W N I D O J ->
    (let Count (bf.bench-count N)
         Times (bf.bench-count I)
         Caller (value *bf-caller*)
         JoyDir (fs.join (fs.parent Caller) "shen-joy")
         GoDir (bf.resolve Caller (bf.environment "BIFROST_SHEN_GO_DIR" "") (fs.join (fs.parent Caller) "shen-go"))
         Joy (bf.resolve Caller (bf.environment "BIFROST_SHEN_JOY" "") (bf.joy-bin JoyDir))
         Plan (bf.report.commands (fs.join (fs.parent (value *bf-self*)) "sum-mid.sjk")
                    (fs.join W "sum-mid.sji") (str Count) (str Times) D)
         Text (bf.benchmark Plan Joy JoyDir GoDir Count Times D J)
         Saved (if (= O "") true (write-to-file (bf.resolve Caller O "") Text))
         (pr Text (stoutput))))

(define bf.bench-count
  S -> (let N (trap-error (json.integer [number S]) (/. E 0))
            (if (> N 0) N (bf.usage "bench: samples and iterations must be positive"))))

(define bf.joy-bin
  Dir -> (let Path (bf.find-path Dir ["build/shen-joy" "result/bin/shen-joy"])
              (if (= Path "") "shen-joy" Path)))

(define bf.bench-run
  Bin Args Dir -> (bf.bench-result Bin (process.run Bin Args (buffer.new 0)
    [[cwd Dir] [timeout 180000] [stdout-limit 4194304] [stderr-limit 1048576]
     [environment [["GOTOOLCHAIN" "local"]]]])))

(define bf.bench-result
  _ (:result.ok R) -> (buffer.string (process.output-bytes R)) where (process.success? R)
  Bin (:result.ok R) -> (error "bench: ~A failed ~A" Bin (buffer.string (process.error-bytes R)))
  Bin _ -> (error "bench: could not run ~A" Bin))

(define bf.metadata
  Bin Args -> (trap-error (bf.trim (bf.bench-run Bin Args (value *bf-caller*))) (/. E "unknown")))

(define bf.revision
  Dir -> (let Rev (bf.metadata "git" ["-C" Dir "rev-parse" "HEAD"])
              Status (bf.metadata "git" ["-C" Dir "status" "--porcelain"])
              (cases (or (= Rev "unknown") (= Status "unknown")) "unknown"
                     (= Status "") Rev true (cn Rev "+dirty"))))

(define bf.bench-number
  [number Token] -> (let Checked (json.number Token) N (hd (read-from-string-unprocessed Token))
                         (if (bf.report.positive N) N (simple-error "invalid benchmark sample")))
  N -> N where (bf.report.positive N)
  _ -> (simple-error "missing benchmark number"))

(define bf.joy-samples
  _ _ 0 _ Acc Steps -> [(reverse Acc) Steps]
  Bin Args N I Acc _ ->
    (let Line (json.parse (bf.bench-run Bin Args (value *bf-caller*)) [])
         NS (bf.bench-number (bf.get Line "ns_per_op" []))
         Steps (bf.bench-number (bf.get Line "steps_per_op" []))
         Count (json.integer (bf.get Line "iterations" []))
         (if (bf.report.valid-sample NS Steps Count I)
           (bf.joy-samples Bin Args (- N 1) I [NS | Acc] Steps)
           (simple-error "invalid shen-joy sample"))))

(define bf.fields
  "" "" -> []
  "" Word -> [Word]
  (@s C S) Word -> (if (= Word "") (bf.fields S "") [Word | (bf.fields S "")])
    where (or (= C " ") (= C (n->string 9)))
  (@s C S) Word -> (bf.fields S (cn Word C)))

(define bf.checksum
  [] -> "unknown"
  [[_ (@s "checksum:" S)] | _] -> (bf.trim S)
  [_ | R] -> (bf.checksum R))

(define bf.arch
  "x86_64" -> "amd64"
  "aarch64" -> "arm64"
  S -> S)

(define bf.benchmark
  [Compile Sample Test Inspect] Joy JoyDir GoDir N I D J ->
    (let Caller (value *bf-caller*)
         Built (bf.bench-run Joy Compile Caller)
         Results (bf.joy-samples Joy Sample N I [] 0)
         Lines (bf.md-lines (bf.bench-run "go" Test GoDir))
         Tokens (bf.report.go-samples (map (/. L (bf.fields (hd L) "")) Lines))
         GS (map (/. S (bf.bench-number [number S])) Tokens)
         Valid (if (= (length GS) N) true (simple-error "wrong shen-go sample count"))
         SHA (bf.checksum (bf.md-lines (bf.bench-run Joy Inspect Caller)))
         Arch (bf.metadata "uname" ["-m"])
         OS (value *bf-platform*)
         CPU (if (= OS "darwin") (bf.metadata "sysctl" ["-n" "machdep.cpu.brand_string"]) Arch)
         Platform (bf.concat [OS "/" (bf.arch Arch)])
         Date (bf.metadata "date" ["-u" "+%Y-%m-%dT%H:%M:%SZ"])
         Version (bf.metadata "go" ["version"])
         JR (bf.revision JoyDir)
         GR (bf.revision GoDir)
         (bf.render J [Date CPU Platform JR GR Version SHA (str N) (str I) D] (hd Results) GS (hd (tl Results)))))

(define bf.render
  true [Date CPU Platform JR GR Version SHA N | _] JS GS Steps ->
    (cn (json.stringify [object ["schema" 1] ["generated_utc" Date] ["platform" Platform]
      ["machine" CPU] ["go_version" Version] ["shen_joy_revision" JR] ["shen_go_revision" GR]
      ["image_checksum" SHA] ["workload" "sum-mid(0, 8000) = 32004000"] ["samples" (length JS)]
      ["shen_joy_ns_per_op" JS] ["shen_go_ns_per_op" GS] ["shen_joy_steps_per_op" Steps]] []) (n->string 10))
  false [Date CPU Platform JR GR | Rest] JS GS Steps ->
    (let A (bf.report.stats JS) B (bf.report.stats GS)
         (bf.report.markdown [Date CPU Platform (bf.short JR) (bf.short GR) | Rest]
           (append (bf.numbers A JS) [(bf.round-text Steps)]) (bf.numbers B GS)
           (bf.faster (bf.report.speed (hd A) (hd B))))))

(define bf.short
  S -> (bf.prefix S 12))

(define bf.prefix
  "" _ -> ""
  S 0 -> (if (element? "+" (explode S)) "+dirty" "")
  (@s C Rest) N -> (cn C (bf.prefix Rest (- N 1))))

(define bf.numbers
  Stats Samples -> (append (map (fn bf.round-text) Stats) [(bf.separate ", " (map (fn bf.round-text) Samples))]))

(define bf.nearest
  X -> (let I (shen-jit.truncate X) F (- X I)
            (if (or (> F 0.5) (and (= F 0.5) (= (shen-jit.remainder I 2) 1))) (+ I 1) I)))

(define bf.round-text
  N -> (str (bf.nearest N)))

(define bf.faster
  [Winner Ratio Other] ->
    (let X (bf.nearest (* Ratio 100)) C (shen-jit.remainder X 100)
         (bf.report.comparison Winner (bf.concat [(str (shen-jit.quotient X 100)) "." (if (< C 10) "0" "") (str C)]) Other)))
