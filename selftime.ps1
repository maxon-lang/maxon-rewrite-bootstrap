# Times a build of self/ by the seed, C1 and C2 and adds one row to docs/self-compile-times.md: cmd/gate's selftime, which
# every host runs and which `gate land` runs after each push that changes the compiler (README, "Tests"). The arguments go to it:
#   .\selftime.ps1 [--tree=<dir>] [--commit=<rev>] [--note=<text>] [--table=<file>]
$ErrorActionPreference = 'Stop'
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
	$env:PATH += ';C:\Program Files\Go\bin'
}
Set-Location $PSScriptRoot
go run ./cmd/gate selftime @args
exit $LASTEXITCODE
