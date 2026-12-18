package scene

import "testing"

// The planner draws the ground depth map only for a material whose shading asks for it, so a
// material without a shading, or a nil one, never costs that pass.
func TestOnlyAMaterialWhoseShadingAsksReadsTheGroundDepth(test *testing.T) {
	cases := []struct {
		name     string
		material *Material
		reads    bool
	}{
		{"no material", nil, false},
		{"no shading", &Material{}, false},
		{"a shading that does not ask", &Material{Shading: &Shading{Name: "lava"}}, false},
		{"a shading that asks", &Material{Shading: &Shading{Name: "shallows", ReadsGroundDepth: true}}, true},
	}
	for _, each := range cases {
		if reads := each.material.ReadsGroundDepth(); reads != each.reads {
			test.Errorf("%s: reads the ground depth %v, want %v", each.name, reads, each.reads)
		}
	}
}
