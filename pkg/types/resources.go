package types

import (
	"sigs.k8s.io/kustomize/api/resource"
	"sigs.k8s.io/kustomize/kyaml/resid"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

type ResourceMap map[resid.ResId]*resource.Resource

func SetResourceMap(res *resource.Resource, obj map[string]interface{}) error {
	node, err := yaml.FromMap(obj)
	if err != nil {
		return err
	}
	res.RNode = *node
	return nil
}

// Resources contains a list of resources
type Resources struct {
	// ResMap contains a list of Kustomize resources
	ResMap ResourceMap

	// SourceFiles contains a list of file retrieved from either configmaps or
	// secret resources. The key being the filename, and the value its content
	SourceFiles map[string]string
}

// NewResources constructs a new Resources
func NewResources() *Resources {
	return &Resources{
		ResMap:      ResourceMap{},
		SourceFiles: make(map[string]string),
	}
}
