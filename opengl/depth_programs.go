package opengl

import (
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// depthPrograms draw only depth, for the shadow and seabed passes: plain for a caster drawn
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
		return nil, err
	}
	return &depthPrograms{plain: plain, masked: masked}, nil
}

// start sets a pass's uniforms on both programs and leaves the plain one in use.
func (programs *depthPrograms) start(setUp func(program *shaderProgram)) {
	for _, program := range [2]*shaderProgram{programs.masked, programs.plain} {
		gl.UseProgram(program.handle)
		setUp(program)
	}
	programs.current = programs.plain
}

// forCommand is the program a caster is drawn with, in use, with a masked caster's colour, cutoff
// and texture set.
func (programs *depthPrograms) forCommand(command sceneplan.Command, textures *textureStore) *shaderProgram {
	material := command.Material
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
