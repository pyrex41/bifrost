\\ Pure benchmark policy.  The native host owns clocks and process execution.
\\ This module owns sample ordering, robust summary statistics and comparison.

(define bf.report.insert
  X [] -> [X]
  X [Y | Ys] -> [X Y | Ys] where (<= X Y)
  X [Y | Ys] -> [Y | (bf.report.insert X Ys)])

(define bf.report.sort
  [] -> []
  [X | Xs] -> (bf.report.insert X (bf.report.sort Xs)))

(define bf.report.median
  [] -> 0
  Xs -> (bf.report.median-sorted (bf.report.sort Xs)))

(define bf.report.median-sorted
  [X] -> X
  [X Y] -> (/ (+ X Y) 2)
  [_ | Xs] -> (bf.report.median-sorted (bf.report.drop-last Xs)))

(define bf.report.drop-last
  [_] -> []
  [X | Xs] -> [X | (bf.report.drop-last Xs)])

(define bf.report.minmax
  [] -> [0 0]
  [X | Xs] -> (bf.report.minmax-h X X Xs))

(define bf.report.minmax-h
  Lo Hi [] -> [Lo Hi]
  Lo Hi [X | Xs] -> (bf.report.minmax-h (if (< X Lo) X Lo)
                                         (if (> X Hi) X Hi) Xs))

(define bf.report.stats
  Xs -> [(bf.report.median Xs) | (bf.report.minmax Xs)])

(define bf.report.ratio
  A B -> (if (= B 0) 0 (/ A B)))

(define bf.report.commands
  Source Image Samples Iterations Duration ->
    [["compile" "--profile" "core" Source "--output" Image]
     ["bench" Image "--iterations" Iterations "--warmup" "20"]
     ["test" "./kl" "-run" "^$" "-bench" "^BenchmarkVMSumMid$" "-benchmem"
       "-count" Samples "-benchtime" Duration]
     ["inspect" Image]])

(define bf.report.positive
  X -> (and (number? X) (> X 0)))

(define bf.report.valid-sample
  NS Steps Count Expected -> (and (= Count Expected)
     (and (bf.report.positive NS) (bf.report.positive Steps))))

(define bf.report.digits
  "" -> true
  S -> (and (and (>= (string->n S) 48) (<= (string->n S) 57)) (bf.report.digits (tlstr S))))

(define bf.report.worker
  "" "" -> false
  "" S -> (bf.report.digits S)
  _ "" -> false
  Prefix S -> (and (= (pos Prefix 0) (pos S 0)) (bf.report.worker (tlstr Prefix) (tlstr S))))

(define bf.report.go-samples
  [] -> []
  [[Name Count NS "ns/op" | _] | Lines] -> [NS | (bf.report.go-samples Lines)]
    where (and (or (= Name "BenchmarkVMSumMid") (bf.report.worker "BenchmarkVMSumMid-" Name))
               (and (not (= Count "")) (bf.report.digits Count)))
  [_ | Lines] -> (bf.report.go-samples Lines))

(define bf.report.speed
  J G -> ["shen-joy" (/ G J) "shen-go"] where (>= G J)
  J G -> ["shen-go" (/ J G) "shen-joy"])

(define bf.report.comparison
  Winner Factor Other -> (bf.concat [Winner " is " Factor "x faster than " Other]))

(define bf.report.markdown
  [Date Machine Platform JoyRev GoRev Version SHA Count Iterations Duration]
  [JM JL JH JS Steps] [GM GL GH GS] Comparison ->
    (bf.concat ["# shen-joy vs shen-go benchmark

Measured " Date " on " Machine " (" Platform "). Revisions: shen-joy " JoyRev ", shen-go " GoRev ". Go toolchain: " Version ". Image checksum: " SHA ".

| Runtime | Median ns/op | Min-max ns/op | Samples |
|---|---:|---:|---:|
| shen-joy | " JM " | " JL "-" JH " | " Count " |
| shen-go | " GM " | " GL "-" GH " | " Count " |

On this run, " Comparison " for this kernel. This is one narrow VM comparison, not a claim about full Shen performance.

Raw ns/op samples: shen-joy [" JS "]; shen-go [" GS "].

## Method

The shared workload is a first-order self-tail-recursive sum from 8000 to zero; both return 32004000. It exercises calls, tail calls, locals, integer equality, addition, subtraction, and branching. shen-joy executes " Steps " bytecode instructions per operation.

Parsing, image decoding, Shen kernel boot, and process startup are outside the timed regions. shen-joy loads and validates the image once, warms up, then times repeated calls to the allocation-free VM. shen-go uses its Go benchmark BenchmarkVMSumMid, which defines the KLambda function and parses the call before timing repeated Eval operations. The runtime entry APIs differ slightly, so treat the ratio as directional and reproduce it on the deployment CPU.

Reproduce from the Bifrost checkout:

~~~sh
nix run .#env -- shen-go shen-joy -- bifrost bench shen-joy-vs-shen-go --samples " Count " --iterations " Iterations " --benchtime " Duration "
~~~
"]))
