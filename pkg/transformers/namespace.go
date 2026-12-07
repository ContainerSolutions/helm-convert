package transformers

import (
	"github.com/ContainerSolutions/helm-convert/pkg/types"
	ktypes "sigs.k8s.io/kustomize/api/types"
)

type namespaceTransformer struct{}

var _ Transformer = &namespaceTransformer{}

// NewNamespaceTransformer constructs a namespaceTransformer.
func NewNamespaceTransformer() Transformer {
	return &namespaceTransformer{}
}

// Transform set the namespace if all resources have the same namespace
func (t *namespaceTransformer) Transform(config *ktypes.Kustomization, resources *types.Resources) error {
	var namespace string
	for _, res := range resources.ResMap {
		resNamespace, err := res.GetFieldValue("metadata.namespace")
		if err != nil {
			continue
		}
		resNamespaceString, ok := resNamespace.(string)
		if !ok {
			continue
		}

		if namespace != "" && namespace != resNamespaceString {
			return nil
		}

		namespace = resNamespaceString
	}

	if namespace != "" {
		// Delete the namespace key if it is globally set
		for id, res := range resources.ResMap {
			_, err := res.GetFieldValue("metadata.namespace")
			if err != nil {
				continue
			}

			obj, err := resources.ResMap[id].Map()
			if err != nil {
				continue
			}
			metadata := obj["metadata"].(map[string]interface{})
			delete(metadata, "namespace")
			if err := types.SetResourceMap(res, obj); err != nil {
				continue
			}
		}

		config.Namespace = namespace
	}

	return nil
}
