// Slot zero holds the frame dimensions, layer count and background.
struct Fill { float4 bounds; float4 color; float4 bottom; float4 style; };
StructuredBuffer<Fill> fills : register(t0);
StructuredBuffer<uint> scene : register(t1);
float4 backdropPixel(uint i) {
    uint v=scene[i];
    return float4(v&255u,(v>>8u)&255u,(v>>16u)&255u,v>>24u);
}
#define BACKDROP(ix,iy) backdropPixel((iy)*frameWidth+(ix))
// Select integer lanes before branching. Selecting packed colors as
// floats first can flush denormals or canonicalize NaN payloads.
uint atlasWord(uint n) {
    Fill f = fills[(uint)fills[0].style.y + n/16u];
    uint4 v = ((n&8u)==0u) ? (((n&4u)==0u) ? asuint(f.bounds) : asuint(f.color))
                             : (((n&4u)==0u) ? asuint(f.bottom) : asuint(f.style));
    return v[n&3u];
}
#define READ_WORD(n) atlasWord(n)
#ifdef WINDOW
RWTexture2D<unorm float4> target : register(u0);
#else
RWStructuredBuffer<uint> pixels : register(u0);
#endif

[numthreads(8, 8, 1)]
void main(uint3 id : SV_DispatchThreadID) {
    uint3 frame = (uint3)fills[0].bounds.xyz;
#ifdef WINDOW
    id.xy += (uint2)fills[0].bottom.xy;
    if (any(id.xy >= (uint2)fills[0].bottom.zw)) return;
#endif
    if (any(id.xy >= frame.xy)) return;

 uint px=id.x, py=id.y, frameWidth=frame.x;
#define V2(a,b) float2(a,b)
#define V4(a,b,c,d) float4(a,b,c,d)
#define ABS2 abs
#define ASUINT asuint
#ifdef WINDOW
#define STORE_RESULT target[id.xy]=saturate(result/255.0f);
#else
#define STORE_RESULT uint4 packedResult=(uint4)clamp(result,0.0f,255.0f); pixels[py*frameWidth+px]=packedResult.x|(packedResult.y<<8)|(packedResult.z<<16)|(packedResult.w<<24);
#endif
// CONTROL_KERNEL
#ifndef WINDOW
    float2 p = float2(id.xy) + 0.5;
    float4 dst = fills[0].color;
    dst.rgb *= dst.a;
    for (uint i = 1; i <= frame.z; ++i) {
        float4 box = fills[i].bounds;
        if (any(p < box.xy) || any(p >= box.xy + box.zw)) continue;

        float r = fills[i].style.x;
        float coverage = 1.0;
        if (r > 0.0) {
            float2 halfSize = box.zw * 0.5;
            float2 q = abs(p - box.xy - halfSize) - halfSize + r;
            float edge = length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - r;
            coverage = saturate(0.5 - edge);
        }
        float4 top = fills[i].color, bottom = fills[i].bottom;
        top.rgb *= top.a;
        bottom.rgb *= bottom.a;
        float t = saturate((p.y - box.y) / box.w);
        float4 src = lerp(top, bottom, t) * coverage;
        dst = src + dst * (1.0 - src.a);
    }
    uint4 v = (uint4)(saturate(dst) * 255.0 + 0.5);
    pixels[id.y * frame.x + id.x] = v.r | (v.g << 8) | (v.b << 16) | (v.a << 24);
#endif
}
