package opengl

// skyVertexShader draws a full-screen triangle at the far plane.
const skyVertexShader = `
#version 410
out vec2 screenPosition;
void main() {
    vec2 corner = vec2(float((gl_VertexID << 1) & 2), float(gl_VertexID & 2)) * 2.0 - 1.0;
    screenPosition = corner;
    gl_Position = vec4(corner, 1.0, 1.0);
}
` + "\x00"

// skyFragmentShader paints the sky for any time of day: a day gradient with the sun, a twilight
// glow, a night with procedural stars and a moon with phases, and a cloud layer over both. A day
// or night image (equirectangular or cube) can replace the procedural sky of that time.
const skyFragmentShader = `
#version 410
in vec2 screenPosition;
uniform mat4 inverseViewProjection;
uniform vec3 cameraPosition;
uniform float time;
uniform vec3 sunDirection;
uniform vec3 sunColor;
uniform float sunVisible;
uniform vec3 skyColor;          // zenith, already blended for the time of day
uniform vec3 horizonColor;
uniform vec3 twilightColor;
uniform float dayAmount;
uniform float twilightAmount;
uniform mat4 starRotation;      // world direction -> celestial direction
uniform float starDensity;
uniform float starBrightness;
uniform float starTwinkle;
uniform float starDaytimeVisibility;
uniform int moonEnabled;
uniform vec3 moonDirection;
uniform float moonRadius;       // angular radius in radians
uniform vec3 moonColor;
uniform float moonPhase;
uniform float cloudCoverage;
uniform vec3 cloudColor;
uniform float cloudSpeed;
uniform float cloudScale;
uniform vec2 cloudOffset;       // drift moved by a simulation
uniform vec2 windDirection;
uniform int dayImageKind;       // 0 none, 1 equirectangular, 2 cube
uniform int nightImageKind;
uniform sampler2D dayPanorama;
uniform sampler2D nightPanorama;
uniform samplerCube dayCube;
uniform samplerCube nightCube;
out vec4 fragmentColor;

const float PI = 3.14159265;
const float STAR_CELLS = 220.0;  // star cells per cube face side

float hash(vec3 seed) { return fract(sin(dot(seed, vec3(12.9898, 78.233, 37.719))) * 43758.5453); }
float hash2(vec2 seed) { return fract(sin(dot(seed, vec2(127.1, 311.7))) * 43758.5453); }

float valueNoise(vec2 position) {
    vec2 cell = floor(position);
    vec2 inside = fract(position);
    vec2 blend = inside * inside * (3.0 - 2.0 * inside);
    float bottom = mix(hash2(cell), hash2(cell + vec2(1.0, 0.0)), blend.x);
    float top = mix(hash2(cell + vec2(0.0, 1.0)), hash2(cell + vec2(1.0, 1.0)), blend.x);
    return mix(bottom, top, blend.y);
}

float fractalNoise(vec2 position) {
    float total = 0.0;
    float amplitude = 0.5;
    for (int octave = 0; octave < 5; octave++) {
        total += valueNoise(position) * amplitude;
        position = position * 2.03 + vec2(17.0, 9.0);
        amplitude *= 0.5;
    }
    return total;
}

vec3 viewDirection() {
    vec4 farPoint = inverseViewProjection * vec4(screenPosition, 1.0, 1.0);
    return normalize(farPoint.xyz / farPoint.w - cameraPosition);
}

// samplePanorama reads an equirectangular image. The horizontal coordinate jumps where the
// panorama wraps around, so its screen derivative is taken from a copy shifted by half a turn.
vec3 samplePanorama(sampler2D panorama, vec3 direction) {
    vec2 coordinates = vec2(atan(direction.x, -direction.z) / (2.0 * PI) + 0.5, acos(clamp(direction.y, -1.0, 1.0)) / PI);
    float shifted = fract(coordinates.x + 0.5);
    vec2 alongX = vec2(dFdx(coordinates.x), dFdx(shifted));
    vec2 alongY = vec2(dFdy(coordinates.x), dFdy(shifted));
    float gradientX = abs(alongX.x) < abs(alongX.y) ? alongX.x : alongX.y;
    float gradientY = abs(alongY.x) < abs(alongY.y) ? alongY.x : alongY.y;
    vec3 texel = textureGrad(panorama, coordinates, vec2(gradientX, dFdx(coordinates.y)), vec2(gradientY, dFdy(coordinates.y))).rgb;
    return pow(texel, vec3(2.2)); // to linear light, as the frame's end undoes
}

vec3 dayGradient(vec3 direction) {
    float elevation = max(direction.y, 0.0);
    vec3 color = mix(horizonColor, skyColor, pow(elevation, 0.55));
    // the twilight glow is strongest on the side of the sun
    float sunSide = max(dot(normalize(direction.xz + 1e-5), normalize(sunDirection.xz + 1e-5)), 0.0);
    color += twilightColor * twilightAmount * pow(1.0 - elevation, 6.0) * (0.25 + 0.75 * sunSide) * 0.6;
    return color;
}

// cubeCell finds the star cell of a celestial direction: the cube face and the cell on it.
vec3 cubeCell(vec3 celestial, out vec2 insideCell) {
    vec3 magnitude = abs(celestial);
    vec2 face;
    float faceNumber;
    if (magnitude.x >= magnitude.y && magnitude.x >= magnitude.z) { face = celestial.yz / magnitude.x; faceNumber = sign(celestial.x); }
    else if (magnitude.y >= magnitude.z) { face = celestial.xz / magnitude.y; faceNumber = 2.0 * sign(celestial.y); }
    else { face = celestial.xy / magnitude.z; faceNumber = 3.0 * sign(celestial.z); }
    vec2 grid = (face * 0.5 + 0.5) * STAR_CELLS;
    insideCell = fract(grid);
    return vec3(floor(grid), faceNumber);
}

vec3 starField(vec3 direction) {
    vec3 celestial = mat3(starRotation) * direction;
    // derivatives first: they are undefined inside the branches below
    float cellInPixels = (2.0 / STAR_CELLS) / max(length(fwidth(celestial)), 1e-6);
    vec2 insideCell;
    vec3 cell = cubeCell(celestial, insideCell);
    if (hash(cell) > starDensity) return vec3(0.0);
    vec2 center = vec2(hash(cell + 1.3), hash(cell + 2.7)) * 0.6 + 0.2;
    float distanceInPixels = length(insideCell - center) * cellInPixels;
    float magnitude = pow(hash(cell + 4.1), 10.0) * 3.0 + 0.12;
    float twinkle = 1.0 + starTwinkle * sin(time * (2.0 + hash(cell + 5.9) * 3.0) + hash(cell) * 40.0);
    float temperature = hash(cell + 7.3);
    vec3 tint = mix(vec3(1.0, 0.78, 0.6), vec3(0.72, 0.82, 1.0), temperature);
    float point = exp(-distanceInPixels * distanceInPixels * 1.6);
    float extinction = smoothstep(-0.02, 0.18, direction.y);
    return tint * point * magnitude * twinkle * starBrightness * extinction;
}

// moonDisc returns the moon color (rgb) and coverage (a) with its phase.
vec4 moonDisc(vec3 direction) {
    if (moonEnabled == 0) return vec4(0.0);
    float angle = acos(clamp(dot(direction, moonDirection), -1.0, 1.0));
    float edge = moonRadius * 0.04;
    float coverage = 1.0 - smoothstep(moonRadius - edge, moonRadius + edge, angle);
    vec3 right = normalize(cross(moonDirection, vec3(0.0, 1.0, 0.0)) + vec3(1e-5, 0.0, 0.0));
    vec3 up = cross(right, moonDirection);
    vec2 onDisc = vec2(dot(direction, right), dot(direction, up)) / max(moonRadius, 1e-5);
    vec3 surfaceNormal = vec3(onDisc, sqrt(max(1.0 - dot(onDisc, onDisc), 0.0)));
    float phaseAngle = 2.0 * PI * moonPhase;
    vec3 towardsLight = vec3(sin(phaseAngle), 0.0, -cos(phaseAngle));
    float lit = smoothstep(-0.03, 0.03, dot(surfaceNormal, towardsLight));
    float maria = 0.82 + 0.18 * valueNoise(onDisc * 3.0 + 5.0);
    vec3 color = moonColor * (lit * maria + 0.025);
    float illuminated = 0.5 - 0.5 * cos(phaseAngle);
    float halo = pow(max(dot(direction, moonDirection), 0.0), 2000.0) * 0.25 * illuminated * (1.0 - coverage);
    return vec4(color * coverage + moonColor * halo, max(coverage, halo));
}

vec4 cloudLayer(vec3 direction) {
    if (cloudCoverage <= 0.0 || direction.y <= 0.0) return vec4(0.0);
    vec2 drift = cloudOffset + windDirection * time * cloudSpeed;
    vec2 position = direction.xz / (direction.y + 0.12) * (1.6 / max(cloudScale, 1e-3)) + drift;
    // the noise stays mostly between 0.3 and 0.7, so the coverage moves the threshold inside that range
    float threshold = mix(0.72, 0.3, cloudCoverage);
    float density = smoothstep(threshold, threshold + 0.14, fractalNoise(position));
    density *= smoothstep(0.0, 0.18, direction.y);
    float towardsSun = max(dot(direction, normalize(sunDirection)), 0.0);
    vec3 litColor = cloudColor * (sunColor * (0.55 + 0.45 * pow(towardsSun, 8.0)) + horizonColor * 0.5);
    vec3 nightColor = horizonColor * 1.6 + skyColor;
    vec3 color = mix(nightColor, litColor, dayAmount) + twilightColor * twilightAmount * 0.35;
    return vec4(color, density * 0.92);
}

vec3 daySky(vec3 direction) {
    if (dayImageKind == 1) return samplePanorama(dayPanorama, direction);
    if (dayImageKind == 2) return pow(texture(dayCube, direction).rgb, vec3(2.2));
    vec3 color = dayGradient(direction);
    float towardsSun = max(dot(direction, normalize(sunDirection)), 0.0);
    color += sunColor * sunVisible * (pow(towardsSun, 900.0) * 3.0 + pow(towardsSun, 12.0) * 0.25);
    return color;
}

vec3 nightSky(vec3 direction) {
    vec3 celestial = mat3(starRotation) * direction;
    if (nightImageKind == 1) return samplePanorama(nightPanorama, celestial);
    if (nightImageKind == 2) return pow(texture(nightCube, celestial).rgb, vec3(2.2));
    return dayGradient(direction);
}

void main() {
    vec3 direction = viewDirection();
    float nightAmount = 1.0 - dayAmount;
    vec3 color = mix(nightSky(direction), daySky(direction), dayAmount);
    if (nightImageKind == 0) {
        // stars appear only once the sky is dark enough
        float darkness = pow(nightAmount, 4.0);
        color += starField(direction) * clamp(darkness + starDaytimeVisibility * (1.0 - darkness), 0.0, 1.0);
    }
    vec4 moon = moonDisc(direction);
    color = mix(color, moon.rgb + color * 0.2, moon.a * smoothstep(-0.02, 0.02, direction.y) * mix(0.35, 1.0, nightAmount));
    vec4 clouds = cloudLayer(direction);
    color = mix(color, clouds.rgb, clouds.a);
    if (direction.y < 0.0) color = mix(horizonColor, horizonColor * 0.8, min(-direction.y * 4.0, 1.0));
    fragmentColor = vec4(pow(max(color, vec3(0.0)), vec3(1.0 / 2.2)), 1.0);
}
` + "\x00"

// constellationVertexShader places constellation stars and lines on the sky sphere: directions
// turn with the night sky and are drawn at the far plane around the camera.
const constellationVertexShader = `
#version 410
layout(location = 0) in vec3 celestialDirection;
uniform mat4 viewProjection;
uniform vec3 cameraPosition;
uniform mat4 starRotation;
uniform float pointSize;
void main() {
    vec3 world = transpose(mat3(starRotation)) * normalize(celestialDirection);
    vec4 position = viewProjection * vec4(cameraPosition + world * 1000.0, 1.0);
    position.z = position.w * 0.99999;
    gl_Position = position;
    gl_PointSize = pointSize;
}
` + "\x00"

// constellationFragmentShader colors constellation lines and round stars, fading with daylight.
const constellationFragmentShader = `
#version 410
uniform vec4 lineColor;
uniform float visibility;
uniform int drawingPoints;
out vec4 fragmentColor;
void main() {
    float alpha = lineColor.a * visibility;
    if (drawingPoints == 1) {
        float distanceFromCenter = length(gl_PointCoord - 0.5) * 2.0;
        alpha *= 1.0 - smoothstep(0.4, 1.0, distanceFromCenter);
    }
    fragmentColor = vec4(pow(lineColor.rgb, vec3(1.0 / 2.2)), alpha);
}
` + "\x00"
