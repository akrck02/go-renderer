package handles

import (
	"iter"
	"maps"
	"weak"
)

// Made is the GPU objects an owner made for things a program holds (a shading's program, a data
// texture's texture), each deleted once: at the frame after the program lets go of its thing and
// the collector frees it (DeleteReleased), or when the owner is released (DeleteAll), whichever
// comes first. Without it, a program that makes such things again and again would fill the GPU
// with objects it no longer draws.
//
// It also finds a thing's object by the thing's address (Find). A program that rebuilds a thing
// writes the new value over the old one (*mesh = rebuilt): the thing's GPU field then holds none
// of its objects, but its address is the same, and its objects can be filled again.
type Made[Handle comparable] struct {
	delete   func(Handle)
	made     map[Handle]any // each object, and the weak pointer of its thing (nil when added alone)
	byThing  map[any]Handle // each object by its thing's weak pointer
	released *Released[Handle]
	letGo    []Handle // what DeleteReleased takes into, reused from frame to frame
}

// NewMade is an empty Made whose objects are deleted by delete, in the owner's context.
func NewMade[Handle comparable](delete func(Handle)) *Made[Handle] {
	return &Made[Handle]{delete: delete, made: map[Handle]any{}, byThing: map[any]Handle{}, released: &Released[Handle]{}}
}

// Keep adds a handle made for thing, to be deleted once the program lets go of thing.
func Keep[Thing any, Handle comparable](made *Made[Handle], thing *Thing, handle Handle) {
	address := weak.Make(thing)
	made.made[handle], made.byThing[address] = address, handle
	ReleaseWhenCollected(thing, weak.Make(made.released), handle)
}

// Find is the object kept for thing (Keep), found by its address, and whether there is one.
func Find[Thing any, Handle comparable](made *Made[Handle], thing *Thing) (handle Handle, found bool) {
	handle, found = made.byThing[weak.Make(thing)]
	return handle, found
}

// Add adds a handle that is deleted only by DeleteAll, such as an owner's own placeholder.
func (made *Made[Handle]) Add(handle Handle) { made.made[handle] = nil }

// DeleteReleased deletes the objects of the things collected since the last call. A frame with
// nothing collected allocates nothing.
func (made *Made[Handle]) DeleteReleased() {
	made.letGo = made.released.Take(made.letGo)
	for _, handle := range made.letGo {
		made.Delete(handle)
	}
	clear(made.letGo) // the handles may be pointers: the reused slice must not keep them
}

// DeleteAll deletes every object still kept, for an owner being released. It also lets go of the
// release queue: a released owner that the program still holds takes nothing from it, and the
// handles of things collected later would pile up there.
func (made *Made[Handle]) DeleteAll() {
	for handle := range made.made {
		made.Delete(handle)
	}
	made.released = &Released[Handle]{}
}

// Queued is how many released handles wait for DeleteReleased: none, once DeleteAll let the
// queue go, however many things are collected after it.
func (made *Made[Handle]) Queued() int {
	made.released.mutex.Lock()
	defer made.released.mutex.Unlock()
	return len(made.released.handles)
}

// All is every object still kept.
func (made *Made[Handle]) All() iter.Seq[Handle] { return maps.Keys(made.made) }

// Delete deletes an object now, unless it was deleted already: Release, or a release queued
// before it, may have deleted it, and the context may have given its name to another object since.
func (made *Made[Handle]) Delete(handle Handle) {
	address, kept := made.made[handle]
	if !kept {
		return
	}
	delete(made.made, handle)
	if made.byThing[address] == handle { // a thing given another object since keeps that one
		delete(made.byThing, address)
	}
	made.delete(handle)
}
