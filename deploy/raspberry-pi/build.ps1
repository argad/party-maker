$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '..\..')
$saved = $env:GOOS, $env:GOARCH, $env:GOARM, $env:CGO_ENABLED
try {
    if (!(Test-Path web/node_modules)) {
        npm.cmd --prefix web ci
        if ($LASTEXITCODE) { throw 'npm ci failed' }
    }
    npm.cmd --prefix web run build
    if ($LASTEXITCODE) { throw 'Web build failed' }

    $out = 'release/party-maker-pi'
    New-Item -ItemType Directory -Force -Path $out | Out-Null
    $env:GOOS = 'linux'
    $env:CGO_ENABLED = '0'
    $env:GOARM = '6'
    foreach ($arch in 'arm64', 'arm') {
        $env:GOARCH = $arch
        go build -trimpath -ldflags '-s -w' -o "$out/partymaker-$arch" ./cmd/partymaker
        if ($LASTEXITCODE) { throw "Go build failed for $arch" }
    }
    Copy-Item "$PSScriptRoot/install.sh", "$PSScriptRoot/partymaker-openrouter.service" -Destination $out
    tar -czf release/party-maker-pi.tar.gz -C release party-maker-pi/install.sh party-maker-pi/partymaker-openrouter.service party-maker-pi/partymaker-arm64 party-maker-pi/partymaker-arm
    if ($LASTEXITCODE) { throw 'Packaging failed' }
    Write-Host 'release/party-maker-pi.tar.gz'
} finally {
    $env:GOOS, $env:GOARCH, $env:GOARM, $env:CGO_ENABLED = $saved
    Pop-Location
}
