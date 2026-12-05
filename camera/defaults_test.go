package camera

import "testing"

func TestALensTakesTheDefaultsOnlyWhereItSaysNothing(test *testing.T) {
	field, near, far := Lens{}.Projection()
	if field != DefaultFieldOfViewRadians || near != DefaultNear || far != DefaultFar {
		test.Errorf("an empty lens gives %v, %v, %v; want the defaults", field, near, far)
	}
	field, near, far = Lens{FieldOfViewRadians: 1, Near: 2, Far: 3}.Projection()
	if field != 1 || near != 2 || far != 3 {
		test.Errorf("a lens of 1, 2, 3 gives %v, %v, %v", field, near, far)
	}
}
