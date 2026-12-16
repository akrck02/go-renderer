package sceneplan

// materialNeed is what one field of a scene.Material asks of the renderer that draws it.
type materialNeed struct {
	Field string // the field of scene.Material
	Asks  string // what a renderer does for it; nothing for a field only people read
	// AnsweredBy is the planner's function that works the field out for every renderer, which a
	// renderer honours the field by calling; empty when each renderer reads the field itself.
	AnsweredBy string
	// Values are the answer's values that stand for the field, when the answer stands for more
	// than one field: a renderer that only compares the answer with some values honours only
	// their fields (asking BlendingOf whether to blend at all tells nothing of Additive).
	Values []string
}

// materialNeeds are what a material asks of a renderer, one for each field of scene.Material.
// A field a renderer forgets is drawn as if it were not set, with nothing to say so; this list
// is the contract instead, and the architecture guide's table "What each renderer draws of a
// material" says which renderer honours which, held to their code by a test.
var materialNeeds = []materialNeed{
	{Field: "Name", Asks: "nothing: it names the material for people and files"},
	{Field: "Kind", Asks: "a shading model: lit, unlit, water, a waterfall or a glow"},
	{Field: "BaseColor", Asks: "a colour multiplied with the vertex colours", AnsweredBy: "BaseColorOf"},
	{Field: "DoubleSided", Asks: "both faces drawn; when false, the back is left out"},
	{Field: "Transparent", Asks: "blending over what is behind, drawn after what is opaque", AnsweredBy: "BlendingOf",
		Values: []string{"BlendNone", "BlendAlpha"}},
	{Field: "AlphaCutoff", Asks: "nothing drawn where the opacity is under it"},
	{Field: "Additive", Asks: "its light added to what is behind", AnsweredBy: "BlendingOf",
		Values: []string{"BlendAdditive"}},
	{Field: "Sway", Asks: "the mesh bent by the wind"},
	{Field: "DepthBias", Asks: "the surface pulled towards the camera along its line of sight, over the ground's far versions, in the camera's view only"},
	{Field: "Foliage", Asks: "the environment's foliage tint"},
	{Field: "Texture", Asks: "a picture laid over the surface", AnsweredBy: "IsTextured"},
	{Field: "TextureScale", Asks: "the texture repeated so many times for each unit of UV", AnsweredBy: "TexturePlacement"},
	{Field: "TextureOffset", Asks: "the texture moved along u and v", AnsweredBy: "TexturePlacement"},
	{Field: "Shading", Asks: "the surface drawn by its own shading, with the ground depth map when it asks"},
}
