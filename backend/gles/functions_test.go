package gles

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/overlay"
)

// recorder is a fake graphics context: it hands out handles and remembers the calls the tests
// look at, so the renderers can be checked on any computer, with no display.
type recorder struct {
	nextHandle         uint32
	sources            []string
	failLink           bool
	uniforms           map[string]Uniform
	matrixUploads      int
	textureUploads     int
	textureAreaUploads int
	bufferUploads      map[Enum]int
	draws              []recordedDraw
	failCompile        bool
	attributes         []string
	uniformValues      int
	enables            int
	snapshots          int // frames copied into a texture: one per backdrop snapshot
	bound              Framebuffer
	parameters         map[Enum]int32      // the last value each texture parameter was set to
	mipmaps            int                 // textures given their smaller copies
	floats             map[Uniform]float32 // the last value each float uniform was set to
	viewports          []recordedViewport
	clears             []Framebuffer   // the framebuffer bound at each clear
	clearColors        [][4]float32    // the clear colour at each SetClearColor
	attributesOn       map[uint32]bool // the vertex attributes switched on
	limits             Limits          // what the pretend device takes: unlimited unless a test sets it
	pictureSides       [2]int          // the width and height of the last RGBA texture image
}

type recordedViewport struct {
	framebuffer         Framebuffer // the one bound when it was set
	x, y, width, height int
}

type recordedDraw struct {
	elements    bool
	count       int
	framebuffer Framebuffer // the one bound when it was drawn
	positionsOn bool        // attribute 0, where every program reads its positions, was on
}

// unlimited is a pretend device that takes anything, so nothing is fitted: what the recorder
// answers unless a test sets its limits. It samples as OpenGL ES 2 does, only pictures whose sides
// are powers of two repeating, the strictest rule, which the texture tests check.
var unlimited = Limits{LargestTextureSide: 1 << 30, ReadsLargeIndices: true, ReadsHalfFloatTextures: true}

func newRecorder() *recorder {
	return &recorder{uniforms: map[string]Uniform{}, bufferUploads: map[Enum]int{}, parameters: map[Enum]int32{},
		floats: map[Uniform]float32{}, attributesOn: map[uint32]bool{}, limits: unlimited}
}

func (fake *recorder) handle() uint32 {
	fake.nextHandle++
	return fake.nextHandle
}

func (fake *recorder) CreateShader(Enum) Shader { return Shader(fake.handle()) }
func (fake *recorder) SetShaderSource(_ Shader, source string) {
	fake.sources = append(fake.sources, source)
}
func (fake *recorder) CompileShader(Shader) {}
func (fake *recorder) ShaderCompiled(Shader) (bool, string) {
	if fake.failCompile {
		return false, "0:1: broken on purpose"
	}
	return true, ""
}
func (fake *recorder) DeleteShader(Shader)          {}
func (fake *recorder) CreateProgram() Program       { return Program(fake.handle()) }
func (fake *recorder) DeleteProgram(Program)        {}
func (fake *recorder) AttachShader(Program, Shader) {}
func (fake *recorder) LinkProgram(Program)          {}
func (fake *recorder) ProgramLinked(Program) (bool, string) {
	if fake.failLink {
		return false, "linking broken on purpose"
	}
	return true, ""
}
func (fake *recorder) BindAttributeLocation(_ Program, index uint32, name string) {
	fake.attributes = append(fake.attributes, name)
}
func (fake *recorder) UseProgram(Program) {}
func (fake *recorder) UniformLocation(_ Program, name string) Uniform {
	location, known := fake.uniforms[name]
	if !known {
		location = Uniform(len(fake.uniforms))
		fake.uniforms[name] = location
	}
	return location
}
func (fake *recorder) SetUniformInteger(Uniform, int32) { fake.uniformValues++ }
func (fake *recorder) SetUniformFloat(location Uniform, value float32) {
	fake.uniformValues++
	fake.floats[location] = value
}
func (fake *recorder) SetUniformTwoFloats(Uniform, float32, float32)            { fake.uniformValues++ }
func (fake *recorder) SetUniformThreeFloats(Uniform, float32, float32, float32) { fake.uniformValues++ }
func (fake *recorder) SetUniformFourFloats(Uniform, float32, float32, float32, float32) {
	fake.uniformValues++
}
func (fake *recorder) SetUniformMatrix3By3(Uniform, [9]float32)    {}
func (fake *recorder) SetUniformMatrix4By4(Uniform, [16]float32)   { fake.matrixUploads++ }
func (fake *recorder) CreateBuffer() Buffer                        { return Buffer(fake.handle()) }
func (fake *recorder) DeleteBuffer(Buffer)                         {}
func (fake *recorder) BindBuffer(Enum, Buffer)                     {}
func (fake *recorder) SetBufferData(target Enum, _ []byte, _ Enum) { fake.bufferUploads[target]++ }
func (fake *recorder) EnableVertexAttribute(index uint32) {
	fake.enables++
	fake.attributesOn[index] = true
}
func (fake *recorder) DisableVertexAttribute(index uint32)                       { fake.attributesOn[index] = false }
func (fake *recorder) DescribeVertexAttribute(uint32, int, Enum, bool, int, int) {}
func (fake *recorder) CreateTexture() Texture                                    { return Texture(fake.handle()) }
func (fake *recorder) SelectTextureUnit(Enum)                                    {}
func (fake *recorder) BindTexture(Enum, Texture)                                 {}
func (fake *recorder) SetTextureParameter(_ Enum, name Enum, value int32) {
	fake.parameters[name] = value
}
func (fake *recorder) GenerateMipmap(Enum)         { fake.mipmaps++ }
func (fake *recorder) SetPixelStorage(Enum, int32) {}
func (fake *recorder) SetTextureImage(_ Enum, _ int, format Enum, width, height int, _ Enum, _ Enum, _ []byte) {
	fake.textureUploads++
	if format == RGBA {
		fake.pictureSides = [2]int{width, height}
	}
}
func (fake *recorder) ReplaceTexturePart(Enum, int, int, int, int, int, Enum, Enum, []byte) {
	fake.textureAreaUploads++
}
func (fake *recorder) CopyFramebufferToTexture(Enum, int, int, int, int, int, int, int) {
	fake.snapshots++
}
func (fake *recorder) DeleteTexture(Texture) {}
func (fake *recorder) CreateFramebuffer() Framebuffer {
	fake.nextHandle++
	return Framebuffer(fake.nextHandle)
}
func (fake *recorder) BindFramebuffer(_ Enum, framebuffer Framebuffer)           { fake.bound = framebuffer }
func (fake *recorder) AttachTextureToFramebuffer(Enum, Enum, Enum, Texture, int) {}
func (fake *recorder) DeleteFramebuffer(Framebuffer)                             {}
func (fake *recorder) SetViewport(x, y, width, height int) {
	fake.viewports = append(fake.viewports, recordedViewport{fake.bound, x, y, width, height})
}
func (fake *recorder) SetClearColor(red, green, blue, alpha float32) {
	fake.clearColors = append(fake.clearColors, [4]float32{red, green, blue, alpha})
}
func (fake *recorder) Clear(Enum)                             { fake.clears = append(fake.clears, fake.bound) }
func (fake *recorder) Enable(Enum)                            {}
func (fake *recorder) Disable(Enum)                           {}
func (fake *recorder) SetBlendFactors(Enum, Enum, Enum, Enum) {}
func (fake *recorder) SetDepthWrite(bool)                     {}
func (fake *recorder) SetDepthFunction(Enum)                  {}
func (fake *recorder) DrawArrays(_ Enum, _ int, count int) {
	fake.draws = append(fake.draws, recordedDraw{count: count, framebuffer: fake.bound, positionsOn: fake.attributesOn[0]})
}
func (fake *recorder) Limits() Limits { return fake.limits }

func (fake *recorder) DrawElements(_ Enum, count int, _ Enum, _ int) {
	fake.draws = append(fake.draws, recordedDraw{elements: true, count: count, framebuffer: fake.bound, positionsOn: fake.attributesOn[0]})
}

// forget clears what the last frame recorded.
func (fake *recorder) forget() {
	fake.draws, fake.viewports, fake.clears = nil, nil, nil
	fake.textureUploads, fake.textureAreaUploads, fake.matrixUploads, fake.uniformValues, fake.enables = 0, 0, 0, 0, 0
	fake.bufferUploads = map[Enum]int{}
}

// float returns the last value a float uniform was set to, by name.
func (fake *recorder) float(name string) (float32, bool) {
	location, known := fake.uniforms[name]
	if !known {
		return 0, false
	}
	value, set := fake.floats[location]
	return value, set
}

// sourcesWith returns the shader sources that contain a piece of text.
func (fake *recorder) sourcesWith(text string) []string {
	var found []string
	for _, source := range fake.sources {
		if strings.Contains(source, text) {
			found = append(found, source)
		}
	}
	return found
}

// gpuCounter is a fake context that counts the objects made and deleted, of each kind.
type gpuCounter struct {
	*recorder
	made, deleted map[string]int
}

func newGPUCounter() *gpuCounter {
	return &gpuCounter{recorder: newRecorder(), made: map[string]int{}, deleted: map[string]int{}}
}

func (counter *gpuCounter) CreateTexture() Texture {
	counter.made["texture"]++
	return counter.recorder.CreateTexture()
}

func (counter *gpuCounter) DeleteTexture(Texture) { counter.deleted["texture"]++ }

func (counter *gpuCounter) CreateFramebuffer() Framebuffer {
	counter.made["framebuffer"]++
	return counter.recorder.CreateFramebuffer()
}

func (counter *gpuCounter) DeleteFramebuffer(Framebuffer) { counter.deleted["framebuffer"]++ }

func (counter *gpuCounter) CreateProgram() Program {
	counter.made["program"]++
	return counter.recorder.CreateProgram()
}

func (counter *gpuCounter) DeleteProgram(Program) { counter.deleted["program"]++ }

func (counter *gpuCounter) CreateBuffer() Buffer {
	counter.made["buffer"]++
	return counter.recorder.CreateBuffer()
}

func (counter *gpuCounter) DeleteBuffer(Buffer) { counter.deleted["buffer"]++ }

// live is how many objects of a kind the context holds.
func (counter *gpuCounter) live(kind string) int { return counter.made[kind] - counter.deleted[kind] }

// liveObjects is how many programs, textures and buffers the context holds.
func liveObjects(counter *gpuCounter) int {
	return counter.live("program") + counter.live("texture") + counter.live("buffer")
}

// collect runs the collector until what nothing refers to is gone, as a long-running program's
// would have, and waits for the cleanups it queued (which run on goroutines of their own).
func collect(test *testing.T) {
	collectortest.Settle(test)
}

// spareObjects is how many more objects a context may hold at the end than at the start of a
// test: what a frame made in between may still hold, not one per change.
const spareObjects = 4

// sceneRendererOn is a SceneRenderer drawing with functions, a test's fake device, without fonts.
func sceneRendererOn(test *testing.T, functions Functions) *SceneRenderer {
	test.Helper()
	renderer, err := NewSceneRenderer(functions, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	return renderer
}

// flatRendererOn is a FlatRenderer drawing with functions, a test's fake device, without fonts.
func flatRendererOn(test *testing.T, functions Functions) *FlatRenderer {
	test.Helper()
	renderer, err := NewFlatRenderer(functions, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	return renderer
}

// glesConcepts are ideas gles holds in more than one place, each with how to tell its top-level
// declarations: the screen's gamma (turning colours to and from linear light), and a shader's
// switch (a function that turns one bool into the number a uniform takes). OpenGL's filtering
// enums (Linear) and the shaders' LINEAR_OUTPUT switch are not the gamma's conversions.
var glesConcepts = map[string]func(declaration ast.Decl) []string{
	"the screen's gamma": func(declaration ast.Decl) []string {
		return namesMatching(declaration, regexp.MustCompile(`^[a-z].*(Gamma|Linear)|^(gamma|linear)`), regexp.MustCompile(`(?i)gamma`))
	},
	"a shader's switch": func(declaration ast.Decl) []string {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Recv != nil || len(function.Type.Params.List) != 1 || function.Type.Results == nil {
			return nil
		}
		if kind, isName := function.Type.Params.List[0].Type.(*ast.Ident); isName && kind.Name == "bool" {
			return []string{function.Name.Name}
		}
		return nil
	},
}

// namesMatching is the names a top-level declaration declares that match: a function's name
// functions, a constant's or variable's values.
func namesMatching(declaration ast.Decl, functions, values *regexp.Regexp) []string {
	var names []string
	switch declared := declaration.(type) {
	case *ast.FuncDecl:
		if declared.Recv == nil && functions.MatchString(declared.Name.Name) {
			names = append(names, declared.Name.Name)
		}
	case *ast.GenDecl:
		for _, spec := range declared.Specs {
			if value, isValue := spec.(*ast.ValueSpec); isValue {
				for _, name := range value.Names {
					if values.MatchString(name.Name) {
						names = append(names, name.Name)
					}
				}
			}
		}
	}
	return names
}

// A package is divided into files by part, so a reader finds an idea in one place. gles had grown
// two ideas in two files each: the screen's gamma, turned into linear light
// in flat.go and out of it in scene.go, now all in gamma.go; and a shader's switch, two helpers
// for one job, now boolToInteger beside the uniform setters in program.go.
func TestEachGlesConceptLivesInOneFile(test *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	for concept, declares := range glesConcepts {
		var files []string
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				test.Fatal(err)
			}
			for _, declaration := range parsed.Decls {
				if len(declares(declaration)) > 0 && !slices.Contains(files, path) {
					files = append(files, path)
				}
			}
		}
		if len(files) > 1 {
			test.Errorf("%s is in %d files: %v", concept, len(files), files)
		}
	}
}
