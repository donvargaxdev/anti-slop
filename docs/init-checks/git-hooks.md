# Git hooks

- Start: `init/project/hooks.go` (the merge into `.anti-slop/hooks.gitconfig` and the local
  include) and the commands in `init/port/project.go`.
- Test: `go test ./features -run TestInitNativeGoHooks` (`features/init_hooks_test.go`) over
  the binary and real hooks.
