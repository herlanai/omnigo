// The immutable source is the preceding dispatch. Sample the logical DIP
// grid at its texel centres. The separate rim is evaluated at output DPI.
float zoom=op.style.y;
float2 lensSize=floor(box.zw/zoom+0.5f);
float2 lensUV=clamp(localPos/box.zw,V2(0.0f,0.0f),V2(1.0f,1.0f));
float2 cell=min(floor(lensUV*lensSize),lensSize-1.0f);
float4 ranges=fills[index+1u].bottom;
if(ranges.z>0.0f){
    float2 rel=pos-ranges.xy;
    if(rel.x<0.0f || rel.y<0.0f || rel.x>=ranges.z || rel.y>=ranges.w) continue;
    uint sx=TO_UINT(op.style.w)+TO_UINT(rel.x),sy=TO_UINT(op.style.w)+TO_UINT(ranges.z)+TO_UINT(rel.y);
    cell=V2(TO_FLOAT(READ_WORD(sx)),TO_FLOAT(READ_WORD(sy)));
}
float2 centerOffset=(kind==10u ? cell+0.5f : lensUV*lensSize)-lensSize*0.5f;
float bevel=radius/zoom;
float2 bevelQ=ABS2(centerOffset)-lensSize*0.5f+bevel;
float2 direction=V2(0.0f,0.0f);
float normalDistance=max(bevelQ.x,bevelQ.y);
if(bevelQ.x>0.0f && bevelQ.y>0.0f){
    normalDistance=length(bevelQ);
    direction=bevelQ/normalDistance;
}else if(bevelQ.x>bevelQ.y) direction.x=1.0f;
else direction.y=1.0f;
if(centerOffset.x<0.0f) direction.x=-direction.x;
if(centerOffset.y<0.0f) direction.y=-direction.y;
if(kind==11u) {
    float keyLight=-0.6f*direction.x-0.8f*direction.y;
    float glint=keyLight*keyLight;
    float shine=0.19f+0.44f*glint*glint+0.065f*keyLight+0.24f*(1.0f-lensUV.x-lensUV.y)*keyLight;
    if(radii.w>=0.0f){
        float deltaLight=(lensUV.x-radii.w)*lensSize.x/max(18.0f,lensSize.y*0.8f);
        shine+=0.39f/(1.0f+deltaLight*deltaLight);
    }
    ink=V4(255.0f,255.0f,255.0f,floor(255.0f*clamp(shine,0.0f,0.96f)+0.5f));
}else{
    float2 sourceSize=fills[index+1u].color.xy;
    #define SCENE_X(i) TO_UINT(clamp(box.x+(TO_FLOAT(i)+0.5f)*zoom,0.0f,sourceSize.x-1.0f))
    #define SCENE_Y(i) TO_UINT(clamp(box.y+(TO_FLOAT(i)+0.5f)*zoom,0.0f,sourceSize.y-1.0f))
    float4 avg=V4(0.0f,0.0f,0.0f,0.0f);
    float2 loCell=max(cell-op.style.z,V2(0.0f,0.0f));
    float2 hiCell=min(cell+op.style.z+1.0f,lensSize);
    for(uint my=TO_UINT(loCell.y);my<TO_UINT(hiCell.y);my++){
        uint iy=SCENE_Y(my);
        for(uint mx=TO_UINT(loCell.x);mx<TO_UINT(hiCell.x);mx++){
            uint ix=SCENE_X(mx);
            avg+=BACKDROP(ix,iy);
        }
    }
    avg=floor(avg/((hiCell.x-loCell.x)*(hiCell.y-loCell.y))+0.5f);
    float depth=min(0.5f*min(lensSize.x,lensSize.y),clamp(bevel*0.4f,2.0f,11.0f));
    float lip=UNIT(1.0f-max(0.0f,bevel-normalDistance)/depth);
    float shift=radii.y*lip*lip;
    float transmission=radii.z>0.0f?1.0f:lip*(2.0f-lip);
    if(transmission>0.0f){
        float2 displaced=cell-direction*shift-centerOffset*radii.z;
        for(uint ch=0u;ch<3u;ch++){
            float2 uv=clamp(displaced+direction*((TO_FLOAT(ch)-1.0f)*shift*0.033f),V2(0.0f,0.0f),lensSize-1.0f);
            float2 base=floor(uv), weightUV=uv-base;
            float2 adjacent=min(base+1.0f,lensSize-1.0f);
            uint x0=SCENE_X(base.x),x1=SCENE_X(adjacent.x),y0=SCENE_Y(base.y),y1=SCENE_Y(adjacent.y);
            float a00=BACKDROP(x0,y0)[ch],a10=BACKDROP(x1,y0)[ch];
            float a01=BACKDROP(x0,y1)[ch],a11=BACKDROP(x1,y1)[ch];
            float interp0=a00+(a10-a00)*weightUV.x;
            float interp1=a01+(a11-a01)*weightUV.x;
            avg[ch]+=(interp0+(interp1-interp0)*weightUV.y-avg[ch])*transmission;
        }
    }
    ink.xyz=floor(avg.xyz+(ink.xyz-avg.xyz)*(ink.w/255.0f)+0.5f);
    ink.w=255.0f;
    #undef SCENE_X
    #undef SCENE_Y
}
