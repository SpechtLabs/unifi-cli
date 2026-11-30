package v1alpha1

import "time"

// Site is one UniFi Network site.
type Site struct {
	// ID is the site's identifier in the official integration API.
	ID string `json:"id" yaml:"id"`

	// Name is the site's display name.
	Name string `json:"name" yaml:"name"`

	// InternalReference is the short key the controller's internal API uses
	// for the site, "default" on single-site controllers.
	InternalReference string `json:"internalReference" yaml:"internalReference"`
}

// Info describes the controller application.
type Info struct {
	// ApplicationVersion is the UniFi Network version.
	ApplicationVersion string `json:"applicationVersion" yaml:"applicationVersion"`
}

// Console is a UniFi OS console (or self-hosted controller) known to a
// UniFi Site Manager account.
type Console struct {
	// ID is the console's host identifier, used to address it through the
	// cloud connector.
	ID string `json:"id" yaml:"id"`

	// Name is the console's display name.
	Name string `json:"name" yaml:"name"`

	// Model is the hardware model, for example "UDM Pro Max".
	Model string `json:"model" yaml:"model"`

	// Version is the UniFi OS version.
	Version string `json:"version" yaml:"version"`

	// IPAddress is the console's reported WAN address.
	IPAddress string `json:"ipAddress" yaml:"ipAddress"`

	// Online reports whether the console is connected to the cloud.
	Online bool `json:"online" yaml:"online"`

	// Owner reports whether the account owns the console.
	Owner bool `json:"owner" yaml:"owner"`

	// LastSeen is when the console last reported state.
	LastSeen time.Time `json:"lastSeen" yaml:"lastSeen"`
}

// Admin is an administrator account on a controller.
type Admin struct {
	// ID is the administrator's identifier.
	ID string `json:"id" yaml:"id"`

	// Name is the login name.
	Name string `json:"name" yaml:"name"`

	// Email is the administrator's e-mail address.
	Email string `json:"email" yaml:"email"`

	// Role is the role on the site, for example "admin" or "readonly".
	Role string `json:"role" yaml:"role"`

	// SuperAdmin reports whether the administrator owns the controller.
	SuperAdmin bool `json:"superAdmin" yaml:"superAdmin"`

	// LastLogin is when the administrator last signed in.
	LastLogin time.Time `json:"lastLogin" yaml:"lastLogin"`
}
