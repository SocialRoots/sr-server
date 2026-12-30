// Package integration holds cross-module integration tests that boot the
// real HTTP surface of one service (backed by a real Postgres test DB) and
// drive it through another module's client code.
package integration

import (
	"context"
	"net/http/httptest"
	"os"
	"testing"

	groupsapi "github.com/SocialRoots/rootshoot-groups.git/pkg/api"
	groupsdb "github.com/SocialRoots/rootshoot-groups.git/pkg/db"
	groupsdbtest "github.com/SocialRoots/rootshoot-groups.git/pkg/dbtest"
	groupsweb "github.com/SocialRoots/rootshoot-groups.git/pkg/web"
	groupssettings "github.com/SocialRoots/rootshoot-groups.git/settings"
	notifservices "github.com/SocialRoots/rootshoot-notification.git/pkg/services"
	utilsdb "github.com/SocialRoots/rootshoots-utils/db"
	"github.com/SocialRoots/rootshoots-utils/httpclient"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMain(m *testing.M) {
	newDB, cleanup := utilsdb.SetupTestDB("integration", utilsdb.TestConfig{
		BaseDBName:        groupssettings.PostgresDBName,
		Host:              groupssettings.PostgresHost,
		Port:              groupssettings.PostgresPort,
		User:              groupssettings.PostgresUser,
		Password:          groupssettings.PostgresPassword,
		MigrateScriptPath: "../modules/RS-GROUPS/scripts/migrate.sh",
	})
	groupssettings.PostgresDBName = newDB

	// Boot the real GROUPS HTTP surface (same wiring as cmd/web/main.go).
	engine := groupsweb.NewServer(groupsweb.ServerConfig{Env: "test"}).GinEngine()
	groupsapi.RegisterPublicAPI(engine, groupsapi.NewGroupsHandler())
	srv := httptest.NewServer(engine)

	// Point the notifications httpclient at the in-process GROUPS server.
	httpclient.Configure(httpclient.Config{
		ResolveURL:   func(service string) string { return srv.URL },
		DisableCache: true,
	})

	code := m.Run()
	srv.Close()
	cleanup()
	os.Exit(code)
}

// seedGroups creates:
//   - g-main (main): u-member active (jan), u-new active (jun)
//   - g-sub (subgroup of g-main, created jun): u-member invited (jun)
func seedGroups(t *testing.T, conn *pgxpool.Pool) {
	t.Helper()
	groupsdbtest.TruncateTables(t, conn, []string{"groups", "group_members", "locker_items"})
	ctx := context.Background()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed exec: %v\nquery: %s", err, query)
		}
	}
	exec(`INSERT INTO groups (handle, key, status, locker_key, group_type, parent_group_key, created)
		VALUES ('main', 'g-main', 'active', 'lk-main', 'main', '', '2026-01-01T00:00:00Z')`)
	exec(`INSERT INTO groups (handle, key, status, locker_key, group_type, parent_group_key, created)
		VALUES ('sub', 'g-sub', 'active', 'lk-sub', 'subgroup', 'g-main', '2026-06-01T00:00:00Z')`)
	exec(`INSERT INTO group_members (user_key, group_key, role, status, created)
		VALUES ('u-member', 'g-main', 'participant', 'active', '2026-01-01T00:00:00Z')`)
	exec(`INSERT INTO group_members (user_key, group_key, role, status, created)
		VALUES ('u-member', 'g-sub', 'participant', 'invited', '2026-06-01T00:00:00Z')`)
	exec(`INSERT INTO group_members (user_key, group_key, role, status, created)
		VALUES ('u-new', 'g-main', 'supporter', 'active', '2026-06-01T00:00:00Z')`)
}

func TestGroupsNewEndpoints_ConsumedByNotifications(t *testing.T) {
	conn, err := groupsdb.PGXConnect()
	if err != nil {
		t.Fatalf("groups db connect: %v", err)
	}
	defer conn.Close()
	seedGroups(t, conn)

	// The cron acts as the summary's user (context identity).
	ctx := httpclient.WithUserKey(context.Background(), "u-member")

	// LocateUserGroups -> GET /groups/user/{userKey}?status=active
	userGroups := notifservices.LocateUserGroups(ctx, "u-member")
	if len(userGroups) != 1 || userGroups[0].GroupKey != "g-main" || userGroups[0].Group.Handle != "main" {
		t.Errorf("LocateUserGroups = %+v, want only g-main (active)", userGroups)
	}

	// LocateMembershipsInterval -> GET /groups/user/{userKey} interval + status
	invites := notifservices.LocateMembershipsInterval(ctx, "u-member", "invited",
		"2026-05-01T00:00:00Z", "2026-07-01T00:00:00Z")
	if len(invites) != 1 {
		t.Fatalf("LocateMembershipsInterval = %d, want 1", len(invites))
	}
	if invites[0].GroupKey != "g-sub" || invites[0].Status != "invited" || invites[0].Group.Handle != "sub" {
		t.Errorf("invitation = %+v", invites[0])
	}

	// LocateNewMembersOverInterval -> GET /groups/{groupKey}/members
	newMembers := notifservices.LocateNewMembersOverInterval(ctx, "g-main", "active",
		"2026-05-01T00:00:00Z", "2026-07-01T00:00:00Z")
	if len(newMembers) != 1 || newMembers[0].UserKey != "u-new" {
		t.Errorf("LocateNewMembersOverInterval = %+v, want only u-new", newMembers)
	}

	// GetParentGroup -> GET /groups/info (parentKey) + parent summary
	parent := notifservices.GetParentGroup(ctx, "g-sub")
	if parent.ConnectionType != "Parent" {
		t.Fatalf("GetParentGroup(g-sub) type = %q, want Parent", parent.ConnectionType)
	}
	if parent.ConnectedGroup.Key != "g-main" || parent.ConnectedGroup.Handle != "main" {
		t.Errorf("parent = %+v, want g-main/main", parent.ConnectedGroup)
	}

	// GetNewSubGroups -> GET /groups/{groupKey}/subgroups (interval)
	newSubs := notifservices.GetNewSubGroups(ctx, "g-main",
		"2026-05-01T00:00:00Z", "2026-07-01T00:00:00Z")
	if len(newSubs) != 1 || newSubs[0].ConnectedGroup.Key != "g-sub" {
		t.Errorf("GetNewSubGroups = %+v, want [g-sub]", newSubs)
	}
}
