package integration

import (
	"net/http/httptest"
	"os"
	"testing"

	respapi "github.com/SocialRoots/rootshoot-responsecapture.git/pkg/api"
	respweb "github.com/SocialRoots/rootshoot-responsecapture.git/pkg/web"
	respsettings "github.com/SocialRoots/rootshoot-responsecapture.git/settings"
	groupsapi "github.com/SocialRoots/rootshoot-groups.git/pkg/api"
	groupsweb "github.com/SocialRoots/rootshoot-groups.git/pkg/web"
	groupssettings "github.com/SocialRoots/rootshoot-groups.git/settings"
	utilsdb "github.com/SocialRoots/rootshoots-utils/db"
)

var (
	groupsServerURL    string
	responsesServerURL string
)

func TestMain(m *testing.M) {
	// Isolated GROUPS test DB.
	groupsDB, cleanupGroups := utilsdb.SetupTestDB("intgroups", utilsdb.TestConfig{
		BaseDBName:        groupssettings.PostgresDBName,
		Host:              groupssettings.PostgresHost,
		Port:              groupssettings.PostgresPort,
		User:              groupssettings.PostgresUser,
		Password:          groupssettings.PostgresPassword,
		MigrateScriptPath: "../modules/RS-GROUPS/scripts/migrate.sh",
	})
	groupssettings.PostgresDBName = groupsDB

	// Isolated RESPONSES test DB.
	responsesDB, cleanupResponses := utilsdb.SetupTestDB("intresponses", utilsdb.TestConfig{
		BaseDBName:        respsettings.PostgresDBName,
		Host:              respsettings.PostgresHost,
		Port:              respsettings.PostgresPort,
		User:              respsettings.PostgresUser,
		Password:          respsettings.PostgresPassword,
		MigrateScriptPath: "../modules/RS-RESPONSES/scripts/migrate.sh",
	})
	respsettings.PostgresDBName = responsesDB

	// Boot the real GROUPS HTTP surface (same wiring as cmd/web/main.go).
	groupsEngine := groupsweb.NewServer(groupsweb.ServerConfig{Env: "test"}).GinEngine()
	groupsapi.RegisterPublicAPI(groupsEngine, groupsapi.NewGroupsHandler())
	groupsSrv := httptest.NewServer(groupsEngine)
	groupsServerURL = groupsSrv.URL

	// Boot the real RESPONSES HTTP surface.
	respEngine := respweb.NewServer(respweb.ServerConfig{Env: "test"}).GinEngine()
	respapi.RegisterPublicAPI(respEngine, respapi.NewHandler())
	respSrv := httptest.NewServer(respEngine)
	responsesServerURL = respSrv.URL

	code := m.Run()

	groupsSrv.Close()
	respSrv.Close()
	cleanupGroups()
	cleanupResponses()
	os.Exit(code)
}
