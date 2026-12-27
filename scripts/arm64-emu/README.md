# ARM64 test emulator

`emu.py` runs a static linux/arm64 Go test binary on a machine without ARM64
hardware, so the NEON kernels can be checked locally before CI runs them on
real ARM64 machines. The [Unicorn](https://www.unicorn-engine.org/) CPU
emulator executes the actual arm64 code; the script only supplies the few
Linux system calls that the Go runtime makes.

## Usage

It needs [uv](https://docs.astral.sh/uv/), which installs the Python packages
named at the top of the script. Unicorn (GPLv2) and pyelftools are not part of
this repository.

PowerShell, from the repository root:

```powershell
$env:GOOS = 'linux'; $env:GOARCH = 'arm64'; $env:CGO_ENABLED = '0'
go test -c -o .oracle/kernels_arm64.test ./internal/kernels
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
uv run scripts/arm64-emu/emu.py .oracle/kernels_arm64.test '-test.v' '-test.short' '-test.run' 'TestLPCSynth'
```

POSIX shell:

```bash
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go test -c -o .oracle/kernels_arm64.test ./internal/kernels
uv run scripts/arm64-emu/emu.py .oracle/kernels_arm64.test -test.v -test.short -test.run TestLPCSynth
```

The NEON kernels need Go 1.27 or later; an older toolchain builds the pure Go
versions. The exit code is that of the test binary, or 97 for a deadlock, 98
for a memory fault and 99 for a CPU exception.

## Limits

- It is much slower than hardware. Select tests with `-test.run`, or run
  several processes at once.
- It says nothing about speed.
- There is no file system, so tests that read `testdata` cannot run.
- There are no signals. A test that expects a nil pointer panic, such as
  `TestNSQPlainChecksArguments`, ends the run with a memory fault.
- One goroutine runs at a time, so it does not find data races.
