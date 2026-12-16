// The panorama occupies the upper half of the atlas. Trees, gravel and
// meadow occupy square tiles below. Sample inside each tile's mip borders.
constexpr sampler linearSampler(coord::normalized, address::clamp_to_edge, filter::linear, mip_filter::linear);

float3 panorama(texture2d<float> atlas, float2 uv) {
    return atlas.sample(linearSampler, clamp(uv, .002f, .998f)*float2(1,.5), level(0)).rgb;
}

float3 surfaceTile(texture2d<float> atlas, float2 uv, float index) {
    float2 coord = (float2(index,1)+mix(float2(.012),float2(.988),fract(uv)))/float2(3,2);
    float2 scale = float2(.325,.488);
    return atlas.sample(linearSampler,coord,gradient2d(dfdx(uv)*scale,dfdy(uv)*scale)).rgb;
}

// Mirror the seed used by trail() so shadows stay anchored as the camera moves.
float scatter(int i) {
    uint n=uint(i)*0x9e3779b9u;
    n^=n>>16;
    n*=0x7feb352du;
    n^=n>>15;
    return float(n&65535u)/65536.f;
}

float canopyShade(float offset, float distance) {
    int row=int(floor(distance*.5));
    float shadow=0;
    for(int j=row-1;j<=row+2;j++) {
        int seed=j*19+(offset<0?-7:7);
        float dx=offset-sign(offset)*(8.8+scatter(seed)*21);
        float dz=distance-2*j;
        float size=3.3+scatter(seed+2)*6.3;
        float2 uv=float2((dx-1.7)/(.52*size),(dz+.75)/(.21*size));
        uv.y+=.37*uv.x;
        shadow=max(shadow,1-smoothstep(.32,1.f,length(uv)));
    }
    return shadow;
}

fragment float4 material(StreamPixel p [[stage_in]], texture2d<float> atlas [[texture(0)]]) {
    float3 view = normalize(p.eye-p.world);
    float dist = length(p.eye-p.world);
    float3 color = p.color.rgb;
    int tag = int(p.tag);
    if (tag==3) {
        float u = .5 + atan2(-view.x,view.z)*.33;
        float v = .707 + asin(view.y)*2.32;
        return float4(panorama(atlas,float2(u,v)),1);
    }
    if (tag==2) {
        float4 tree = atlas.sample(linearSampler,(float2(0,1)+clamp(p.data.xy,.014f,.986f))/float2(3,2));
        if (tree.a<.46 || any(p.data.xy<0) || any(p.data.xy>1)) discard_fragment();
        color = tree.rgb*p.data.z*float3(.9,.86,.86);
    } else if (tag==1) {
        float2 xz=p.world.xz;
        float3 grit=surfaceTile(atlas,xz*.22,1);
        float3 grass=surfaceTile(atlas,xz*.19,2);
        float patch=surfaceTile(atlas,xz*.036,2).g;
        float lateral=abs(p.data.x+.24*(patch-.5)+.09*sin(xz.y*1.3));
        float track=1-smoothstep(.18,.6,abs(lateral-1.15));
        float3 dirt=mix(grit,float3(.69,.52,.37),.32)*(1.1-.24*track);
        dirt*=.81+.39*patch;
        float edge=smoothstep(3.55,4.85,lateral+1.5*(grit.g-.5)+.7*(patch-.5));
        color=mix(dirt,grass*float3(1.08,1.02,.85)*(.72+.54*patch),edge);
        float ford=min(abs(xz.y+222)-7,abs(xz.y+618)-9);
        float water=1-smoothstep(-.7,.65,ford+.8*(grit.r-.5)+.08*lateral);
        float ripple=sin(xz.x*6+xz.y*16+grit.g*5+p.data.w*.2);
        color=mix(color,mix(float3(.11,.32,.33),float3(.63,.81,.83),.39+.19*ripple)+.16*grit,water);
        float2 car=(p.data.yz-float2(.19,.04))/float2(1.68,2.78);
        float shade=1-smoothstep(.55,1.18,length(car));
        color*=1-.76*shade;
        if(lateral>4 && water<.5) color*=1-.46*canopyShade(p.data.x,-xz.y);
        float behind=p.data.z-1.6;
        float spread=.21+.2*max(0.f,behind);
        float wake=(1-smoothstep(.03,spread,abs(abs(p.data.y)-1.06)))*smoothstep(0.f,.9f,behind)*(1-smoothstep(1.f,5.f,behind));
        color=mix(color,mix(float3(.88,.73,.53),float3(.86,.97,1),water),wake*saturate(p.color.a/20)*(.25+.4*patch));
        color*=.88+.16*smoothstep(-.3,.22,sin(xz.y*.23+xz.x*.32)+patch);
    } else {
        float3 n=p.data.xyz;
        if(dot(n,view)<0) n=-n;
        float3 light=normalize(float3(-.8,.85,-.35));
        float diffuse=max(0.f,dot(light,n));
        float3 reflected=reflect(-view,n);
        float3 env=panorama(atlas,float2(.52+reflected.x*.45,.52-reflected.y*.23));
        float fresnel=pow(1-saturate(dot(n,view)),3.f);
        float glint=pow(saturate(dot(normalize(light+view),n)),48.f);
        color*=.77+.26*max(n.y,0.f)+.42*diffuse;
        if(tag==4) color=mix(color,env,.13+.38*fresnel)+glint*.68;
        if(tag==5) color=env*float3(.35,.46,.52)+float3(.02,.045,.065)+.14*fresnel;
        if(tag==6) color*=.64+.35*diffuse;
        if(tag==7) color=mix(color,env,.52)+.6*glint;
        if(tag==8) color=p.color.rgb;
    }
    float haze=smoothstep(12.f,155.f,dist);
    return float4(mix(color,float3(.30,.41,.46),haze*.47),1);
}
