$ErrorActionPreference = 'Stop'
$caller = $PWD.ProviderPath
$work = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Path $work
try {
    Copy-Item -LiteralPath "$PSScriptRoot/programs" -Destination $work -Recurse
    # The runtime's narrow getenv cannot represent every Windows path.
    [IO.File]::WriteAllText((Join-Path $work 'path.txt'), $env:PATH, [Text.UTF8Encoding]::new($false))
    Push-Location -LiteralPath $PSScriptRoot
    try {
        & "$PSScriptRoot/bifrost-image.exe" $work $caller $PSCommandPath @args
        $code = $LASTEXITCODE
    } finally { Pop-Location }
} finally { Remove-Item -LiteralPath $work -Recurse -Force }
exit $code
