package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"k8s.io/utils/ptr"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	examplev1alpha1 "dev.upbound.io/models/io/upbound/example/v1alpha1"
)

// An object is a resource, or a part of one, as a plain map: unlike the typed
// models it can carry an expression key.
type object = map[string]any

// An app is the name and the namespace of a GlobalApp.
type app struct{ name, namespace string }

// A testCase is a GlobalApp, what is observed of it, and what it renders.
type testCase struct {
	name string
	app  app

	file       string // the GlobalApp's file; without one, parameters is its spec
	parameters object

	earlierStatus object   // the status that an earlier reconcile has left
	observed      []object // the observed composed objects

	// want are the composed objects, in the order of apiVersion and kind. There
	// must be no other one.
	want []object

	wantParameters object // the GlobalApp's spec with the defaults of the API
	wantStatus     status
	wantReady      string // the status of the GlobalApp's condition Ready
}

// A status is the GlobalApp's whole status, without its conditions.
type status struct{ infrastructure, application, gslb object }

func (s status) object() object {
	return object{
		"infrastructure": s.infrastructure,
		"application":    s.application,
		"gslb":           s.gslb,
	}
}

func (c testCase) build() metav1alpha1.CompositionTest {
	spec := &metav1alpha1.CompositionTestSpec{
		CompositionPath: ptr.To("apis/globalapps/composition.yaml"),
		XrdPath:         ptr.To("apis/globalapps/definition.yaml"),
		TimeoutSeconds:  ptr.To(120),
		Validate:        ptr.To(false),
		AssertResources: ptr.To(append([]object{c.wantComposite()}, c.want...)),
	}
	if c.file != "" {
		spec.XrPath = &c.file
	} else {
		spec.Xr = ptr.To(merge(c.composite(), object{"spec": c.parameters}))
	}

	// `up test run` merges the status of xr into the rendered one, which hides
	// what the functions drop. So an earlier status isn't in xr, but in a copy of
	// it in extraResources: the functions get the copy, and the rendered status is
	// exactly what they return. With a copy, observedResources would silently not
	// be observed; the objects go into extraResources too, and the copy refers to
	// them.
	switch {
	case c.earlierStatus != nil:
		spec.ExtraResources = ptr.To(append([]object{merge(c.composite(), object{
			"spec": merge(c.parameters, object{
				"crossplane": object{"resourceRefs": references(c.observed)},
			}),
			"status": c.earlierStatus,
		})}, c.observed...))
	case len(c.observed) > 0:
		spec.ObservedResources = &c.observed
	}

	return metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: &c.name},
		Spec:       spec,
	}
}

// composite is the GlobalApp without spec and status.
func (c testCase) composite() object {
	return object{
		"apiVersion": string(examplev1alpha1.GlobalAppAPIVersionexampleUpboundIoV1Alpha1),
		"kind":       string(examplev1alpha1.GlobalAppKindGlobalApp),
		"metadata":   object{"name": c.app.name, "namespace": c.app.namespace},
	}
}

// wantComposite is the rendered GlobalApp. A list matches only as a whole, so a
// composed object that isn't in want fails on the resourceRefs.
func (c testCase) wantComposite() object {
	return merge(c.composite(), object{
		"spec": merge(c.wantParameters, object{
			"crossplane": object{"resourceRefs": references(c.want)},
		}),
		"status": merge(exact(c.wantStatus.object()), object{
			"(sort(keys(@)))":                       []string{"application", "conditions", "gslb", "infrastructure"},
			"(conditions[?type == 'Ready'].status)": []string{c.wantReady},
		}),
	})
}

func references(objects []object) []object {
	refs := make([]object, 0, len(objects))
	for _, o := range objects {
		refs = append(refs, object{
			"apiVersion": o["apiVersion"],
			"kind":       o["kind"],
			"name":       o["metadata"].(object)["name"],
		})
	}
	return refs
}

// merge is a new map with the keys of all parts. Where two parts have the same
// key, the later one counts.
func merge(parts ...object) object {
	out := object{}
	for _, p := range parts {
		maps.Copy(out, p)
	}
	return out
}

// exact is want, a typed model or a map, as an assertion that is whole. An
// assertion ignores the keys it doesn't name, so exact adds to each map, at every
// level, a check that the map has just these keys.
func exact(want any) object {
	// Through JSON every map is an object and every list a []any, and the fields
	// of a model that aren't set are gone.
	var o object
	bs, err := json.Marshal(want)
	if err == nil {
		err = json.Unmarshal(bs, &o)
	}
	if err != nil {
		panic(fmt.Sprintf("converting %T: %v", want, err))
	}
	return exactValue(o).(object)
}

func exactValue(want any) any {
	switch v := want.(type) {
	case object:
		out := object{"(sort(keys(@)))": slices.Sorted(maps.Keys(v))}
		for key, item := range v {
			out[key] = exactValue(item)
		}
		return out
	case []any:
		out := make([]any, 0, len(v))
		for _, item := range v {
			out = append(out, exactValue(item))
		}
		return out
	default:
		return want
	}
}
