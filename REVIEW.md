# repostd review notes

- The Renovate preset (`default.json`) updates only files a repo owns.
  A custom manager that matches a managed file opens a bump that
  `managed.files` fails and `repocheck sync` reverts.
- A Taskfile command, in the starter or a rule's expected shape, never
  takes a tool's path from `$(...)` or from `go tool -n`. A failed
  substitution passes an empty argument and the command can still succeed
  (`go vet -vettool=""` runs vet's defaults and passes). `go tool -n` passes
  locally but, with `GOCACHEPROG` set as on Depot's CI runners, go does not
  cache the executable and prints a path in its temporary work directory,
  deleted before the next command runs. Build the tool to `build/tools` in a
  task the command's task depends on, which fails its task when the build
  does.
- A binary built to a path, in a test or a Taskfile, has the `.exe` suffix
  on Windows (`runtime.GOOS`, or the Taskfile's `EXE` var): Windows runs a
  program only by that name, and the Windows CI job fails without it.
