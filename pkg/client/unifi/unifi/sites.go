package unifi

import (
	"context"
	"net/http"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// Info implements unifi.Client.
func (client *Client) Info(ctx context.Context) (api.Info, humane.Error) {
	var info api.Info
	if err := client.transport.Do(ctx, http.MethodGet, integrationRoot+"/info", nil, nil, &info); err != nil {
		return api.Info{}, humane.Wrap(err, "The controller's application information cannot be read.",
			"Run `unifi ctx get` to check the controller's address.",
			"Check that the UniFi Network application is version 9.0 or newer and that the API key is valid.")
	}

	return info, nil
}

// Sites implements unifi.Client.
func (client *Client) Sites(ctx context.Context) ([]api.Site, humane.Error) {
	sink := &siteSink{all: []api.Site{}}
	if err := client.listInto(ctx, integrationRoot+"/sites", sink); err != nil {
		return nil, humane.Wrap(err, "The controller's sites cannot be listed.",
			"Run `unifi ctx get` to check the controller's address.",
			"Check that the API key is valid with `unifi login`.")
	}

	return sink.all, nil
}

// siteSink collects the pages of the site list.
type siteSink struct {
	all  []api.Site
	part []api.Site
}

func (sink *siteSink) chunk() any {
	sink.part = nil

	return &sink.part
}

func (sink *siteSink) keep() int {
	sink.all = append(sink.all, sink.part...)

	return len(sink.part)
}

// legacyAdmin is an administrator of the internal API.
type legacyAdmin struct {
	ID        string `json:"_id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	IsSuper   bool   `json:"is_super"`
	LastLogin number `json:"last_login"`
	Roles     []struct {
		Role     string `json:"role"`
		SiteName string `json:"site_name"`
	} `json:"roles"`
}

// consoleUser is an administrator of a UniFi OS console, from the users
// application.
type consoleUser struct {
	UniqueID  string `json:"unique_id"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	Email     string `json:"email"`
	UserEmail string `json:"user_email"`
	LoginTime number `json:"login_time"`
	Roles     []struct {
		Name       string `json:"name"`
		SystemRole bool   `json:"system_role"`
		SystemKey  string `json:"system_key"`
	} `json:"roles"`
	Scopes []string `json:"scopes"`
}

// Admins implements unifi.Client. A UniFi OS console keeps its
// administrators in the users application; self-hosted controllers, and
// consoles that do not answer there, list them through the internal API.
func (client *Client) Admins(ctx context.Context, site api.Site) ([]api.Admin, humane.Error) {
	if admins := client.consoleAdmins(ctx); len(admins) > 0 {
		return admins, nil
	}

	var wire []legacyAdmin
	if err := client.legacyGet(ctx, "/api/stat/admin", &wire); err != nil {
		return nil, humane.Wrap(err, "The controller's administrators cannot be listed.",
			"Use the API key of an administrator who may manage administrators; view-only keys cannot list them.",
			"This uses the controller's internal API, which a cloud connector or an older controller may not expose.")
	}

	admins := make([]api.Admin, 0, len(wire))
	for _, entry := range wire {
		admins = append(admins, convertAdmin(entry, site))
	}

	return admins, nil
}

// consoleAdmins lists the console's users. It returns nothing when the
// client does not talk to a console or the users application has no answer.
func (client *Client) consoleAdmins(ctx context.Context) []api.Admin {
	if client.users == nil {
		return nil
	}

	var response struct {
		Data []consoleUser `json:"data"`
	}

	if err := client.users.Do(optional(ctx), http.MethodGet, "/api/v2/users", nil, nil, &response); err != nil {
		client.degraded(ctx, err, "the console's users application", "the internal API")

		return nil
	}

	admins := make([]api.Admin, 0, len(response.Data))
	for _, user := range response.Data {
		admins = append(admins, convertConsoleUser(user))
	}

	return admins
}

func convertConsoleUser(user consoleUser) api.Admin {
	admin := api.Admin{ID: user.UniqueID, Name: user.Username, Email: user.Email, Role: "custom"}

	if admin.Name == "" {
		admin.Name = user.FullName
	}

	if admin.Email == "" {
		admin.Email = user.UserEmail
	}

	if user.LoginTime > 0 {
		admin.LastLogin = time.Unix(user.LoginTime.int64(), 0).UTC()
	}

	for _, role := range user.Roles {
		label := strings.ToLower(role.SystemKey + " " + role.Name)
		if strings.Contains(label, "owner") || strings.Contains(label, "super") {
			admin.SuperAdmin = true
		}

		if role.SystemRole && admin.Role == "custom" {
			admin.Role = systemRoleName(role.SystemKey, role.Name)
		}
	}

	if readOnlyScopes(user.Scopes) {
		admin.Role = "readonly"
	}

	return admin
}

// systemRoleName is a readable name for a built-in role.
func systemRoleName(key, name string) string {
	if key != "" {
		return strings.ToLower(key)
	}

	return strings.ToLower(name)
}

// readOnlyScopes reports whether scopes allow reading but nothing else.
func readOnlyScopes(scopes []string) bool {
	reads := false

	for _, scope := range scopes {
		if strings.HasPrefix(scope, "write:") || strings.HasPrefix(scope, "admin:") {
			return false
		}

		reads = reads || strings.HasPrefix(scope, "read:")
	}

	return reads
}

func convertAdmin(entry legacyAdmin, site api.Site) api.Admin {
	admin := api.Admin{ID: entry.ID, Name: entry.Name, Email: entry.Email, Role: entry.Role, SuperAdmin: entry.IsSuper}

	for _, role := range entry.Roles {
		if admin.Role == "" || role.SiteName == internalReference(site) {
			admin.Role = role.Role
		}
	}

	if admin.Role == "" && admin.SuperAdmin {
		admin.Role = "admin"
	}

	if entry.LastLogin > 0 {
		admin.LastLogin = time.Unix(entry.LastLogin.int64(), 0).UTC()
	}

	return admin
}

// namesByID fetches an internal collection and maps identifiers to names.
func (client *Client) namesByID(ctx context.Context, site api.Site, path string) (map[string]string, humane.Error) {
	var entries []named
	if err := client.legacyGet(ctx, legacyPath(site)+"/"+path, &entries); err != nil {
		return nil, err
	}

	names := make(map[string]string, len(entries))
	for _, entry := range entries {
		names[entry.ID] = entry.Name
	}

	return names, nil
}
