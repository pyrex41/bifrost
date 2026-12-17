\\ Run in a disposable project with the original adapters.json. Keep
\\ arguments as data, including checkout paths containing spaces.
(define install-test.setting
  K -> (hd (fs.getenv K)))

(define install-test.result
  Args Code (:result.ok R) -> (buffer.string (process.output-bytes R))
    where (= (process.status R) (:process.exited Code))
  Args Code (:result.ok R) ->
    (error "~A expected exit ~A, got ~A: ~A" Args Code (process.status R)
           (buffer.string (process.error-bytes R)))
  Args _ (:result.err E) -> (error "~A: ~A" Args (io.error-message E)))

(define install-test.run
  [Bin | Args] Code ->
    (install-test.result [Bin | Args] Code
      (process.run Bin Args (buffer.new 0)
        [[cwd (install-test.setting "PROJECT")] [timeout 180000]
         [stdout-limit 65536] [stderr-limit 65536]])))

(define install-test.cli
  Kernel Args Code ->
    (install-test.run ["env" (cn "SHEN_KERNEL=" Kernel)
                       (install-test.setting "RUNNER") | Args] Code))

(define install-test.expect
  _ X X -> done
  Context Expected Actual -> (error "~A expected ~A, got ~A" Context Expected Actual))

(define install-test.probe
  Port Kernel Pin ->
    (do (install-test.expect Port (cn Pin (n->string 10))
          (install-test.run ["git" "-C" (cn "../" Port) "rev-parse" "HEAD"] 0))
        (install-test.expect Port (cn Kernel (n->string 10))
          (install-test.cli Kernel ["eval" "--impl" Port "-e" "(version)"] 0))
        (install-test.expect Port (cn "42" (n->string 10))
          (install-test.cli Kernel ["eval" "--impl" Port "-e" "(+ 20 22)"] 0))))

(define install-test.report
  fresh Port Text -> done
    where (and (install-test.line (cn "installing " (cn Port (cn " via git-build ..." (n->string 10)))) Text)
               (install-test.line (cn "installed " (cn Port " -> ")) Text))
  reuse Port Text -> done where (install-test.starts (cn Port " is already installed (") Text)
  Mode Port Text -> (error "~A ~A unexpected installer output ~A" Port Mode Text))

(define install-test.starts
  "" _ -> true
  (@s A As) (@s A Bs) -> (install-test.starts As Bs)
  _ _ -> false)

(define install-test.line
  _ "" -> false
  Prefix Text -> true where (install-test.starts Prefix Text)
  Prefix Text -> (install-test.line Prefix (install-test.next Text)))

(define install-test.next
  "" -> ""
  (@s C Rest) -> Rest where (= C (n->string 10))
  (@s _ Rest) -> (install-test.next Rest))

(define install-test.repair
  "shen-go" Args Pin ->
    (let Bin "../shen-go/.bin/shen-go"
         NL (n->string 10)
         (do (install-test.run ["go" "build" "-o" Bin "broken.go"] 0)
             (install-test.expect Bin (cn "43.7" NL) (install-test.run [Bin] 9))
             (install-test.report fresh "shen-go" (install-test.cli "43.7" Args 0))
             (install-test.probe "shen-go" "43.7" Pin)))
  "shen-lua" _ _ -> done)

(define install-test.port
  Port Source Pin ->
    (let Repo (install-test.setting Source)
         Commit (install-test.setting Pin)
         Switch (if (= Port "shen-go") fresh reuse)
         Args ["install" Port "--git" Repo]
         (do (install-test.report fresh Port (install-test.cli "43.7" Args 0))
             (install-test.probe Port "43.7" Commit)
             (install-test.report reuse Port (install-test.cli "43.7" Args 0))
             (install-test.probe Port "43.7" Commit)
             (install-test.report Switch Port (install-test.cli "43.4" Args 0))
             (install-test.probe Port "43.4" Commit)
             (install-test.report Switch Port (install-test.cli "43.7" Args 0))
             (install-test.probe Port "43.7" Commit)
             (install-test.repair Port Args Commit)
             (install-test.report fresh Port (install-test.cli "43.7" (append Args ["--force"]) 0))
             (install-test.probe Port "43.7" Commit)
             (output "PASS ~A ~A clone, reuse, 43.4, 43.7, force~%" Port Commit))))

(define install-test.main
  -> (do (install-test.cli "43.7" ["install" "shen-go" "--git" "./missing-mirror"]
            (if (= "native" (install-test.setting "PROFILE")) 128 1))
         (install-test.port "shen-go" "GO_SOURCE" "GO_PIN")
         (install-test.port "shen-lua" "LUA_SOURCE" "LUA_PIN")
         done))
