package transformers

import (
	"fmt"
	"testing"

	"github.com/ContainerSolutions/helm-convert/pkg/types"
	"github.com/kylelemons/godebug/pretty"
	"sigs.k8s.io/kustomize/api/hasher"
	"sigs.k8s.io/kustomize/api/resource"
	ktypes "sigs.k8s.io/kustomize/api/types"
	"sigs.k8s.io/kustomize/kyaml/resid"
)

type testResourceFactory struct {
	*resource.Factory
}

func (f testResourceFactory) FromMap(m map[string]interface{}) *resource.Resource {
	r, err := f.Factory.FromMap(m)
	if err != nil {
		panic(err)
	}
	return r
}

type annotationsTransformerArgs struct {
	config    *ktypes.Kustomization
	resources *types.Resources
}

func TestAnnotationsRun(t *testing.T) {
	var ingress = resid.Gvk{Kind: "Ingress"}
	var deploy = resid.Gvk{Group: "apps", Version: "v1", Kind: "Deployment"}
	var rf = testResourceFactory{Factory: resource.NewFactory(&hasher.Hasher{})}

	for _, test := range []struct {
		name     string
		keys     []string
		input    *annotationsTransformerArgs
		expected *annotationsTransformerArgs
	}{
		{
			name: "it should remove matching annotations",
			keys: []string{
				"helm.sh/hook",
				"helm.sh/hook-weight",
				"remove-me",
			},
			input: &annotationsTransformerArgs{
				config: &ktypes.Kustomization{},
				resources: &types.Resources{
					ResMap: types.ResourceMap{
						resid.NewResId(ingress, "ing1"): rf.FromMap(
							map[string]interface{}{
								"apiVersion": "v1",
								"kind":       "Ingress",
								"metadata": map[string]interface{}{
									"name": "ing1",
									"annotations": map[string]interface{}{
										"kubernetes.io/ingress.class": "nginx",
									},
								},
							}),
						resid.NewResId(deploy, "deploy1"): rf.FromMap(
							map[string]interface{}{
								"apiVersion": "v1",
								"kind":       "Deployment",
								"metadata": map[string]interface{}{
									"name": "deploy1",
									"annotations": map[string]interface{}{
										"helm.sh/hook":        "pre-install",
										"helm.sh/hook-weight": "5",
									},
								},
								"spec": map[string]interface{}{
									"template": map[string]interface{}{
										"metadata": map[string]interface{}{
											"annotations": map[string]interface{}{
												"iam.amazonaws.com/role": "role-arn",
												"remove-me":              "true",
											},
										},
									},
								},
							}),
					},
				},
			},
			expected: &annotationsTransformerArgs{
				config: &ktypes.Kustomization{},
				resources: &types.Resources{
					ResMap: types.ResourceMap{
						resid.NewResId(ingress, "ing1"): rf.FromMap(
							map[string]interface{}{
								"apiVersion": "v1",
								"kind":       "Ingress",
								"metadata": map[string]interface{}{
									"name": "ing1",
									"annotations": map[string]interface{}{
										"kubernetes.io/ingress.class": "nginx",
									},
								},
							}),
						resid.NewResId(deploy, "deploy1"): rf.FromMap(
							map[string]interface{}{
								"apiVersion": "v1",
								"kind":       "Deployment",
								"metadata": map[string]interface{}{
									"name":        "deploy1",
									"annotations": map[string]interface{}{},
								},
								"spec": map[string]interface{}{
									"template": map[string]interface{}{
										"metadata": map[string]interface{}{
											"annotations": map[string]interface{}{
												"iam.amazonaws.com/role": "role-arn",
											},
										},
									},
								},
							}),
					},
				},
			},
		},
	} {
		t.Run(fmt.Sprintf("%s", test.name), func(t *testing.T) {
			lt := NewAnnotationsTransformer(test.keys)
			err := lt.Transform(test.input.config, test.input.resources)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if diff := pretty.Compare(test.input.config, test.expected.config); diff != "" {
				t.Errorf("%s, diff: (-got +want)\n%s", test.name, diff)
			}

			if diff := pretty.Compare(test.input.resources, test.expected.resources); diff != "" {
				t.Errorf("%s, diff: (-got +want)\n%s", test.name, diff)
			}
		})
	}
}
