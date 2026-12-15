// Package manifest provides a permissive typed view of an airchain
// node manifest sufficient for the rendering needs of `inspect`.
//
// We intentionally avoid mirroring the full JSON Schema here: the
// schema is the source of truth for shape validation, and the struct
// is just a friendly accessor for the fields `inspect` actually
// renders. Unknown fields are tolerated.
package manifest

// Manifest is the top-level shape of an airchain node manifest.
type Manifest struct {
	APIVersion string   `yaml:"apiVersion" json:"apiVersion"`
	Kind       string   `yaml:"kind"       json:"kind"`
	Metadata   Metadata `yaml:"metadata"   json:"metadata"`
	Spec       Spec     `yaml:"spec"       json:"spec"`
}

// Metadata covers metadata.* fields.
//
// metadata.license accepts both the SPDX string form and the
// structured object form; we keep the parsed value as a generic
// any so the inspect renderer can branch on the runtime type without
// needing yaml.Node-level introspection.
type Metadata struct {
	Ref             string              `yaml:"ref"             json:"ref"`
	Name            string              `yaml:"name"            json:"name"`
	Version         string              `yaml:"version"         json:"version"`
	ManifestVersion string              `yaml:"manifestVersion" json:"manifestVersion"`
	Publisher       string              `yaml:"publisher"       json:"publisher"`
	License         any                 `yaml:"license"         json:"license"`
	Image           *MetadataImage      `yaml:"image"           json:"image"`
	Deprecated      *MetadataDeprecated `yaml:"deprecated"      json:"deprecated"`
	Homepage        string              `yaml:"homepage"        json:"homepage"`
	Description     string              `yaml:"description"     json:"description"`
	Tags            []string            `yaml:"tags"            json:"tags"`
}

// MetadataLicense models the structured metadata.license object.
// Use [Metadata.SourceLicense] for the SPDX string form.
type MetadataLicense struct {
	Kind     string `yaml:"kind"      json:"kind"`
	Summary  string `yaml:"summary"   json:"summary"`
	TermsURL string `yaml:"terms_url" json:"terms_url"`
	Contact  string `yaml:"contact"   json:"contact"`
}

// MetadataImage models the metadata.image canonical reference.
type MetadataImage struct {
	Ref string `yaml:"ref" json:"ref"`
}

// MetadataDeprecated models the metadata.deprecated block. Absent means
// the node is current; present means a new or edited graph may not use
// it (airchain-spec rule 12), and Replacement says what to use instead.
type MetadataDeprecated struct {
	Since       string `yaml:"since"       json:"since"`
	Reason      string `yaml:"reason"      json:"reason"`
	Replacement string `yaml:"replacement" json:"replacement"`
}

// SourceLicense returns the SPDX string form of metadata.license, or ""
// if the manifest carries the structured object form (or no license).
func (m Metadata) SourceLicense() string {
	if s, ok := m.License.(string); ok {
		return s
	}
	return ""
}

// StructuredLicense returns the structured metadata.license, or nil if
// the manifest uses the SPDX string form (or no license).
func (m Metadata) StructuredLicense() *MetadataLicense {
	switch v := m.License.(type) {
	case map[string]any:
		ml := &MetadataLicense{}
		if s, ok := v["kind"].(string); ok {
			ml.Kind = s
		}
		if s, ok := v["summary"].(string); ok {
			ml.Summary = s
		}
		if s, ok := v["terms_url"].(string); ok {
			ml.TermsURL = s
		}
		if s, ok := v["contact"].(string); ok {
			ml.Contact = s
		}
		return ml
	case map[any]any:
		ml := &MetadataLicense{}
		if s, ok := v["kind"].(string); ok {
			ml.Kind = s
		}
		if s, ok := v["summary"].(string); ok {
			ml.Summary = s
		}
		if s, ok := v["terms_url"].(string); ok {
			ml.TermsURL = s
		}
		if s, ok := v["contact"].(string); ok {
			ml.Contact = s
		}
		return ml
	}
	return nil
}

// Spec covers spec.* fields used by inspect.
type Spec struct {
	Role             string            `yaml:"role"            json:"role"`
	Provisioning     Provisioning      `yaml:"provisioning"    json:"provisioning"`
	Requires         []string          `yaml:"requires"        json:"requires"`
	RuntimePackages  []RuntimePackage  `yaml:"runtimePackages" json:"runtimePackages"`
	ExternalServices []ExternalService `yaml:"externalServices" json:"externalServices"`
	Inputs           []Port            `yaml:"inputs"          json:"inputs"`
	Outputs          []Port            `yaml:"outputs"         json:"outputs"`
	Config           []ConfigParam     `yaml:"config"          json:"config"`
	Integrations     map[string]any    `yaml:"integrations"    json:"integrations"`
	License          *License          `yaml:"license"         json:"license"`
	UI               *UI               `yaml:"ui"              json:"ui"`
	Actions          []Action          `yaml:"actions"         json:"actions"`
	Health           *Health           `yaml:"health"          json:"health"`
}

// RuntimePackage models a spec.runtimePackages[] entry: files (model
// weights, a licensed library) the runtime delivers beside the node's
// images, either as a read-only volume ("volume") or placed before the
// node starts ("prestart").
type RuntimePackage struct {
	ID        string `yaml:"id"        json:"id"`
	Kind      string `yaml:"kind"      json:"kind"`
	Ref       string `yaml:"ref"       json:"ref"`
	MountPath string `yaml:"mountPath" json:"mountPath"`
	Optional  bool   `yaml:"optional"  json:"optional"`
}

// ExternalService models a spec.externalServices[] entry: a service
// outside the runtime the node calls at run time.
type ExternalService struct {
	Kind     string `yaml:"kind"     json:"kind"`
	Name     string `yaml:"name"     json:"name"`
	Provider string `yaml:"provider" json:"provider"`
	Endpoint string `yaml:"endpoint" json:"endpoint"`
	TermsURL string `yaml:"terms_url" json:"terms_url"`
	Purpose  string `yaml:"purpose"  json:"purpose"`
	DataSent string `yaml:"dataSent" json:"dataSent"`
}

// Provisioning carries spec.provisioning.
type Provisioning struct {
	Type      string    `yaml:"type"      json:"type"`
	Image     string    `yaml:"image"     json:"image"`
	Sidecars  []Sidecar `yaml:"sidecars"  json:"sidecars"`
	Platforms []string  `yaml:"platforms" json:"platforms"`
}

// Sidecar models a spec.provisioning.sidecars[] entry: a container of
// the node beside the main one.
type Sidecar struct {
	ID      string `yaml:"id"      json:"id"`
	Image   string `yaml:"image"   json:"image"`
	Purpose string `yaml:"purpose" json:"purpose"`
}

// Port models a spec.inputs[] / spec.outputs[] entry.
type Port struct {
	ID          string `yaml:"id"          json:"id"`
	DisplayName string `yaml:"displayName" json:"displayName"`
	Required    bool   `yaml:"required"    json:"required"`
	Media       Media  `yaml:"media"       json:"media"`
}

// Media is the structured media-type declaration on a port.
// RequiresSdkExtension names the MXL SDK extension, as
// <vendor>-<extension>/<major>, without which flows of this type cannot
// be read or written; empty asserts stock-SDK compatibility.
type Media struct {
	Type                 string `yaml:"type"                 json:"type"`
	RequiresSdkExtension string `yaml:"requiresSdkExtension" json:"requiresSdkExtension"`
}

// ConfigParam covers spec.config[] entries.
type ConfigParam struct {
	ID          string `yaml:"id"          json:"id"`
	DisplayName string `yaml:"displayName" json:"displayName"`
	Type        string `yaml:"type"        json:"type"`
	Required    bool   `yaml:"required"    json:"required"`
}

// License carries spec.license: the run-time entitlement block.
type License struct {
	Entitlement *Entitlement `yaml:"entitlement" json:"entitlement"`
}

// Entitlement models the spec.license.entitlement block in IAMT
// Dynamic Software Licensing vocabulary: Model is none, byol or dsl;
// OnMissingLicense is STOP or DEGRADE.
type Entitlement struct {
	Model            string `yaml:"model"            json:"model"`
	OnMissingLicense string `yaml:"onMissingLicense" json:"onMissingLicense"`
}

// UI carries the spec.ui block.
type UI struct {
	DisplayName      string `yaml:"displayName"      json:"displayName"`
	ShortDescription string `yaml:"shortDescription" json:"shortDescription"`
}

// Action carries spec.actions[] entries.
type Action struct {
	ID          string `yaml:"id"          json:"id"`
	DisplayName string `yaml:"displayName" json:"displayName"`
}

// Health captures the bits inspect reports.
type Health struct {
	Probes  []map[string]any `yaml:"probes"  json:"probes"`
	Metrics []map[string]any `yaml:"metrics" json:"metrics"`
	Events  []map[string]any `yaml:"events"  json:"events"`
}
