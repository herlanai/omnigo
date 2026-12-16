#include <metal_stdlib>
using namespace metal;

struct Vertex { float4 position, color; };
struct Camera { float4 right, up, forward, eye; };
struct Pixel { float4 position [[position]]; float4 color; };

vertex Pixel world(uint i [[vertex_id]], uint j [[instance_id]],
                   device const Vertex *mesh [[buffer(0)]],
                   device const float4x4 *models [[buffer(1)]],
                   constant Camera &c [[buffer(2)]]) {
    float3 p = (models[j] * mesh[i].position).xyz - c.eye.xyz;
    float z = dot(c.forward.xyz, p);
    return {float4(dot(c.right.xyz,p), dot(c.up.xyz,p), z*c.forward.w+c.eye.w, z), mesh[i].color};
}
fragment float4 solid(Pixel p [[stage_in]]) { return p.color; }

struct Quad { float4 bounds, uv, rotation; };
struct Texel { float4 position [[position]]; float2 uv; float4 rect [[flat]]; };
vertex Texel overlay(uint i [[vertex_id]], uint j [[instance_id]],
                     device const Quad *sprites [[buffer(0)]],
                     constant float4 &scale [[buffer(1)]]) {
    constexpr float2 corners[] = {{0,0},{1,0},{0,1},{0,1},{1,0},{1,1}};
    Quad q = sprites[j];
    float2 p = (corners[i] - 0.5) * q.bounds.zw;
    float2 xy = q.bounds.xy + p*q.rotation.y + float2(-p.y,p.x)*q.rotation.x;
    return {float4(xy*scale.xy + float2(-1,1),0,1), corners[i], q.uv};
}
fragment float4 sampleAtlas(Texel p [[stage_in]], device const uchar4 *atlas [[buffer(0)]],
                            constant uint &stride [[buffer(1)]]) {
    uint2 xy = uint2(p.rect.xy + clamp(floor(p.uv*p.rect.zw),float2(0),p.rect.zw-1));
    float4 c = float4(atlas[xy.y*stride + xy.x]) / 255.0f;
    return float4(c.rgb*c.a,c.a);
}

struct StreamVertex { float4 position, color, data; };
struct StreamPixel {
    float4 position [[position]];
    float3 world, eye;
    float4 color, data;
    float tag [[flat]];
};
vertex StreamPixel streamWorld(uint i [[vertex_id]],
                               device const StreamVertex *vertices [[buffer(0)]],
                               constant Camera &c [[buffer(2)]]) {
    StreamVertex v = vertices[i];
    float3 delta = v.position.xyz - c.eye.xyz;
    float z = dot(c.forward.xyz, delta);
    float4 clip = float4(dot(c.right.xyz,delta), dot(c.up.xyz,delta), z*c.forward.w+c.eye.w, z);
    return {clip, v.position.xyz, c.eye.xyz, v.color, v.data, v.position.w};
}
