// World-space materials for Sky Pass. StreamPixel is provided by OmniGo.
constexpr sampler linearMip(coord::normalized, address::clamp_to_edge, filter::linear, mip_filter::linear);
float3 strata(texture2d<float> atlas,float2 uv) {
    float2 p=clamp(fract(uv),.001f,.999f)*.5f;
    return atlas.sample(linearMip,p,gradient2d(dfdx(uv)*.5f,dfdy(uv)*.5f)).rgb-.5f;
}
float3 sunrise(texture2d<float> atlas,float3 ray) {
    float3 sun=normalize(float3(.122,.176,-1));
    float distanceToSun=length(sun-ray);
    float3 horizon=float3(.988,.843,.68);
    float3 sky=mix(horizon,float3(.19,.56,.73),smoothstep(-.11f,.44f,ray.y));
    float2 uv=float2(.53+.32*ray.x,.42+.59*ray.y);
    float cloud=strata(atlas,uv).r+.5*strata(atlas,uv*1.93).r;
    sky=mix(sky,float3(1,.91,.82),smoothstep(.024f,.345f,cloud)*.72f*smoothstep(.005f,.17f,ray.y));
    sky+=float3(.55,.38,.17)*exp(-distanceToSun*8.6f);
    return sky+float3(.65,.68,.34)*exp(-distanceToSun*44);
}
struct Shaded {
    float4 rgba [[color(0)]];
    uint coverage [[sample_mask]];
};
fragment Shaded material(StreamPixel p [[stage_in]], texture2d<float> atlas [[texture(0)]]) {
    int tag=int(p.tag);
    float d=length(p.world-p.eye);
    float3 view=(p.eye-p.world)/d;
    float3 col=p.color.rgb;
    uint coverage=0xffffffffu;
    if(tag==0) return {float4(col,1),coverage};
    if(tag==8) return {float4(sunrise(atlas,-view),1),coverage};
    float3 n=normalize(p.data.xyz+float3(.00001));
    if(dot(n,view)<0)n=-n;
    float3 sunlight=normalize(float3(.81,.53,.05));
    float light=saturate(dot(n,sunlight));
    float rim=pow(1-saturate(dot(n,view)),3.f);
    if(tag==5){
        // A steeply foreshortened tree must never sample the adjacent
        // noise tile. Use partial sample coverage for fine needles.
        float2 uv=float2(.5f+p.data.x*.5f,p.data.y);
        float lod=clamp(log2(max(length(dfdx(uv)),length(dfdy(uv)))*1024.f),0.f,6.f);
        float margin=exp2(ceil(lod))*.5f/1024.f;
        if(uv.x<.5f+margin || uv.x>1.f-margin) discard_fragment();
        float4 t=atlas.sample(linearMip,uv,level(lod));
        if(t.a<.14f) discard_fragment();
        coverage=t.a<.31f ? 4u : (t.a<.49f ? 6u : (t.a<.68f ? 7u : 15u));
        col=t.rgb*col*(1.04f+.77f*(1-p.data.y))+float3(.15,.159,.052)*(1-p.data.y);
    }else if(tag==4 || tag==6){
        // Use an oblique projection through the stone, with strata crossing
        // the direction of the vertical runoff channels.
        float2 plane=tag==6 ? p.world.xz : float2(p.world.x+.71*p.world.z,p.world.y-.11*p.world.z);
        float3 large=strata(atlas,plane*float2(.0041,.0017));
        float2 eroded=plane+large.rg*float2(3.14,1.0);
        float3 grain=strata(atlas,eroded*float2(.027,.013))*.6+.58*strata(atlas,float2(p.world.z-.49*p.world.x,p.world.y+.37*p.world.x)*.018);
        float3 cracks=strata(atlas,eroded*float2(.009,.0012)+.4);
        float3 beds=strata(atlas,eroded*float2(.003,.019));
        float pore=abs(cracks.r+grain.r*.135);
        float vein=smoothstep(.004f,.042f,pore);
        float shading=.84+.38*large.r+.17*large.g+.47*grain.r+.31*grain.g+.21*beds.r+.31*cracks.g;
        shading*=.73+.27*vein;
        float3 stone=mix(float3(.28,.297,.29),float3(.63,.562,.469),saturate(.54+large.r*1.9+beds.r));
        float moss=smoothstep(.25f,.75f,n.y*.72f+large.r*1.74f+grain.r*.87f+.23f*cracks.r);
        if(tag==6)moss=1;
        float3 leaf=strata(atlas,p.world.xz*.012+plane*.003);
        float3 green=mix(float3(.059,.141,.112),float3(.27,.33,.152),saturate(.46+leaf.r*1.54+large.g));
        if(tag==6 && p.world.z < -2150)green+=float3(.102,.098,.028);
        float indent=saturate(.79+1.45*leaf.g+.59*leaf.r+.49*grain.g);
        col=mix(stone,green*(.7+.5*indent),moss)*shading;
        float occlusion=smoothstep(-.75f,.86f,n.y+large.r*.8);
        float sun=max(0.f,dot(normalize(n+.46*grain.rgb+.28*cracks.rgb),sunlight));
        float corridor=1-.62*(1-smoothstep(41.f,66.f,abs(p.world.z+355)))*(1-smoothstep(46.f,72.f,abs(p.world.x)));
        col*=corridor*(float3(.41,.55,.68)+float3(.22,.24,.21)*occlusion+float3(.97,.78,.51)*sun);
    }else if(tag==7){
        float3 ripple=strata(atlas,p.world.xz*float2(.041,.087));
        col=float3(.099,.317,.344)+float3(.44,.49,.43)*(.23+ripple.r*.61+.27*ripple.g);
    }else{
        // Diffuse woven nylon has a broad, low-intensity sheen. Confine
        // sharp reflections to the smoked visor and helmet.
        float3 key=normalize(float3(.54,.84,-.46));
        float3 refl=reflect(-view,n);
        float3 env=sunrise(atlas,refl);
        float spec=saturate(dot(reflect(-key,n),view));
        float sky=saturate(.46+.54*n.y);
        float3 ambient=float3(.32,.37,.423)+float3(.38,.4,.42)*sky;
        col*=ambient+float3(.61,.47,.33)*light;
        if(tag==3)col=mix(col,env,.28+.44*rim)+.26*pow(spec,36.f);
        if(tag==2)col+=.12*rim+.16*pow(spec,15.f);
        if(tag==1 || tag==9){
            float weave=strata(atlas,p.position.xy*.0029).b;
            col*=.95+.073*weave;
            col+=.072*rim+.034*pow(spec,5.f);
        }
        return {float4(col,1),coverage};
    }
    // A cool shadowed floor and warmer sunlit mist between ridgelines.
    float height=p.world.y-p.eye.y;
    float haze=1-exp(-max(0.f,d-24)*(.00096+.00082*saturate(-height/155)));
    float3 mist=mix(float3(.58,.728,.78),float3(1,.851,.685),smoothstep(95.f,1350.f,d));
    col=mix(col,mist,haze);
    col+=float3(.158,.109,.049)*exp(-length(-view-normalize(float3(.122,.176,-1)))*5.4)*smoothstep(12.f,326.f,d);
    return {float4(col,1),coverage};
}
