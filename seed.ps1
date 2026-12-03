# Renews the three seeds from self/, the Linux and macOS ones cross-built here, after C2 = C3 (seed/README.md): gate seed, which runs
# on x64 Windows; CI proves each seed on its own platform. .\seed.ps1 --staged renews them for a change of a layout that the seed
# bakes in. .\seed.ps1 --from=<rev> renews them for a change that makes the compiler prove more than the seed: C0 is built of <rev>.
& "$PSScriptRoot\gate.ps1" seed @args
exit $LASTEXITCODE
