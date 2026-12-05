// Package handles keeps what a backend made on the GPU for a scene's thing (a mesh's buffers, a
// sky image's texture) once for each renderer that draws it, in the thing's GPU field.
//
// GPU names belong to one graphics context. Two renderers that both live (two windows, two
// canvases, a view and a small map) each have their own context, so each needs its own names for
// the same mesh: a renderer that took another's would draw with names that mean nothing in its
// context, or take them for a lost context's and make new ones every frame. Each handle is kept
// with its owner, held weakly, so the handles of a renderer that is gone (a phone's context lost
// in the background) are dropped instead of keeping the renderer alive.
//
// Each handle also keeps the version of the thing it holds (a mesh's Version): the first renderer
// to upload a changed thing clears its Dirty mark, so the others tell the change by the version.
package handles

import (
	"slices"
	"weak"
)

// List is a thing's handles, one per owner: usually one.
type List[Owner, Handle any] []Entry[Owner, Handle]

// Entry is one owner's handle, and the version of the thing it holds.
type Entry[Owner, Handle any] struct {
	Owner   weak.Pointer[Owner]
	Handle  Handle
	Version uint64
}

// In is the list kept in slot (a scene's GPU field), made there the first time.
func In[Owner, Handle any](slot *any) *List[Owner, Handle] {
	list, _ := (*slot).(*List[Owner, Handle])
	if list == nil {
		list = &List[Owner, Handle]{}
		*slot = list
	}
	return list
}

// Of is the owner's handle, the version of the thing it holds, and whether it has one. It
// compares one pointer an entry and allocates nothing, so it can be asked for every draw.
func (list List[Owner, Handle]) Of(owner weak.Pointer[Owner]) (handle Handle, version uint64, found bool) {
	for _, entry := range list {
		if entry.Owner == owner {
			return entry.Handle, entry.Version, true
		}
	}
	return handle, 0, false
}

// Set keeps the owner's handle, holding the thing at version (0 for a thing that never changes),
// in place of the one it had, or adds it, dropping the handles of owners that are gone.
func (list *List[Owner, Handle]) Set(owner weak.Pointer[Owner], handle Handle, version uint64) {
	for index := range *list {
		if (*list)[index].Owner == owner {
			(*list)[index].Handle, (*list)[index].Version = handle, version
			return
		}
	}
	list.DropGone()
	*list = append(*list, Entry[Owner, Handle]{Owner: owner, Handle: handle, Version: version})
}

// DropGone forgets the handles of owners that are gone, in place: it allocates nothing, so a
// backend can call it on every draw of a thing more than one owner holds, for a renderer replaced
// before a collection (Android makes the new one first) would leave its handles there until
// another owner set its own.
func (list *List[Owner, Handle]) DropGone() {
	// Not deleted: their GL names belong to the gone owner's context, not the current one, where
	// the same numbers name the current renderer's own objects.
	*list = slices.DeleteFunc(*list, func(entry Entry[Owner, Handle]) bool { return entry.Owner.Value() == nil })
}
