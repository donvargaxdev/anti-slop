# Import rules

- Start: `roles/domain/layers.go` (the policy), `init/project/layers.go` (go-arch-lint's file,
  its runner and its registration) and `features/init_layers_test.go`.
- Test: `go test ./features -run TestInitGoLayerRules` over the binary.
- Roles: the declaration, globs and merge are `internal/engine/roles/domain`; `anti-slop.yaml`
  is read and written by `internal/engine/roles/config` behind the port in `roles/port` (fake and
  contract in `port/porttest`); `features/init_roles_test.go` runs `TestInitDeclaredGoRoles`.
