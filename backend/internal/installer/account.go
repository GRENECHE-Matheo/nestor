package installer

import (
	"regexp"
	"strings"

	"getarcane.dev/types/v3"
)

var piHolePassword = regexp.MustCompile(`(?m)^( +FTLCONF_webserver_api_password:)[ \t]*["'][^"'$\n]*["'][ \t]*$`)

// Only augment known first-run images and shapes. An existing account setting always wins.
func withFirstAccount(id, compose string) string {
	switch {
	case id == "nginx-proxy-manager" && strings.Contains(compose, "jc21/nginx-proxy-manager:") && !strings.Contains(compose, "INITIAL_ADMIN_"):
		return strings.Replace(compose, "      DISABLE_IPV6:", `      INITIAL_ADMIN_EMAIL: ${INITIAL_ADMIN_EMAIL}
      INITIAL_ADMIN_PASSWORD: ${INITIAL_ADMIN_PASSWORD}
      DISABLE_IPV6:`, 1)
	case id == "paperless-ngx" && strings.Contains(compose, "ghcr.io/paperless-ngx/paperless-ngx:") && !strings.Contains(compose, "PAPERLESS_ADMIN_"):
		return strings.Replace(compose, "      PAPERLESS_REDIS:", `      PAPERLESS_ADMIN_USER: ${PAPERLESS_ADMIN_USER:-admin}
      PAPERLESS_ADMIN_PASSWORD: ${PAPERLESS_ADMIN_PASSWORD}
      PAPERLESS_REDIS:`, 1)
	case id == "pi-hole" && strings.Contains(compose, "pihole/pihole:"):
		return piHolePassword.ReplaceAllString(compose, `${1} $${WEB_PASSWORD}`)
	default:
		return compose
	}
}

func (f *filler) account() *types.InstallAccount {
	if f.credentials == nil || f.loginSecret == "" {
		return nil
	}
	var login, email string
	for _, key := range f.order {
		if adminUser.MatchString(key) || (key == "USERNAME" && f.loginSecret == "PASSWORD") {
			login = key
			break
		}
		if emailKey.MatchString(key) && strings.Contains(key, "ADMIN") {
			email = key
		}
	}
	if login == "" {
		login = email
	}
	username := f.values[login]
	if login == "" && f.appID == "photoprism" {
		username = "admin"
	}
	return &types.InstallAccount{Login: login, Secret: f.loginSecret, Username: username, Email: login != "" && login == email}
}
