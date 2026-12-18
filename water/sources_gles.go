package water

// The water's shadings in GLSL ES 1.00, for backend/gles and the browser: the simpler water those
// renderers drew before, a sky reflection over the surface's own light. They have no ground
// depth map and no tides, so the sea is still, of one colour, and cut where it meets the shore.

// stillOpenGLES leaves the sea's vertices where they are: a shading that moves them in another
// language must give the vertex stage a displaced here too.
const stillOpenGLES = `
#ifdef VERTEX_STAGE
vec4 displaced(vec4 world) { return world; }
#endif
`

// skyReflectionOpenGLES is the sea's and a river's light: lit as the sky and the sun light a flat
// surface, mixed towards the sky at grazing angles, and never more than a quarter clear.
const skyReflectionOpenGLES = `
#ifdef FRAGMENT_STAGE
vec4 surfaceShading(vec4 color, vec3 towardsCamera) {
    float grazing = pow(1.0 - max(towardsCamera.y, 0.0), 4.0);
    vec3 lit = color.rgb * (skyColor * ambient + sunColor * max(normalize(sunDirection).y, 0.0));
    return vec4(mix(lit, skyColor * brightness, grazing * 0.6), max(color.a, 0.75));
}
#endif
`

// seaOpenGLES is the sea, which moves no vertex here.
const seaOpenGLES = stillOpenGLES + skyReflectionOpenGLES

// riverOpenGLES is a river.
const riverOpenGLES = skyReflectionOpenGLES

// waterfallOpenGLES is falling water: its own colour, dimmed by the night.
const waterfallOpenGLES = `
#ifdef FRAGMENT_STAGE
vec4 surfaceShading(vec4 color, vec3 towardsCamera) {
    color.rgb *= brightness;
    return color;
}
#endif
`
