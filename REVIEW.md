# repostd review notes

- The Renovate preset (`default.json`) updates only files a repo owns.
  A custom manager that matches a managed file opens a bump that
  `managed.files` fails and `repocheck sync` reverts.
- A Taskfile command, in the starter or a rule's expected shape, never
  takes a tool's path from `$(...)`: when the substitution fails, the shell
  passes an empty argument and the command can still succeed (`go vet
  -vettool=""` runs vet's defaults and passes). Take the path from a task
  var with `sh:`, which fails its task.
- A binary built to a path, in a test or a Taskfile, has the `.exe` suffix
  on Windows (`runtime.GOOS`, or the Taskfile's `EXE` var): Windows runs a
  program only by that name, and the Windows CI job fails without it.
