param([ValidateSet('setup', 'run', 'build', 'test', 'check', 'fmt')][string]$Task = 'check')
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$env:GOCACHE = Join-Path $PWD '.cache/go-build'
$env:GOMODCACHE = Join-Path $PWD '.cache/go-mod'
$env:CGO_ENABLED = '0'
function Invoke-Go {
    & go @args
    if ($LASTEXITCODE -ne 0) { throw "go $args failed with exit code $LASTEXITCODE" }
}
switch ($Task) {
    'setup' { Invoke-Go mod tidy; Invoke-Go mod download }
    'run' { Invoke-Go run . }
    'build' { Invoke-Go build -trimpath -o bin/tuiapp.exe . }
    'test' { Invoke-Go test ./... }
    'fmt' { Invoke-Go fmt ./... }
    'check' {
        $unformatted = & gofmt -l main.go internal
        if ($LASTEXITCODE -ne 0 -or $unformatted) { throw "Formatting check failed: $unformatted" }
        Invoke-Go mod verify
        Invoke-Go vet ./...
        Invoke-Go test ./...
        Invoke-Go build -trimpath -o bin/tuiapp.exe .
    }
}
