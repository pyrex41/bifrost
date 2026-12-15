\\ Replayable policy fixtures for the install boundary.
(define bf.install-policy-tests
  -> [[kernel-ok (bf.select-kernel [[kernel "43.7"] [kernels ["43.4"]]] "43.7")]
      [kernel-alternate (bf.select-kernel [[kernel "43.7"] [kernels ["43.4"]]] "43.4")]
      [kernel-reject (bf.select-kernel [[kernel "43.7"] [kernels ["43.4"]]] "42.2")]
      [active-project (bf.active-impl "" "shen-go" "shen-cl" [shen-cl shen-go])]
      [active-default (bf.active-impl "" "" "" [shen-cl shen-go])]
      [method-default (bf.install-method "" [[method git-build]])]
      [method-override (bf.install-method brew [[method git-build]])]
      [needs-default (bf.install-needs git-build [[method git-build] [needs [git make]]])]
      [needs-override (bf.install-needs brew [[method git-build] [needs [git make]]])]])
