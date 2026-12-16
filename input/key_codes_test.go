package input

import "testing"

// The browser and Android find a letter or a digit by its offset from KeyA or Key0.
func TestLettersAndDigitsRunInOrder(test *testing.T) {
	if KeyZ-KeyA != 'Z'-'A' {
		test.Errorf("KeyZ is %d keys after KeyA, want %d", KeyZ-KeyA, 'Z'-'A')
	}
	if Key9-Key0 != '9'-'0' {
		test.Errorf("Key9 is %d keys after Key0, want %d", Key9-Key0, '9'-'0')
	}
}
