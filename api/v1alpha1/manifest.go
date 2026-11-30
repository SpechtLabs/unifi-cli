package v1alpha1

const (
	// Group is the API group of every unifi-cli manifest.
	Group = "network.unifi.specht-labs.de"

	// Version is the version of the manifest envelope.
	Version = "v1alpha1"

	// APIVersion is the value of a manifest's apiVersion field.
	APIVersion = Group + "/" + Version

	// ConfigAPIVersion is the apiVersion of the configuration and theme files.
	ConfigAPIVersion = "unifi.specht-labs.de/" + Version
)

// Kind names a manifest kind such as "Network" or "WifiBroadcast".
type Kind string

// Metadata identifies a manifest's object.
type Metadata struct {
	// Name is the object's human name, unique per kind and site. Apply matches
	// existing objects by it.
	Name string `json:"name" yaml:"name"`

	// Site is the name of the site the object belongs to. Empty means the site
	// of the current context.
	Site string `json:"site,omitempty" yaml:"site,omitempty"`

	// ID is the controller-assigned identifier. It is informational: exports
	// omit it by default so manifests stay portable between controllers.
	ID string `json:"id,omitempty" yaml:"id,omitempty"`

	// Annotations carries free-form notes that unifi-cli does not interpret.
	Annotations map[string]string `json:"annotations,omitempty" yaml:"annotations,omitempty"`
}

// Manifest is one configuration object in Kubernetes API style. Spec holds the
// controller's own representation of the object without server-managed
// fields, so a manifest that was exported can be applied again unchanged.
type Manifest struct {
	// APIVersion is always APIVersion.
	APIVersion string `json:"apiVersion" yaml:"apiVersion"`

	// Kind selects the resource type.
	Kind Kind `json:"kind" yaml:"kind"`

	// Metadata identifies the object.
	Metadata Metadata `json:"metadata" yaml:"metadata"`

	// Spec is the desired configuration.
	Spec map[string]any `json:"spec" yaml:"spec"`

	// Status holds the fields the controller manages itself, such as a
	// voucher's code or an object's origin. It is informational: applying a
	// manifest ignores it and exports leave it out.
	Status map[string]any `json:"status,omitempty" yaml:"status,omitempty"`
}
