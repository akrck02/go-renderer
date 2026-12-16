package input

// Key is a backend-independent key code.
type Key int

// The keys a State knows, named for what is printed on them on a US keyboard; KeyUnknown is any
// other key. The letters and the digits run in order, A to Z and 0 to 9, so a platform can find
// one by its offset from KeyA or Key0.
const (
	KeyUnknown Key = iota
	KeyA
	KeyB
	KeyC
	KeyD
	KeyE
	KeyF
	KeyG
	KeyH
	KeyI
	KeyJ
	KeyK
	KeyL
	KeyM
	KeyN
	KeyO
	KeyP
	KeyQ
	KeyR
	KeyS
	KeyT
	KeyU
	KeyV
	KeyW
	KeyX
	KeyY
	KeyZ
	Key0
	Key1
	Key2
	Key3
	Key4
	Key5
	Key6
	Key7
	Key8
	Key9
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeySpace
	KeyTab
	KeyEnter
	KeyEscape
	KeyShift
	KeyControl
	KeyAlt
	KeyPlus
	KeyMinus
	KeyPageUp
	KeyPageDown
	KeyLeftBracket
	KeyRightBracket
	KeyComma
	KeyPeriod
	KeyBackspace
	KeyDelete
	KeyHome
	KeyEnd
	KeySuper // the Command key on a Mac, the Windows key elsewhere
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	keyCount
)

func isValidKey(key Key) bool { return key > KeyUnknown && key < keyCount }
