# Builds the day-to-day compiler, bin\minimaxon.exe: the seed builds C1, and C1 builds self/ again, so that it carries
# today's code generator (gate build, which does nothing when it is already that build of the sources as they are).
& "$PSScriptRoot\gate.ps1" build @args
exit $LASTEXITCODE
