$ErrorActionPreference = 'Stop'
$caller = $PWD.ProviderPath
$work = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Path $work
try {
    Copy-Item -LiteralPath "$PSScriptRoot/programs" -Destination $work -Recurse
    # The runtime's narrow getenv cannot represent every Windows path.
    $paths = @([string]$env:PATH, [string]$env:APPDATA, [string]$env:USERPROFILE)
    $json = ConvertTo-Json -InputObject $paths -Compress
    [IO.File]::WriteAllText((Join-Path $work 'environment.json'), $json, [Text.UTF8Encoding]::new($false))
    Push-Location -LiteralPath $PSScriptRoot
    try {
        & "$PSScriptRoot/bifrost-image.exe" $work $caller $PSCommandPath @args
        $code = $LASTEXITCODE
    } finally { Pop-Location }
} finally { Remove-Item -LiteralPath $work -Recurse -Force }
exit $code
