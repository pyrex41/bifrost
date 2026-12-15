\\ Pure install and adapter policy.  The Go boundary supplies filesystem,
\\ environment and process observations as association lists.  These
\\ functions deliberately return data and never execute a command.

(define bf.assoc
  _ [] -> []
  Key [[Key Value] | _] -> Value
  Key [_ | Rest] -> (bf.assoc Key Rest))

(define bf.install-member
  _ [] -> false
  X [X | _] -> true
  X [_ | Rest] -> (bf.install-member X Rest))

(define bf.select-kernel
  Adapter "" -> [ok Adapter]
  Adapter Wanted -> [ok Adapter]
    where (= Wanted (bf.assoc kernel Adapter))
  Adapter Wanted -> [ok (bf.set-kernel Adapter Wanted)]
    where (bf.install-member Wanted (bf.assoc kernels Adapter))
  Adapter Wanted -> [error [unsupported-kernel Wanted (bf.assoc kernel Adapter)
                            (bf.assoc kernels Adapter)]])

(define bf.set-kernel
  [] Wanted -> [[kernel Wanted]]
  [[kernel _] | Rest] Wanted -> [[kernel Wanted] | Rest]
  [Pair | Rest] Wanted -> [Pair | (bf.set-kernel Rest Wanted)])

(define bf.active-impl
  Override _ _ _ -> [Override override]
    where (not (= Override ""))
  "" Project Global _ -> [Project project]
    where (not (= Project ""))
  "" "" Global _ -> [Global global]
    where (not (= Global ""))
  "" "" "" Names -> [shen-cl default]
    where (element? shen-cl Names)
  "" "" "" [Name | _] -> [Name default]
  _ _ _ _ -> ["" default])

(define bf.install-method
  Override _ -> Override
    where (not (= Override ""))
  "" Spec -> (bf.assoc method Spec)
  _ _ -> "")

(define bf.install-needs
  Method Spec -> (if (= Method (bf.assoc method Spec))
                    (bf.assoc needs Spec)
                    (bf.method-needs Method)))

(define bf.method-needs
  "brew" -> [brew]
  "npm" -> [npm]
  "luarocks" -> [luarocks]
  "git-build" -> [git]
  _ -> [])

(define bf.install-package
  Spec Name -> (if (= (bf.assoc package Spec) "")
                  Name
                  (bf.assoc package Spec)))
