(target "cli.shen")

\\ Only the primitive argument parser belongs in Bifrost. Leave out
\\ the shaker's schema, request construction and publication functions.
(remove ygg.cli-plan)
(remove ygg.host-env)
(remove ygg.select-host)
(remove ygg.host-probes)
(remove ygg.try-hosts)
(remove ygg.wasm-host)
(remove ygg.wasm-args)
(remove ygg.host-plan)
(remove ygg.host-probe)
(remove ygg.host-command)
(remove ygg.resolve-host)
(remove ygg.plan-command)
(remove ygg.cli-spec)
(remove ygg.command-steps)
(remove ygg.restore)
(remove ygg.option-name)
(remove ygg.value-option)
(remove ygg.options)
(remove ygg.command-plan)
(remove ygg.command-line)
(remove ygg.command-values)
(remove ygg.missing)
(remove ygg.decode)
(remove ygg.decode-spec)
(remove ygg.field)
(remove ygg.port-reads)
(remove ygg.read-parts)
(remove ygg.read-space)
(remove ygg.read-result)
(remove ygg.add-token)
(remove ygg.symbol-tail)
(remove ygg.invalid-global)
(remove ygg.check-evidence)
(remove ygg.inference-count)
(remove ygg.check-version)
(remove ygg.literal)
(remove ygg.characters)
(remove ygg.intern-form)
(remove ygg.read-forms)
(remove ygg.proof-forms)
(remove ygg.expression)
(remove ygg.fact-relations)
(remove ygg.export-values)
(remove ygg.unique-artifacts)
(remove ygg.export-users)
(remove ygg.export-version)
(remove ygg.shake-files)
(remove ygg.fact-files)
(remove ygg.same-length)
(remove ygg.absent)
(remove ygg.check-inventory)
(remove ygg.previous-only)
(remove ygg.merge-errors)
(remove ygg.export-each)
(remove ygg.undo-export)
(remove ygg.place-export)
(remove ygg.save-export)

\\ The command name already includes the application prefix.
(override ygg.help)
(define ygg.help
  Mode Spec -> (ygg.cat ["Usage of " Mode ":" (n->string 10) (ygg.help-flags Spec)]))

\\ Preserve occurrences in reverse order so -expr and -e share last-wins semantics.
(override ygg.fields)
(define ygg.fields
  _ Values Args -> [ok Values Args])

\\ The one-letter Boolean form prints its help on the flag line.
(prepend-rules ygg.help-flags
  [K "int" Default Help | Rest] ->
    (ygg.cat ["  -" K " int" (n->string 10) "    " (n->string 9) Help " (default " Default ")"
              (n->string 10) (ygg.help-flags Rest)])
  ["v" "bool" _ Help | Rest] ->
    (ygg.cat ["  -v" (n->string 9) Help (n->string 10) (ygg.help-flags Rest)]))

\\ Validate integers before consuming another flag. Canonicalize -e to -expr.
(prepend-rules ygg.take-flag
  "int" K [] [V | Rest] Spec Vs -> [integer K V Rest Vs]
  "int" K [V] Rest Spec Vs -> [integer K V Rest Vs]
  "string" "e" [] [V | Rest] Spec Vs -> (ygg.flags Rest Spec ["expr" V | Vs])
  "string" "e" [V] Rest Spec Vs -> (ygg.flags Rest Spec ["expr" V | Vs]))
