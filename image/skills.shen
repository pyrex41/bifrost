(define bf.skills
  ["list"] _ -> (map (fn bf.describe) (bf.names "skills"))
  ["check" | Args] Work -> (bf.check-options Args Work "" "skills" false [])
  ["install" | Args] _ -> (bf.install-options Args "" "" "" false false [])
  _ _ -> (bf.usage "skills: expected list, check or install"))

(define bf.names
  Root -> (mapcan (bf.name-if-skill Root) (bf.unwrap (fs.entries Root []))))

(define bf.name-if-skill
  Root (@p Name directory) -> (if (bf.unwrap (fs.exists? (fs.join (fs.join Root Name) "SKILL.md"))) [Name] [])
  _ _ -> [])

(define bf.selected
  Root Args -> (bf.selection (bf.skill-selection (bf.names Root) (reverse Args))))

(define bf.selection
  [unknown Name] -> (bf.usage (cn "skills: no skill " Name))
  Names -> Names)

(define bf.md-lines
  Text -> (bf.md-split (explode Text) [] []))

(define bf.md-split
  [] Line Acc -> (reverse [(bf.md-line Line) | Acc])
  [C | Cs] Line Acc -> (bf.md-split Cs [] [(bf.md-line Line) | Acc]) where (= C (n->string 10))
  [C | Cs] Line Acc -> (bf.md-split Cs [C | Line] Acc))

(define bf.md-line
  [C | Cs] -> (bf.md-line Cs) where (= C (n->string 13))
  Cs -> (let Raw (bf.concat (reverse Cs)) [Raw (bf.trim Raw)]))

\\ The portable read-file-as-string appends a byte at a time. Read a
\\ line at a time here and stop as soon as the description is known.
(define bf.read-skill
  File Read ->
    (let Stream (open File in)
         Result (trap-error (Read Stream)
                    (/. E (do (close Stream) (simple-error (error-to-string E)))))
         Closed (close Stream)
         Result))

(define bf.skill-line
  _ -1 [] -> []
  _ -1 Rev -> (bf.md-line Rev)
  _ 10 Rev -> (bf.md-line Rev)
  Stream B Rev -> (bf.skill-line Stream (read-byte Stream) [(n->string B) | Rev]))

(define bf.skill-lines
  Stream Acc -> (let Line (bf.skill-line Stream (read-byte Stream) [])
                     (if (= [] Line) (reverse Acc) (bf.skill-lines Stream [Line | Acc]))))

(define bf.description
  Stream State ->
    (let Line (bf.skill-line Stream (read-byte Stream) [])
         Step (if (= Line []) ["done" ""] (bf.skill-header State (hd Line)))
         (if (= (hd Step) "done") (bf.trim (hd (tl Step))) (bf.description Stream (hd Step)))))

(define bf.describe
  Name -> (let File (fs.join (fs.join "skills" Name) "SKILL.md")
               Desc (bf.read-skill File (/. S (bf.description S "before")))
               (output "~A~%" (bf.skill-list-row Name (explode Desc) "…"))))

(define bf.tree
  Root Rel -> (mapcan (bf.child Root Rel) (bf.unwrap (fs.entries (bf.resolve Root Rel Root) []))))

(define bf.child
  Root Rel (@p Name directory) -> (bf.tree Root (if (= Rel "") Name (fs.join Rel Name)))
  Root Rel (@p Name file) -> [(if (= Rel "") Name (fs.join Rel Name))]
  _ _ _ -> [])

(define bf.check-options
  ["--impl" I | Xs] W _ D V A -> (bf.check-options Xs W I D V A)
  [(@s "--impl=" I) | Xs] W _ D V A -> (bf.check-options Xs W I D V A)
  [(@s "--dir=" D) | Xs] W I _ V A -> (bf.check-options ["--dir" D | Xs] W I "" V A)
  ["--dir" D | Xs] W I _ V A -> (bf.check-options Xs W I (bf.resolve (value *bf-caller*) D "skills") V A)
  ["-v" | Xs] W I D _ A -> (bf.check-options Xs W I D true A)
  [(@s "-" X) | _] _ _ _ _ _ -> (bf.usage (cn "skills check: invalid flag -" X))
  [X | Xs] W I D V A -> (bf.check-options Xs W I D V [X | A])
  [] W I D V A -> (bf.check-skills W I D V (bf.selected D A)))

(define bf.markdown
  Root File -> (bf.file-blocks File (bf.blocks (bf.read-skill (fs.join Root File) (/. S (bf.skill-lines S [])))))
     where (= ".md" (fs.extension File))
  _ _ -> [])

(define bf.file-blocks
  File [0 Blocks] -> (map (/. P [File P]) (bf.programs Blocks []))
  File [I _] -> (bf.usage (make-string "skills check: ~A:~A: unclosed code fence" File I)))

(define bf.check-skills
  Work Override Root Verbose Names ->
    (let Files (mapcan (bf.tree Root) Names)
         Programs (mapcan (bf.markdown Root) Files)
         Ports (bf.registered)
         Choice (bf.active Override Ports)
         Name (hd Choice)
         Bin (bf.lookup Name Ports "")
         Found (if (= Bin "") (bf.usage (cn "skills check: unavailable port " Name)) true)
         Config (bf.get (value *bf-adapters*) Name [])
         Note (pr (make-string "# checking ~A blocks on ~A (~A)~%" (length Programs) Name (bf.source (hd (tl Choice)))) (sterror))
         Failures (bf.check-all Work Bin Config Verbose Programs 0)
         Report (output "~A blocks, ~A failed (~A)~%" (length Programs) Failures Name)
         (if (= Failures 0) done (bf.stop 1))))

(define bf.save-blocks
  _ [] _ -> []
  Dir [[_ _ _ Untyped Code] | More] N ->
    (let Path (fs.join Dir (cn (str N) ".shen"))
         Saved (write-to-file Path Code)
         [[(bf.literal-body Path) Untyped] | (bf.save-blocks Dir More (+ N 1))]))

(define bf.check-all
  _ _ _ _ [] Count -> Count
  Work Bin Config V [[File Steps] | Rest] Count ->
    (let Dir (bf.scratch (fs.temp-directory Work "check-"))
         Last (bf.last Steps)
         Mode (hd (tl Last))
         Expr (bf.skill-check (bf.save-blocks Dir Steps 0) Mode)
         Cmd (bf.front-command Config Bin (bf.get Config "eval" []) [object ["expr" Expr]])
         R (process.run (hd Cmd) (tl Cmd) (buffer.new 0)
              [[cwd (value *bf-caller*)] [timeout 10000] [stdout-limit 1048576] [stderr-limit 1048576]])
         Bad (bf.check-result File Last V R)
         (bf.check-all Work Bin Config V Rest (+ Count Bad))))

(define bf.check-result
  File Block V (:result.err (@p E _)) -> (bf.check-report File Block V "" (io.error-message E))
  File Block V (:result.ok R) ->
    (let Mode (hd (tl Block))
         Text (cn (buffer.string (process.output-bytes R)) (buffer.string (process.error-bytes R)))
         Lines (bf.md-lines Text)
         Tokens (map (/. L (hd (tl L))) Lines)
         Why (bf.skill-result Mode Tokens "" (process.success? R))
         (bf.check-report File Block V Text Why)))

(define bf.check-report
  File [Line Mode _ Untyped _] V Text Why ->
    (let Passed (= Why "")
         Message (output "~A~%" (bf.skill-row File Line Mode Untyped Why))
         Details (if (or V (not Passed))
                  (map (/. L (output "    | ~A~%" (hd L))) (bf.md-lines Text)) [])
         (if Passed 0 1)))

(define bf.install-options
  [(@s "--target=" T) | Xs] _ P D F Dry A -> (bf.install-options Xs T P D F Dry A)
  [(@s "--project=" P) | Xs] T _ D F Dry A -> (bf.install-options Xs T P D F Dry A)
  [(@s "--dir=" D) | Xs] T P _ F Dry A -> (bf.install-options Xs T P D F Dry A)
  ["--target" T | Xs] _ P D F Dry A -> (bf.install-options Xs T P D F Dry A)
  ["--project" P | Xs] T _ D F Dry A -> (bf.install-options Xs T P D F Dry A)
  ["--dir" D | Xs] T P _ F Dry A -> (bf.install-options Xs T P D F Dry A)
  ["--force" | Xs] T P D _ Dry A -> (bf.install-options Xs T P D true Dry A)
  ["--dry-run" | Xs] T P D F _ A -> (bf.install-options Xs T P D F true A)
  [(@s "-" Bad) | _] _ _ _ _ _ _ -> (bf.usage (cn "skills install: invalid option -" Bad))
  [X | Xs] T P D F Dry A -> (bf.install-options Xs T P D F Dry [X | A])
  [] T P D F Dry A ->
    (let Names (bf.selected "skills" A)
         Targets (bf.skill-plan T (not (= P "")) D)
         Results (bf.install-targets Targets P Names F Dry)
         (if (element? false Results) (bf.stop 1) done)))

(define bf.install-targets
  missing _ _ _ _ -> (bf.usage "skills install: need --target")
  missing-dir _ _ _ _ -> (bf.usage "skills install: --target raw needs --dir DIR")
  unexpected-dir _ _ _ _ -> (bf.usage "skills install: --dir is only for --target raw; use --project")
  unknown _ _ _ _ -> (bf.usage "skills install: unknown target")
  Targets P Names F Dry -> (mapcan (bf.install-target P Names F Dry) Targets))

(define bf.install-target
  P Names F Dry [Target Rel] ->
    (let Base (if (= P "") (bf.environment "HOME" "") P)
         Root (cond ((= Target "raw") Rel)
                    ((= Base "") (bf.usage "skills install: HOME is unset"))
                    (true (fs.join Base Rel)))
         (map (bf.install-one Target Root F Dry) Names)))

(define bf.install-one
  Target Root Force Dry Name ->
    (trap-error (bf.copy-skill Target Root Force Dry Name)
      (/. E (do (pr (make-string "bifrost skills install: ~A: ~A~%" Target (error-to-string E)) (sterror)) false))))

(define bf.copy-skill
  Target Root Force Dry Name ->
    (let To (fs.join Root Name)
         Dest (bf.resolve (value *bf-caller*) To "")
         Present (result.ok? (fs.lstat Dest))
         Preview (if Dry (output "would install ~A -> ~A~%" Name To) done)
         Action (bf.skill-action Present Force Dry)
         Allow (if (= Action refuse) (error "~A exists (use --force to replace it)" To) true)
         Source (fs.join "skills" Name)
         Files (bf.tree Source "")
         Selected (bf.skill-files (= Target "raw") Files)
         Ready (if (= Selected []) (simple-error "empty skill") true)
         Result (if (= Action preview) (map (/. F (output "  ~A~%" (fs.join To F))) Selected)
                    (do (bf.replace-skill Source Selected Dest Action)
                        (output "installed ~A -> ~A~%" Name To)))
         true))

\\ Keep the previous tree until all files have been copied and the new
\\ directory can be renamed into place. Never traverse a replaced symlink.
(define bf.discard
  Path -> (bf.discard-kind Path (fs.kind (bf.unwrap (fs.lstat Path)))))

(define bf.discard-kind
  Path directory -> (do (map (/. Name (bf.discard (fs.join Path Name))) (bf.unwrap (fs.list Path [])))
                        (bf.unwrap (fs.remove-directory Path)))
  Path _ -> (bf.unwrap (fs.remove-file Path)))

(define bf.copy-item
  Source Stage Rel ->
    (let File (fs.join Stage Rel)
         Ready (bf.unwrap (fs.mkdirs (fs.parent File)))
         (bf.unwrap (fs.copy-file (fs.join Source Rel) File 16777216))))

(define bf.replace-skill
  Source Files Dest Action ->
    (let Parent (fs.parent Dest)
         Ready (bf.unwrap (fs.mkdirs Parent))
         Same (if (= (bf.unwrap (fs.real-path Parent)) (bf.unwrap (fs.real-path "skills")))
                  (simple-error "cannot overwrite bundled skills") false)
         Temp (bf.scratch (fs.temp-directory Parent ".bifrost-"))
         Stage (fs.join Temp "new")
         Old (fs.join Temp "old")
         IO (bf.skill-io Source Files Dest Temp Stage Old)
         Problem (bf.publish-skill Action IO)
         (if (= Problem "") done (simple-error Problem))))

(define bf.skill-io
  Source Files Dest Temp Stage Old Op ->
    (trap-error
      (do (cond ((= Op copy) (map (bf.copy-item Source Stage) Files))
                ((= Op backup) (bf.unwrap (fs.rename Dest Old)))
                ((= Op place) (bf.unwrap (fs.rename Stage Dest)))
                ((= Op restore) (bf.unwrap (fs.rename Old Dest)))
                ((= Op discard) (bf.discard Temp))
                (true (simple-error "unknown skill operation")))
          "")
      (/. E (if (= Op restore) (cn Old (cn ": " (error-to-string E))) (error-to-string E)))))
