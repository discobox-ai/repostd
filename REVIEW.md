# repostd review notes

- A Taskfile command, in the starter or a rule's expected shape, never
  takes a tool's path from `$(...)`: when the substitution fails, the shell
  passes an empty argument and the command can still succeed (`go vet
  -vettool=""` runs vet's defaults and passes). Take the path from a task
  var with `sh:`, which fails its task.
