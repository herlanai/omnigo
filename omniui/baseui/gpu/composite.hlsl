// Slot zero holds the frame dimensions, layer count and background.
struct Fill { float4 bounds; float4 color; float4 bottom; float4 style; };
StructuredBuffer<Fill> fills : register(t0);
RWStructuredBuffer<uint> pixels : register(u0);

[numthreads(8, 8, 1)]
void main(uint3 id : SV_DispatchThreadID) {
    uint3 frame = (uint3)fills[0].bounds.xyz;
    if (any(id.xy >= frame.xy)) return;

 uint px=id.x, py=id.y, frameWidth=frame.x;
#define V2(a,b) float2(a,b)
#define V4(a,b,c,d) float4(a,b,c,d)
#define ABS2 abs
#define ASUINT asuint
#define STORE_RESULT uint4 packedResult=(uint4)clamp(result,0.0f,255.0f); pixels[py*frameWidth+px]=packedResult.x|(packedResult.y<<8)|(packedResult.z<<16)|(packedResult.w<<24);
// CONTROL_KERNEL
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
}
