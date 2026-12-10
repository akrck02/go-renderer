# platform/android/callmain

```go
import "github.com/akrck02/go-renderer/platform/android/callmain"
```

> Built only with `GOOS=android`.

Package callmain starts a program's main function inside a shared library.
A program built for Android is a shared library (-buildmode=c-shared) that the
system loads into an activity, and Go does not run main.main there by itself:
the activity's start finds it by name and calls it here. It is a package of its
own because it holds Go assembly, which a package using cgo cannot.

### Functions

| Function | |
|---|---|
| `func Call(code uintptr)` | Call calls a function that takes nothing and returns nothing, by the address of its code. |

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
