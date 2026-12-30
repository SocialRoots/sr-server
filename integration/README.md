# sr-server integration tests

Cross-module tests that boot a real service (in-process, backed by a real
Postgres test DB) and exercise it through another module's client code.

## `groups_notifications_test.go`

Boots the real RS-GROUPS HTTP surface (Gin engine + OpenAPI handlers, same
wiring as `cmd/web/main.go`) against a freshly migrated test DB, then drives
it through the RS-NOTIFICATIONS client functions
(`LocateUserGroups`, `LocateMembershipsInterval`, `LocateNewMembersOverInterval`,
`GetParentGroup`, `GetNewSubGroups`). Catches contract drift that mocked
responses can't.

## Running

Needs Postgres (and Redis for the GROUPS authz cache) from the dev stack.

```bash
cd sr-server/integration
set -a; source ../modules/RS-GROUPS/.env.test; set +a
REDIS_PORT=6379 go test -count=1 -v ./...
```

The module `replace`s GROUPS, NOTIFICATIONS and RS-UTILS to the local
`../modules/*` checkouts, so it always tests the working tree.
