package opengl

import (
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// depthPrograms draw only depth, for the shadow and ground depth passes: plain for a caster drawn
// whole, and masked for one cut under its AlphaCutoff (a leaf or fence card), which reads its
// colour's opacity as the scene's shader does and leaves out what it cuts, so a card casts the
// shadow of its picture, not of its square. Only a masked caster binds its texture.
type depthPrograms struct {
	plain, masked *shaderProgram
	current       *shaderProgram
}

func newDepthPrograms() (*depthPrograms, error) {
	plain, err := newShaderProgram(sceneVertexShader, depthOnlyFragmentShader)
	if err != nil {
		return nil, err
	}
	masked, err := newShaderProgram(sceneVertexShader, maskedDepthFragmentShader)
	if err != nil {
		gl.DeleteProgram(plain.handle)
		return nil, err
	}
	gl.UseProgram(masked.handle)
	masked.setInteger("surfaceTexture", surfaceTextureUnit) // a sampler reads unit 0 until told
	return &depthPrograms{plain: plain, masked: masked}, nil
}

// delete deletes both programs from the GPU.
func (programs *depthPrograms) delete() {
	gl.DeleteProgram(programs.plain.handle)
	gl.DeleteProgram(programs.masked.handle)
}

// start sets a pass's uniforms on both programs and leaves the plain one in use.
func (programs *depthPrograms) start(setUp func(program *shaderProgram)) {
	for _, program := range [2]*shaderProgram{programs.masked, programs.plain} {
		gl.UseProgram(program.handle)
		setUp(program)
	}
	programs.current = programs.plain
}

// eachInProgramOrder calls draw for every command, the plain casters first and the masked ones
// after, so a pass puts each program in use once however the scene interleaves them. Depth alone
// is drawn, so the order changes no pixel.
func (programs *depthPrograms) eachInProgramOrder(commands []sceneplan.Command, draw func(command sceneplan.Command)) {
	for _, masked := range [2]bool{false, true} {
		for _, command := range commands {
			if (command.Material.AlphaCutoff > 0) == masked {
				draw(command)
			}
		}
	}
}

// forMaterial is the program a caster in a material is drawn with, in use, with a masked
// caster's colour, cutoff and texture set.
func (programs *depthPrograms) forMaterial(material *scene.Material, textures *textureStore) *shaderProgram {
	if material.AlphaCutoff <= 0 {
		return programs.use(programs.plain)
	}
	program := programs.use(programs.masked)
	program.setVector4("baseColor", sceneplan.BaseColorOf(material))
	program.setFloat("alphaCutoff", material.AlphaCutoff)
	textures.setTexture(program, material)
	return program
}

// use puts a program in use when it is not already.
func (programs *depthPrograms) use(program *shaderProgram) *shaderProgram {
	if programs.current != program {
		gl.UseProgram(program.handle)
		programs.current = program
	}
	return program
}
