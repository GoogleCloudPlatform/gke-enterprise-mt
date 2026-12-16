package gce

import (
	"fmt"
	"regexp"
	"strings"

	providerconfigv1 "github.com/GoogleCloudPlatform/gke-enterprise-mt/pkg/apis/providerconfig/v1"
)

var (
	// computeAPIPrefixRE matches the default Compute API base URLs.
	computeAPIPrefixRE = regexp.MustCompile(`^https://(?:www|compute)\.googleapis\.com/compute/[a-z0-9_]+/`)
	// networkPathRE matches a relative Compute network path and captures the
	// project.
	networkPathRE = regexp.MustCompile(`^projects/([^/]+)/global/networks/[a-z](?:[-a-z0-9]{0,61}[a-z0-9])?$`)
	// projectIDRE matches a GCP project ID in GCP's permissive format, which
	// includes legacy short and domain-scoped (`example.com:my-project`) IDs. It
	// captures the ID without the domain.
	projectIDRE = regexp.MustCompile(`^(?:[a-z0-9](?:[-a-z0-9.]*[a-z0-9])?:)?([a-z0-9](?:[-a-z0-9]*[a-z0-9])?)$`)
	// projectNumberRE matches a GCP project number.
	projectNumberRE = regexp.MustCompile(`^[0-9]+$`)
)

// ConfCreator is an interface for creating a GCE config for a given provider config.
type ConfCreator interface {
	GCEConfForProviderConfig(providerConfig *providerconfigv1.ProviderConfig) (*Config, error)
}

// DefaultConfCreator creates a GCE config for a given provider config using a default strategy.
// For Tenant Projects, it will use /generateTenantToken.
// For a Cluster Project, it will use /generateToken.
type DefaultConfCreator struct {
	defaultConfig *Config
}

// NewDefaultConfCreator creates a new DefaultConfCreator.
func NewDefaultConfCreator(defaultConfig *Config) *DefaultConfCreator {
	return &DefaultConfCreator{
		defaultConfig: defaultConfig,
	}
}

// GCEConfForProviderConfig returns a new GCE config for the given project.
// If providerConfig is nil, it returns the default config associated with the cluster's project.
// It modifies the default configuration when a providerConfig is provided.
func (g *DefaultConfCreator) GCEConfForProviderConfig(providerConfig *providerconfigv1.ProviderConfig) (*Config, error) {
	if g.defaultConfig == nil {
		return nil, fmt.Errorf("defaultConfig is nil")
	}

	// Create a new config based on the default to avoid modifying the shared original.
	config := g.defaultConfig.DeepCopy()

	if providerConfig == nil {
		return config, nil
	}

	config.Global.ProjectID = providerConfig.Spec.ProjectID

	var err error
	config.Global.TokenURL, err = TokenURLForProviderConfig(config.Global.TokenURL, providerConfig)
	if err != nil {
		return nil, fmt.Errorf("error generating token URL: %w", err)
	}

	// Update TokenBody
	config.Global.TokenBodyRaw, err = TokenBodyForProviderConfig(config.Global.TokenBodyRaw, providerConfig)
	if err != nil {
		return nil, fmt.Errorf("error updating TokenBody: %w", err)
	}
	if config.Global.TokenBodyRaw != "" {
		config.Global.TokenBody, err = parseTokenBody(config.Global.TokenBodyRaw)
		if err != nil {
			return nil, err
		}
	} else if config.Global.TokenBody == nil {
		config.Global.TokenBody = &TokenBody{}
	}
	if config.Global.TokenBody.ProjectNumber == 0 {
		config.Global.TokenBody.ProjectNumber = int(providerConfig.Spec.ProjectNumber)
	}

	// Update NetworkName to be the last part of the network path
	if providerConfig.Spec.NetworkConfig.Network != "" {
		networkParts := strings.Split(providerConfig.Spec.NetworkConfig.Network, "/")
		config.Global.NetworkName = networkParts[len(networkParts)-1]
	}

	// Update NetworkURL (subnetwork) to be the last part of the subnetwork path
	if providerConfig.Spec.NetworkConfig.SubnetInfo.Subnetwork != "" {
		subnetworkParts := strings.Split(providerConfig.Spec.NetworkConfig.SubnetInfo.Subnetwork, "/")
		config.Global.NetworkURL = subnetworkParts[len(subnetworkParts)-1]
	}

	config.Global.NetworkProjectID, err = networkProjectID(providerConfig, config.Global.APIEndpoint)
	if err != nil {
		return nil, fmt.Errorf("resolving network project ID: %v", err)
	}

	return config, nil
}

// networkProjectID returns the ID of the project that owns the tenant VPC.
//
// When NetworkProjectNumber is unset or equals ProjectNumber, the VPC is owned
// by the tenant project and providerConfig.Spec.ProjectID is returned. This
// keeps existing same-project tenants unchanged, including those whose network
// path uses the project number.
//
// Otherwise (Shared VPC), Network must be a
// `projects/{project}/global/networks/{network}` path, optionally prefixed by
// the default Compute API base URL or by apiEndpoint, and {project} must be a
// project ID (not a number) other than the tenant project's. An error is
// returned instead of falling back to the tenant project, so a malformed
// Shared VPC configuration never targets a same-named VPC in the tenant project.
func networkProjectID(providerConfig *providerconfigv1.ProviderConfig, apiEndpoint string) (string, error) {
	spec := providerConfig.Spec
	networkProjectNumber := spec.NetworkConfig.NetworkProjectNumber
	if networkProjectNumber < 0 {
		return "", fmt.Errorf("invalid networkProjectNumber %d: must not be negative", networkProjectNumber)
	}
	if networkProjectNumber == 0 || networkProjectNumber == spec.ProjectNumber {
		return spec.ProjectID, nil
	}
	network := spec.NetworkConfig.Network
	m := networkPathRE.FindStringSubmatch(trimComputeAPIPrefix(network, apiEndpoint))
	if m == nil {
		return "", fmt.Errorf("network %q must be in the format projects/{project}/global/networks/{network} when networkProjectNumber (%d) differs from projectNumber (%d)", network, networkProjectNumber, spec.ProjectNumber)
	}
	project := m[1]
	id := projectIDRE.FindStringSubmatch(project)
	if id == nil || projectNumberRE.MatchString(id[1]) {
		return "", fmt.Errorf("network %q: %q is not a valid project ID", network, project)
	}
	if spec.ProjectNumber > 0 && project == spec.ProjectID {
		return "", fmt.Errorf("network %q is in the tenant project %q, but networkProjectNumber (%d) differs from projectNumber (%d)", network, spec.ProjectID, networkProjectNumber, spec.ProjectNumber)
	}
	return project, nil
}

// trimComputeAPIPrefix removes the Compute API base URL from a network URL. It
// accepts apiEndpoint (the configured Compute endpoint, e.g. for staging or
// other universes) and the default Compute API base URLs. Other hosts are left
// in place so that the network fails path validation.
func trimComputeAPIPrefix(network, apiEndpoint string) string {
	if endpoint := strings.TrimRight(apiEndpoint, "/") + "/"; strings.HasPrefix(endpoint, "https://") && strings.HasPrefix(network, endpoint) {
		return strings.TrimPrefix(network, endpoint)
	}
	if loc := computeAPIPrefixRE.FindStringIndex(network); loc != nil {
		return network[loc[1]:]
	}
	return network
}
