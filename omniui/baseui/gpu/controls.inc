// Shared Metal / OpenCL / HLSL control pass. All colors in [0,255].
// Keep indices in float lanes, but bitcast the packed texture words.
#define LANE(f,n) (((n)&8u) == 0u ? (((n)&4u) == 0u ? (f).bounds[(n)&3u] : (f).color[(n)&3u]) : (((n)&4u) == 0u ? (f).bottom[(n)&3u] : (f).style[(n)&3u]))
#define UNIT(v) clamp((v),0.0f,1.0f)
if (fills[0].style.x > 0.0f) {
    uint tile = 1u + (px / 16u) + (py / 16u) * ((frameWidth + 15u) / 16u);
    float4 header = fills[tile].bounds;
    float4 result = fills[0].color;
    float2 pos = V2((float)px + 0.5f, (float)py + 0.5f);
    for (uint j = (uint)header.x; j < (uint)header.y; ++j) {
        Fill refs = fills[(uint)header.z + j/16u];
        uint index = (uint)LANE(refs,j);
        Fill op = fills[index];
        float4 limits = op.bottom;
        float2 fraction = min(pos+0.5f,limits.zw)-max(pos-0.5f,limits.xy);
        if (fraction.x <= 0.0f || fraction.y <= 0.0f) continue;
        float coverage = fraction.x*fraction.y;
        float4 box = op.bounds;
        float4 ink = op.color;
        uint kind = (uint)op.style.x;
        float thickness = op.style.y;
        float2 localPos = pos-box.xy;
        bool premul = false;
        if (kind >= 6u) {
            float4 pathInfo = fills[index+1u].color;
            uint first = (uint)pathInfo.x, countPath = (uint)pathInfo.y;
            if (kind == 8u) {
                bool inside=false;
                float2 a = fills[first+countPath-1u].bounds.xy;
                for (uint k=0u;k<countPath;k++) {
                    float2 b = fills[first+k].bounds.xy;
                    if ((a.y>pos.y)!=(b.y>pos.y) && pos.x<(b.x-a.x)*(pos.y-a.y)/(b.y-a.y)+a.x) inside=!inside;
                    a=b;
                }
                if (!inside) continue;
            } else {
                // Monotone x. Locate the first candidate segment; step curves
                // may have repeated x coordinates. Blend an entire run once.
                float margin = kind==6u ? thickness*0.5f+1.0f : 0.0f;
                uint lo=1u, hi=countPath-1u;
                while (lo<hi) {
                    uint mid=(lo+hi)/2u;
                    if (fills[first+mid].bounds.x<=pos.x-margin) lo=mid+1u;
                    else hi=mid;
                }
                float2 a=fills[first+lo-1u].bounds.xy;
                if (kind==7u) {
                    float2 b=fills[first+lo].bounds.xy;
                    float t=b.x>a.x ? UNIT((pos.x-a.x)/(b.x-a.x)) : 1.0f;
                    float edge=a.y+(b.y-a.y)*t;
                    float dx=max(-localPos.x,localPos.x-box.z);
                    float dy=max(min(edge,pathInfo.z)-pos.y,pos.y-max(edge,pathInfo.z));
                    coverage*=UNIT(0.5f-max(dx,dy));
                    ink.w=floor(ink.w*(0.45f-0.41f*UNIT(localPos.y/box.w))+0.5f);
                } else {
                    float nearest=margin;
                    for (uint k=lo;k<countPath;k++) {
                        float2 b=fills[first+k].bounds.xy;
                        float2 delta=b-a;
                        float den=dot(delta,delta);
                        float t=den>0.0f ? UNIT(dot(pos-a,delta)/den) : 0.0f;
                        nearest=min(nearest,length(pos-a-delta*t));
                        if (b.x>pos.x+margin) break;
                        a=b;
                    }
                    coverage*=UNIT(0.5f+0.5f*thickness-nearest);
                }
            }
        } else if (kind == 1u) {
            float2 delta = box.zw-box.xy;
            float den = dot(delta,delta);
            float t = den>0.0f ? UNIT(dot(localPos,delta)/den) : 0.0f;
            coverage *= UNIT(0.5f+thickness*0.5f-length(localPos-delta*t));
        } else {
            float2 extent = box.zw*0.5f;
            float2 centered = localPos-extent;
            float4 radii = fills[index+1u].bounds;
            float rad = centered.y < 0.0f ? (centered.x<0.0f?radii.x:radii.y) : (centered.x<0.0f?radii.w:radii.z);
            float2 offset = ABS2(centered)-extent;
            float radius = clamp(rad,0.0f,min(extent.x,extent.y));
            float2 q = offset+radius;
            float dist = length(max(q,V2(0.0f,0.0f))) + min(max(q.x,q.y),0.0f) - radius;
            if (kind == 2u) {
                float blur = op.style.z;
                if (max(offset.x,offset.y)>3.0f*blur+1.5f) continue;
                float z = max(dist,0.0f)/blur;
                ink.w = floor(ink.w*exp(-0.5f*z*z)+0.5f);
            } else {
                if (kind==0u && thickness>0.0f && min(extent.x,extent.y)>thickness) {
                    float inner = clamp(rad-thickness,0.0f,min(extent.x,extent.y)-thickness);
                    q = offset+thickness+inner;
                    float hole = length(max(q,V2(0.0f,0.0f))) + min(max(q.x,q.y),0.0f) - inner;
                    dist=max(dist,-hole);
                }
                coverage *= UNIT(0.5f-dist);
            }
            if (coverage<=0.0f) continue;
            if (kind>=3u) {
                float2 dims = fills[index+1u].color.xy;
                float2 source = localPos*dims/box.zw;
                if (kind==5u) {
                    float4 ranges = fills[index+1u].bottom;
                    float2 rel = pos-ranges.xy;
                    if (rel.x<0.0f || rel.y<0.0f || rel.x>=ranges.z || rel.y>=ranges.w) continue;
                    uint baseWord = (uint)op.style.w+(uint)dims.x*(uint)dims.y;
                    uint sx = baseWord+(uint)rel.x, sy = baseWord+(uint)ranges.z+(uint)rel.y;
                    Fill xx = fills[(uint)fills[0].style.y+sx/16u];
                    Fill yy = fills[(uint)fills[0].style.y+sy/16u];
                    source = V2((float)ASUINT(LANE(xx,sx)),(float)ASUINT(LANE(yy,sy)));
                }
                float2 uv = clamp(source,V2(0.0f,0.0f),dims-1.0f);
                uint sampleID = (uint)uv.y*(uint)dims.x+(uint)uv.x;
                uint wordID = (uint)op.style.w + (kind==4u ? sampleID/4u : sampleID);
                Fill block = fills[(uint)fills[0].style.y+wordID/16u];
                uint bits = ASUINT(LANE(block,wordID));
                if (kind==4u) {
                    coverage *= (float)((bits >> (8u*(sampleID&3u))) & 255u)/255.0f;
                } else {
                    ink = V4((float)(bits&255u),(float)((bits>>8u)&255u),(float)((bits>>16u)&255u),(float)(bits>>24u));
                    premul=true;
                }
            }
        }
        float alpha = ink.w*coverage/255.0f;
        ink.xyz *= premul ? coverage : alpha;
        ink.w *= coverage;
        result = floor(ink+result*(1.0f-alpha)+0.50001f);
    }
    STORE_RESULT
    return;
}
