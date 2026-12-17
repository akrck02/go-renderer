package water

// The water's shadings in the Metal Shading Language, for backend/metal: the OpenGL sources'
// maths, read from Metal's structs (see backend/metal's scene shader for the functions' shape).
// The ground depth map and the shadow map come in as depth textures, and the tide as the first
// data texture.

// wavesMetal is the light of waves on water, which the sea and rivers share.
const wavesMetal = `
float3 waterNormal(float3 worldPosition, constant FrameUniforms &frame, float waveLength) {
    float2 position = worldPosition.xz;
    float2 slope = float2(0.0);
    const float2 directions[4] = {normalize(float2(1.0, 0.4)), normalize(float2(-0.6, 1.0)), normalize(float2(0.3, -1.0)), normalize(float2(-1.0, -0.2))};
    const float frequencies[4] = {1.0, 1.9, 3.4, 5.9};
    float waveNumber = 6.2831853 / max(waveLength, 1e-6);
    for (int wave = 0; wave < 4; wave++) {
        float frequency = waveNumber * frequencies[wave];
        slope += directions[wave] * cos(dot(position, directions[wave]) * frequency + frame.time * (1.2 + float(wave) * 0.5)) * (0.5 / frequencies[wave]);
    }
    // waves fade with distance so that far water does not alias into regular stripes
    float fade = 1.0 / (1.0 + distance(frame.cameraPosition.xyz, worldPosition) / (waveLength * 60.0));
    return normalize(float3(-slope.x * 0.12 * fade, 1.0, -slope.y * 0.12 * fade));
}

// shadeWaves dims the water by the night, mixes in the sky's reflection where the waves are seen
// at a grazing angle, and adds the sun's glint.
float4 shadeWaves(float4 color, float3 towardsCamera, float3 worldPosition, constant FrameUniforms &frame, float waveLength) {
    color.rgb *= frame.brightness;
    float3 normal = waterNormal(worldPosition, frame, waveLength);
    float fresnel = pow(1.0 - max(dot(normal, towardsCamera), 0.0), 4.0) * 0.85 + 0.03;
    float3 shaded = mix(color.rgb, mix(frame.horizonColor.xyz, frame.skyColor.xyz, 0.4), fresnel);
    float3 reflected = reflect(-normalize(frame.sunDirection.xyz), normal);
    shaded += frame.sunColor.xyz * pow(max(dot(reflected, towardsCamera), 0.0), 180.0) * 1.6;
    return float4(shaded, mix(color.a, 1.0, fresnel));
}
`

// tideMetal lifts the sea's vertices by its tide. A vertex function has no derivatives to pick a
// mipmap level, so the base level is named, as GLSL does implicitly.
const tideMetal = `
// tideOffset is how far the tide lifts the sea above its level at a point.
float tideOffset(float2 position, constant ShadingUniforms &shading, texture2d<float> tide) {
    float4 area = shading.parameters[2];
    float2 coordinates = (position - area.xy) / (area.zw - area.xy);
    float2 harmonic = tide.sample(shadingDataSampler, coordinates, level(0.0)).rg;
    float angle = shading.parameters[3].x;
    return harmonic.r * cos(angle) + harmonic.g * sin(angle);
}

float4 displaced(float4 world, constant FrameUniforms &frame, constant DrawUniforms &draw, constant ShadingUniforms &shading,
                 texture2d<float> shadingDataFirst, texture2d<float> shadingDataSecond) {
    if (shading.parameters[1].w == 1.0) world.y += tideOffset(world.xz, shading, shadingDataFirst);
    return world;
}
`

// seaFragmentMetal colours the sea by its depth and fades it into the shore.
const seaFragmentMetal = `
// waterDepthHere is the depth of the sea under the fragment (the surface may vary with the tides).
float waterDepthHere(float3 worldPosition, constant FrameUniforms &frame, depth2d<float> groundDepthMap) {
    return max(worldPosition.y / frame.verticalScale - groundHeightBelow(worldPosition.xz, frame, groundDepthMap), 0.0);
}

// waterBodyColor goes from the shallow to the deep color as the water under the fragment deepens.
float4 waterBodyColor(float4 deepColor, float3 worldPosition, constant FrameUniforms &frame,
                      constant ShadingUniforms &shading, depth2d<float> groundDepthMap) {
    if (frame.groundDepthAvailable == 0) return deepColor;
    float waterDepth = waterDepthHere(worldPosition, frame, groundDepthMap);
    float relativeDepth = waterDepth / max(shading.parameters[1].y, 1e-6);
    float4 color = mix(shading.parameters[0], deepColor, 1.0 - exp(-relativeDepth));
    // deep water hides the seabed completely, including where the geometry ends
    color.a = mix(color.a, 1.0, smoothstep(3.0, 6.0, relativeDepth));
    return color;
}

// softenShore fades the sea into the beach instead of cutting it where it meets the ground, with a
// thin moving line of foam just before the water ends.
float4 softenShore(float4 color, float3 worldPosition, constant FrameUniforms &frame, constant ShadingUniforms &shading,
                   depth2d<float> groundDepthMap) {
    float depth = waterDepthHere(worldPosition, frame, groundDepthMap);
    float fade = max(shading.parameters[1].z, 1e-6);
    float surf = 0.5 + 0.5 * sin(frame.time * 1.4 + (worldPosition.x + worldPosition.z) * 3.0 / fade * 0.01);
    float foam = (1.0 - smoothstep(fade * 0.3, fade * 1.3, depth)) * smoothstep(0.0, fade * 0.3, depth) * (0.55 + 0.45 * surf);
    color.rgb = mix(color.rgb, float3(0.95) * frame.brightness, foam * 0.6);
    color.a *= smoothstep(0.0, fade, depth);
    return color;
}

float4 surfaceShading(float4 color, float3 towardsCamera, SceneVaryings input, bool front,
                      constant FrameUniforms &frame, constant DrawUniforms &draw, constant ShadingUniforms &shading,
                      depth2d<float> shadowMap, depth2d<float> groundDepthMap,
                      texture2d<float> shadingDataFirst, texture2d<float> shadingDataSecond) {
    float3 worldPosition = input.worldPosition;
    color = waterBodyColor(color, worldPosition, frame, shading, groundDepthMap);
    float4 result = shadeWaves(color, towardsCamera, worldPosition, frame, shading.parameters[1].x);
    if (frame.groundDepthAvailable == 1) result = softenShore(result, worldPosition, frame, shading, groundDepthMap);
    return result;
}
`

// seaMetal is the sea: tides, waves, its colour by depth and its shore.
const seaMetal = tideMetal + wavesMetal + seaFragmentMetal

// riverMetal is a river: waves in its own colour.
const riverMetal = wavesMetal + `
float4 surfaceShading(float4 color, float3 towardsCamera, SceneVaryings input, bool front,
                      constant FrameUniforms &frame, constant DrawUniforms &draw, constant ShadingUniforms &shading,
                      depth2d<float> shadowMap, depth2d<float> groundDepthMap,
                      texture2d<float> shadingDataFirst, texture2d<float> shadingDataSecond) {
    return shadeWaves(color, towardsCamera, input.worldPosition, frame, shading.parameters[1].x);
}
`

// waterfallMetal is falling water: streaks that run down at speeds of their own.
const waterfallMetal = `
float pseudoRandom(float seed) { return fract(sin(seed * 91.7) * 437.5); }

float waterfallOpacity(float baseOpacity, float3 worldPosition, constant FrameUniforms &frame) {
    float lane = floor((worldPosition.x + worldPosition.z) * 40.0);
    float streak = fract(worldPosition.y * 3.0 + frame.time * (0.9 + pseudoRandom(lane) * 0.6) + pseudoRandom(lane));
    return baseOpacity * (0.45 + 0.55 * smoothstep(0.0, 0.5, streak));
}

float4 surfaceShading(float4 color, float3 towardsCamera, SceneVaryings input, bool front,
                      constant FrameUniforms &frame, constant DrawUniforms &draw, constant ShadingUniforms &shading,
                      depth2d<float> shadowMap, depth2d<float> groundDepthMap,
                      texture2d<float> shadingDataFirst, texture2d<float> shadingDataSecond) {
    color.a = waterfallOpacity(color.a, input.worldPosition, frame);
    color.rgb *= frame.brightness;
    return color;
}
`
