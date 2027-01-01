# ARM64 Verification Rules

Last updated: 2027-01-01

Apply these rules when a change touches encoder or decoder arithmetic, a kernel
in `internal/kernels`, or a speed claim about ARM64. Tests on amd64 alone do
not show that ARM64 works.

## Before pushing

Run these locally. They need no ARM64 hardware.

1. Scan for fused multiply-adds, with and without `-tags purego`. The command
   must print nothing:

   ```bash
   GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -gcflags='all=-S' ./... 2>&1 |
     grep -E '\b(FMADD[SD]|FMSUB[SD]|FNMADD[SD]|FNMSUB[SD])\b' |
     grep -oE '\([^()]*\.go:[0-9]+\)' | grep "$(basename "$PWD")" | sort -u
   ```

   Wrap a product in an explicit `float32(...)` or `float64(...)` before it is
   added or subtracted, also when it reaches the addition through a variable or
   an inlined function.
2. Run the affected kernel tests and the `TestPerf*Regression` packet tests in
   the emulator (`scripts/arm64-emu/README.md`). Run several `-test.run`
   selections at once, because it is slow.
3. When a fix changes an amd64 kernel, check whether the NEON kernel needs the
   same fix, and the other way round.

## Renting a machine

Use real hardware for speed. CI and the emulator already cover correctness.

- **Report first, then wait for the user's approval.** Name the cloud project,
  machine types, zone, expected time and cost, what will be uploaded, and how
  the machines are deleted. An approval covers that one rental only.
- Build and pack everything before creating a machine.
- Machines used so far, in `us-central1-a` with
  `--image-family=ubuntu-2404-lts-arm64 --image-project=ubuntu-os-cloud`:

  | Machine type | CPU | `--boot-disk-type` |
  |---|---|---|
  | `c4a-standard-4` | Neoverse V2 | `hyperdisk-balanced` |
  | `t2a-standard-4` | Neoverse N1 | `pd-balanced` |

- Always create with these options, so that a forgotten machine deletes itself
  and holds no cloud permissions:

  ```text
  --boot-disk-size=10GB --boot-disk-auto-delete
  --max-run-duration=1h --instance-termination-action=DELETE
  --no-service-account --no-scopes
  --metadata=enable-oslogin=FALSE,block-project-ssh-keys=TRUE
  --metadata-from-file=ssh-keys=<file containing "bench:<public key>">
  ```

- Make a new SSH key for each rental (`ssh-keygen -t ed25519 -N ''` from Git
  Bash) in the session's scratch directory. Never commit or print it.
- Do not upload credentials, or copyrighted audio to a public CI runner.
- Afterwards copy the results back, delete the machines at once, delete the
  key, and confirm that `gcloud compute instances list`, `disks list` and
  `addresses list` are empty. Report the running time.

## Measuring

- Nothing else may run on the machine while it measures. Finish unit tests and
  output comparisons first.
- Build both versions with the same Go toolchain, run them alternately for
  several rounds, rotate the order, and compare medians. Report the spread.
- Compare output as well as speed. The same seeds must give the same packets
  and PCM on ARM64 and amd64.
- A test that computes its input in Go must unfuse its own products as well, or
  the two architectures get different input. `Decode24` overflow (beyond the
  int32 range) differs between them by design, as in libopus.
- The plain-C libopus used for packet comparison needs `-ffp-contract=off` and
  `--disable-float-approx`.
- Record results in `docs/PERF_BASELINE.md` with the machine and the commits.

## Known pitfalls

- Run `gcloud` from PowerShell. Git Bash breaks arguments that contain `|` or
  parentheses.
- Git Bash `tar` reads `C:/...` after `-f` as a remote host. Use `/c/...`.
- Copying the libopus source changes its timestamps, and `make` then tries to
  run automake. On the machine, touch `aclocal.m4`, then `configure` and
  `config.h.in`, then every `Makefile.in`.
- Start long remote jobs as `nohup ... >/dev/null 2>&1 &` in a command of their
  own. If the `&` ends a longer `&&` list, SSH stays open until the job ends.
- `tail -5 file1 file2` fails on Linux. Use `tail -n 5`.

Measurement scripts, when present, are in the ignored `.oracle/arm64-vm/`
directory. Their absence does not block the work.
