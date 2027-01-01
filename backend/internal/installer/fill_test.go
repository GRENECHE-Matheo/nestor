package installer

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"getarcane.dev/types/v3"
)

// Apps of the community catalogue, cut down to what Nestor fills.
const (
	actualCompose = `services:
  actual:
    image: docker.io/actualbudget/actual-server:latest
    ports:
      - "${APP_PORT:-5006}:5006"
    volumes:
      - ${BASE_PATH}/data:/data
`
	actualEnv = "APP_PORT=5006\nBASE_PATH=/data/compose/actual\n\nACTUAL_UPLOAD_FILE_SIZE_LIMIT_MB=20\n"

	vaultwardenCompose = `services:
  vaultwarden:
    image: vaultwarden/server:latest
    environment:
      DOMAIN: "https://vw.domain.tld"
    volumes:
      - /path/to/vw/data:/data/
    ports:
      - 8113:80
`

	linkwardenCompose = `services:
  linkwarden:
    image: "ghcr.io/linkwarden/linkwarden:latest"
    ports:
      - "${PORT:-3000}:3000"
    environment:
      DATABASE_URL: "postgresql://linkwarden:${DB_PASSWORD:?Set DB_PASSWORD in .env}@db:5432/linkwarden"
      NEXTAUTH_URL: "${NEXTAUTH_URL:-http://localhost:3000/api/v1/auth}"
      NEXTAUTH_SECRET: "${NEXTAUTH_SECRET:?Set NEXTAUTH_SECRET in .env}"
      MEILI_MASTER_KEY: "${MEILI_MASTER_KEY:?Set MEILI_MASTER_KEY in .env}"
  db:
    image: "postgres:16-alpine"
    environment:
      POSTGRES_PASSWORD: "${DB_PASSWORD:?Set DB_PASSWORD in .env}"
`
	linkwardenEnv = `# Replace every change-me with an independent secret before deployment.
PORT=3000
NEXTAUTH_URL=http://localhost:3000/api/v1/auth
DB_PASSWORD=change-me
NEXTAUTH_SECRET=change-me
MEILI_MASTER_KEY=change-me
DISABLE_REGISTRATION=false
`

	adguardCompose = `services:
  adguard-home:
    image: adguard/adguardhome:latest
    container_name: adguard-home
    ports:
      - "${DNS_PORT:-53}:53/tcp"
      - "${DNS_PORT:-53}:53/udp"
      - "${SETUP_PORT:-3000}:3000/tcp"
      - "${WEB_PORT:-8082}:80/tcp"
    volumes:
      - ${BASE_PATH}/work:/opt/adguardhome/work
`
	adguardEnv = "BASE_PATH=/data/compose/adguard-home\nDNS_PORT=53\nSETUP_PORT=3000\nWEB_PORT=8082\n"

	backrestCompose = `services:
  backrest:
    image: ghcr.io/garethgeorge/backrest:latest
    ports:
      - "${BIND_ADDRESS:-127.0.0.1}:${PORT:-9898}:9898"
    environment:
      TZ: ${TZ:-Etc/UTC}
    volumes:
      - ${SOURCE_PATH:-/srv/backup-source}:/userdata:ro
      - ${REPOSITORY_PATH:-/srv/backrest-repos}:/repos
`
	backrestEnv = "BIND_ADDRESS=127.0.0.1\nPORT=9898\nTZ=Etc/UTC # timezone (ex: Europe/Paris)\nSOURCE_PATH=/srv/backup-source\nREPOSITORY_PATH=/srv/backrest-repos\n"

	recyclarrCompose = `services:
  recyclarr:
    image: ghcr.io/recyclarr/recyclarr:8
    environment:
      TZ: ${TZ:-Etc/UTC}
    volumes:
      - ${BASE_PATH}/config:/config
configs:
  recyclarr-config:
    content: |
      sonarr:
        series:
          base_url: ${SONARR_URL:?Set SONARR_URL}
          api_key: ${SONARR_API_KEY:?Set SONARR_API_KEY}
`
	recyclarrEnv = "BASE_PATH=/data/compose/recyclarr\nSONARR_URL=http://your-sonarr-host:8989\nSONARR_API_KEY=replace-with-your-32-character-sonarr-api-key\nTZ=Etc/UTC\n"
)

var home = types.InstallContext{Host: "192.168.1.50", TimeZone: "Europe/Paris", Email: "me@example.com", Username: "maison"}

// newFiller gives numbered secrets, so a test can tell them apart.
func newFiller(app string, taken ...int) *filler {
	count := 0
	f := &filler{appID: app, context: home, taken: map[int]bool{}, random: func() string {
		count++
		return "secret" + strconv.Itoa(count)
	}}
	for _, port := range taken {
		f.taken[port] = true
	}
	return f
}

func envOf(t *testing.T, env string) map[string]string {
	t.Helper()
	values := map[string]string{}
	for _, line := range parseEnv(env) {
		if line.key != "" {
			values[line.key] = line.value
		}
	}
	return values
}

func TestFillKeepsAFreePortAndPutsDataInTheProject(t *testing.T) {
	app, err := newFiller("actual").fill(actualCompose, actualEnv)
	require.NoError(t, err)
	env := envOf(t, app.env)
	require.Equal(t, "5006", env["APP_PORT"])
	require.Equal(t, ".", env["BASE_PATH"])
	require.Equal(t, "20", env["ACTUAL_UPLOAD_FILE_SIZE_LIMIT_MB"])
	require.Equal(t, "http://192.168.1.50:5006", app.url)
	require.Empty(t, app.questions)
	require.Equal(t, actualCompose, app.compose)
}

func TestFillLeavesTheTermsToThePerson(t *testing.T) {
	const compose = "services:\n  minecraft:\n    image: itzg/minecraft-server\n    environment:\n      EULA: \"${EULA:-false}\"\n"
	app, err := newFiller("minecraft").fill(compose, "EULA=false\n")
	require.NoError(t, err)
	require.Equal(t, []types.InstallQuestion{{Key: "EULA", Kind: "terms", Hint: minecraftTerms, Required: true}}, app.questions)
	require.Error(t, unanswered(app.questions, map[string]string{"EULA": "false"}))

	accepted := newFiller("minecraft")
	accepted.answers = map[string]string{"EULA": "true"}
	app, err = accepted.fill(compose, "EULA=false\n")
	require.NoError(t, err)
	require.Empty(t, app.questions)
	require.Equal(t, "true", envOf(t, app.env)["EULA"])
}

func TestFillMovesATakenPort(t *testing.T) {
	app, err := newFiller("actual", 5006, 5007).fill(actualCompose, actualEnv)
	require.NoError(t, err)
	require.Equal(t, "5008", envOf(t, app.env)["APP_PORT"])
	require.Equal(t, []types.InstallPort{{Service: "actual", Host: 5008, Container: 5006, Moved: true}}, app.ports)
	require.Equal(t, "http://192.168.1.50:5008", app.url)
}

func TestFillEditsTheComposeFileItself(t *testing.T) {
	app, err := newFiller("vaultwarden", 8113).fill(vaultwardenCompose, "")
	require.NoError(t, err)
	require.Contains(t, app.compose, `DOMAIN: "http://192.168.1.50:8114"`)
	require.Contains(t, app.compose, "- ./vw/data:/data/")
	require.Contains(t, app.compose, "- 8114:80")
	require.Equal(t, "http://192.168.1.50:8114", app.url)
	require.Empty(t, app.questions)
}

func TestFillMakesIndependentSecretsAndPointsUrlsAtTheServer(t *testing.T) {
	app, err := newFiller("linkwarden").fill(linkwardenCompose, linkwardenEnv)
	require.NoError(t, err)
	env := envOf(t, app.env)
	require.Equal(t, "secret1", env["DB_PASSWORD"])
	require.Equal(t, "secret2", env["NEXTAUTH_SECRET"])
	require.Equal(t, "secret3", env["MEILI_MASTER_KEY"])
	require.Equal(t, "http://192.168.1.50:3000/api/v1/auth", env["NEXTAUTH_URL"])
	require.Equal(t, "false", env["DISABLE_REGISTRATION"])
	require.Contains(t, app.env, "# Replace every change-me")
	require.ElementsMatch(t, []string{"DB_PASSWORD", "NEXTAUTH_SECRET", "MEILI_MASTER_KEY", "NEXTAUTH_URL"}, app.filled)
	// The compose file reads the secrets from the env file: it stays as it is.
	require.Equal(t, linkwardenCompose, app.compose)
}

func TestRepickMovesAPortAndTheAddressesNamingIt(t *testing.T) {
	f := newFiller("linkwarden")
	_, err := f.fill(linkwardenCompose, linkwardenEnv)
	require.NoError(t, err)
	require.True(t, f.repick(3000))
	require.False(t, f.repick(4242))
	app := f.output()
	env := envOf(t, app.env)
	require.Equal(t, "3001", env["PORT"])
	require.Equal(t, "http://192.168.1.50:3001/api/v1/auth", env["NEXTAUTH_URL"])
	// The secrets stay: a database may already have started with them.
	require.Equal(t, "secret1", env["DB_PASSWORD"])
	require.Equal(t, "http://192.168.1.50:3001", app.url)

	f = newFiller("vaultwarden")
	_, err = f.fill(vaultwardenCompose, "")
	require.NoError(t, err)
	require.True(t, f.repick(8113))
	app = f.output()
	require.Contains(t, app.compose, "- 8114:80")
	require.Contains(t, app.compose, `DOMAIN: "http://192.168.1.50:8114"`)
}

func TestFillKeepsOnePortForBothProtocolsAndOpensTheSetup(t *testing.T) {
	f := newFiller("adguard-home", 53)
	f.containers = map[string]bool{"adguard-home": true}
	app, err := f.fill(adguardCompose, adguardEnv)
	require.NoError(t, err)
	env := envOf(t, app.env)
	require.Equal(t, "54", env["DNS_PORT"])
	require.Equal(t, "http://192.168.1.50:3000", app.url)
	require.Len(t, app.ports, 3)
	require.Contains(t, app.compose, "container_name: adguard-home-2")
}

func TestFillOpensLocalOnlyAppsToTheHomeNetworkAndAsksForMediaFolders(t *testing.T) {
	app, err := newFiller("backrest").fill(backrestCompose, backrestEnv)
	require.NoError(t, err)
	env := envOf(t, app.env)
	require.Equal(t, "0.0.0.0", env["BIND_ADDRESS"])
	require.Equal(t, "Europe/Paris", env["TZ"])
	require.Equal(t, "./repository", env["REPOSITORY_PATH"])
	require.Equal(t, "./source", env["SOURCE_PATH"])
	require.Equal(t, []types.InstallQuestion{{Key: "SOURCE_PATH", Kind: "folder", Default: "./source", Hint: "/srv/backup-source"}}, app.questions)

	f := newFiller("backrest")
	f.answers = map[string]string{"SOURCE_PATH": "/srv/photos"}
	app, err = f.fill(backrestCompose, backrestEnv)
	require.NoError(t, err)
	require.Equal(t, "/srv/photos", envOf(t, app.env)["SOURCE_PATH"])
	require.Empty(t, app.questions)
}

func TestFillAsksWhatAnotherAppGives(t *testing.T) {
	app, err := newFiller("recyclarr").fill(recyclarrCompose, recyclarrEnv)
	require.NoError(t, err)
	keys := []string{}
	for _, question := range app.questions {
		keys = append(keys, question.Key+":"+question.Kind)
	}
	require.Equal(t, []string{"SONARR_URL:url", "SONARR_API_KEY:secret"}, keys)
	require.Empty(t, app.url)
}

func TestFillGivesTheAdminAccountOnce(t *testing.T) {
	compose := "services:\n  app:\n    image: app\n    ports:\n      - \"${APP_PORT:-8080}:80\"\n"
	env := "APP_PORT=8080\nADMIN_USERNAME=\nADMIN_PASSWORD=change-me\nADMIN_EMAIL=admin@example.com\n"
	app, err := newFiller("app").fill(compose, env)
	require.NoError(t, err)
	values := envOf(t, app.env)
	require.Equal(t, "maison", values["ADMIN_USERNAME"])
	require.Equal(t, "me@example.com", values["ADMIN_EMAIL"])
	require.Equal(t, &types.InstallCredentials{Username: "maison", Password: "secret1"}, app.credentials)
}

func TestFillAsksForAnEmailItDoesNotKnow(t *testing.T) {
	f := newFiller("app")
	f.context.Email = ""
	app, err := f.fill("services:\n  app:\n    image: app\n", "ADMIN_EMAIL=\n")
	require.NoError(t, err)
	require.Equal(t, []types.InstallQuestion{{Key: "ADMIN_EMAIL", Kind: "email", Required: true}}, app.questions)
}

func TestFillAsksForARequiredSettingLeftEmpty(t *testing.T) {
	compose := "services:\n  app:\n    image: app\n    environment:\n      TITLE: ${TITLE:?}\n      MOTTO: ${MOTTO?}\n"
	f := newFiller("app")
	f.careful = true
	app, err := f.fill(compose, "TITLE=\nMOTTO=\n")
	require.NoError(t, err)
	require.Equal(t, []types.InstallQuestion{{Key: "TITLE", Kind: "text", Required: true}}, app.questions)

	installed := newFiller("app")
	installed.careful, installed.settled, installed.answers = true, map[string]bool{"TITLE": true, "MOTTO": true}, map[string]string{"TITLE": "Hello"}
	app, err = installed.fill(compose, "TITLE=\nMOTTO=\n")
	require.NoError(t, err)
	require.Empty(t, app.questions)
	require.Equal(t, "TITLE=Hello\nMOTTO=\n", app.env)
}

func TestFillKeepsTheKeyFormatsAppsWant(t *testing.T) {
	env := "APP_KEY=base64:change-me-run-openssl-rand-base64-32\nTDARR_API_KEY=tapi_replace_with_random_key_12345\n"
	app, err := newFiller("bookstack").fill("services:\n  app:\n    image: app\n", env)
	require.NoError(t, err)
	values := envOf(t, app.env)
	require.True(t, strings.HasPrefix(values["APP_KEY"], "base64:"), values["APP_KEY"])
	require.Equal(t, "tapi_secret2", values["TDARR_API_KEY"])
}

func TestEnvHelpers(t *testing.T) {
	require.Equal(t, []envLine{
		{raw: "# comment"},
		{raw: "TZ=Etc/UTC # timezone", key: "TZ", value: "Etc/UTC"},
		{raw: `NAME="a # b"`, key: "NAME", value: "a # b"},
	}, parseEnv("# comment\nTZ=Etc/UTC # timezone\nNAME=\"a # b\"\n"))
	require.Equal(t, `"/srv/mes films"`, envValue("/srv/mes films"))
	require.Equal(t, "abc", envValue("abc"))
	require.Equal(t, "${BASE_PATH:-/a}/data", volumeSource("${BASE_PATH:-/a}/data:/data:ro"))
	first, second := newSecret(), newSecret()
	require.Len(t, first, secretLength)
	require.NotEqual(t, first, second)
}
