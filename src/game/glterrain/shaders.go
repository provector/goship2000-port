//go:build !headless || gl1

package glterrain

const vertexShader = `
layout(location=0) in vec4 vertexWord;
uniform vec4 actor[4];
layout(location=1) in vec4 plane;
layout(location=2) in vec4 instance;
uniform int mode;
out vec3 ray;
out vec2 disc;
uniform vec4 frame[14];
out float elevation;
flat out int ink;
flat out int tile;
flat out vec3 sharedZ;
uniform highp sampler2D contours;
flat out vec4 edgePoint[7];
// Each instance is a deterministic point in a periodic world volume.
// Translate it before wrapping around the eye, never in screen space.
vec3 scatter(uint id){
 uvec3 x=id*uvec3(747796405u,2891336453u,277803737u)+uvec3(19u,31u,97u);
 x=((x>>16u)^x)*2246822519u;
 return vec3((x>>16u)^x)*(1./4294967296.);
}
// Full mission meshes append the cell directory after all shared masks.
int coastValue(int base,int n){
 return int(texelFetch(contours,ivec2((n%24)/4,base+n/24),0)[n%4]);
}
bool offshore(vec2 pos){
 int base=textureSize(contours,0).y-171;
 if(base<0)return false;
 ivec2 cell=ivec2(floor(pos/8192.));
 if(any(lessThan(cell,ivec2(0)))||any(greaterThan(cell,ivec2(63))))return true;
 int start=coastValue(base,cell.x+64*(63-cell.y));
 ivec2 sub=ivec2(mod(pos,8192.)/256.);
 return (coastValue(start,sub.y*2+sub.x/16)&(1<<(sub.x%16)))!=0;
}
void precipitation(){
 vec3 rnd=scatter(uint(gl_InstanceID));
 vec3 velocity=frame[12].xyz;
 float t=frame[11].y;
 int kind=int(frame[11].x);
 bool flake=kind>=6;
 if(flake)velocity.y*=.7+.6*rnd.z;
 vec3 offset=velocity*t;
 if(flake)offset.xz+=10.*sin(vec2(1.7,1.3)*t+36.*rnd.xy);
 vec3 eye=frame[0].xyz+frame[1].xyz;
 vec3 local=mod((rnd+.5)*1280.+offset-eye,1280.)-640.;
 ray=local;elevation=1.;tile=0;ink=166;
 gl_Position=vec4(0.,0.,-2.,1.);
 float range=length(local);
 // Density, as well as tint, falls with local airborne dust.
 if(kind==5&&fract(dot(rnd,vec3(19.,71.,13.)))>=frame[11].w)return;
 if(range>635.||range<36.||fract(rnd.x*29.+rnd.z*7.)>frame[11].z)return;
 vec3 X=frame[2].xyz,Y=frame[3].xyz,Z=frame[4].xyz;
 vec3 v=vec3(dot(local,X),dot(local,Y),dot(local,Z));
 if(v.z<32.)return;
 if(kind==5&&offshore(eye.xz+local.xz))return;
 vec4 lens=frame[5];
 vec2 pixel=vec2(frame[0].w,frame[1].w);
 vec2 corner=vec2((gl_VertexID==1||gl_VertexID==2||gl_VertexID==4)?1.:-1.,(gl_VertexID==2||gl_VertexID>=4)?1.:-1.);
 vec3 speed=vec3(dot(velocity,X),dot(velocity,Y),dot(velocity,Z));
 vec2 trail=(speed.xy-speed.z*v.xy/v.z)*lens.xy/(pixel*v.z);
 trail*=min(.024,frame[7].y*.014/max(1.,length(trail)));
 vec2 across=length(trail)<.1?vec2(1.,0.):normalize(vec2(-trail.y,trail.x));
 float width=clamp(frame[7].y*(flake?.64:.32)/v.z,.56,frame[7].y*.003+.4);
 // Calibrated intensity above unity also increases stroke coverage.
 width*=sqrt(max(1.,frame[11].z));
 vec2 axis=vec2(across.y,-across.x);
 vec2 span=flake?axis*width+trail*.10:axis*width+trail;
 vec2 delta=(across*width*corner.x+span*corner.y);
 gl_Position=vec4(lens.xy*v.xy+(lens.zw+pixel*delta)*v.z,frame[6].x*v.z+frame[6].y,v.z);
 disc=vec2(rnd.x,range);
}

void main(){
 disc=vec2(0.);sharedZ=vec3(0.);
 if(mode==6){precipitation();return;}
 if(mode<0){
   gl_Position=vec4(vec2((gl_VertexID<<1)&2,gl_VertexID&2)*2.-1.,1.,1.);
   ink=0;tile=0;ray=vec3(0.);elevation=0.;return;
 }
 int id=int(instance.w);
 vec3 origin=vec3(float(id&63)*8192.0+4096.0,0.0,float(63-(id>>6))*8192.0+4096.0);
 vec3 base=(origin+instance.xyz-frame[0].xyz)-frame[1].xyz;
 bool moving=actor[0].w>0.;
 mat3 axes=mat3(actor[1].xyz,actor[2].xyz,actor[3].xyz);
 if(moving)base=actor[0].xyz;
 vec3 local=base+(moving?vertexWord.xyz*axes:vertexWord.xyz);
 vec3 v=vec3(dot(local,frame[2].xyz),dot(local,frame[3].xyz),dot(local,frame[4].xyz));
 ray=local;
 vec4 lens=frame[5];
 if(actor[0].w==2.)v=vec3(dot(base,frame[2].xyz),dot(base,frame[3].xyz),dot(base,frame[4].xyz))+4.*vertexWord.xyz;
 if(actor[0].w==3.)v=vec3(dot(base,frame[2].xyz),dot(base,frame[3].xyz),dot(base,frame[4].xyz));
 if(vertexWord.w<0.){
   disc=plane.xy;
   if(!moving)v=vec3(dot(base,frame[2].xyz),dot(base,frame[3].xyz),dot(base,frame[4].xyz))+4.*vertexWord.xyz;
   if(!moving && vertexWord.w < -327680. && v.z>0.){
    // Inclusive midpoint discs have a centre pixel even at radius zero.
    float rx=floor(4.*plane.z*lens.x/(frame[0].w*v.z));
    float ry=floor(rx*frame[7].x/frame[7].w+.0001);
    vec2 pixel=vec2(frame[0].w,frame[1].w);
    vec2 uv=(lens.xy*v.xy/v.z+lens.zw+1.)/pixel;
    v.xy+=(floor(uv)+.5-uv)*pixel*v.z/lens.xy;
    v.xy+=disc*(vec2(rx+floor(rx*.125),ry)+.50)*v.z*vec2(frame[0].w,frame[1].w)/lens.xy;
   }else v.xy+=disc*plane.z*4.*vec2(moving?1.125:1.,frame[7].x/frame[7].w);
 }
 gl_Position=vec4(lens.xy*v.xy+lens.zw*v.z,frame[6].x*v.z+frame[6].y,v.z);
 if(actor[0].w==3.)gl_Position.xy+=vertexWord.xy*frame[0].ww*vec2(1.,frame[1].w/frame[0].w)/frame[7].xw*v.z;
 vec3 eye=moving?axes*(-base):-base;
 if(vertexWord.w>=0. && (vertexWord.w<2097152.||vertexWord.w>=4194304.) && dot(eye,plane.xyz)+plane.w < -131072.0)gl_Position=vec4(0.,0.,-2.,1.);
 elevation=moving?1.:vertexWord.y+instance.y;ink=int(vertexWord.w<0.?-1.-vertexWord.w:vertexWord.w);tile=id;
 // A horizontal footprint of an upright actor at world zero shares
 // the terrain ray equation, just like static paint on the same ground.
 if(actor[0].w==1. && actor[2].y==1. && plane.y>0. && plane.x==0. && plane.z==0.)
   elevation=local.y+frame[1].y+frame[0].y;
 // Flag terrain instances independently of model ink reuse.
 if(!moving&&all(equal(instance.xyz,vec3(0.))))tile+=4096;
 // One homogeneous contour per source polygon. Triangulation must not
 // restart a memory fill. Keep points behind the eye homogeneous, too.
 bool stroke=moving&&vertexWord.w>0.&&vertexWord.w<4194304.&&(ink&524288)!=0;
 if(stroke)ink&=~524288;
 if((ink&8388608)!=0||stroke){
   // Keep the compact silhouette tag for the ground-contact test.
   if(v.z>0.&&(!stroke||v.z>=32.)){
    vec2 unit=vec2(frame[0].w,frame[1].w);
    // Foliage boundary lines and their fills share rounded endpoints.
    vec2 uv=(gl_Position.xy/v.z+1.)/unit;
    gl_Position.xy+=(floor(uv)+.5-uv)*v.z*unit;
   }
 }
 if((ink&4194304)!=0){
   if(frame[9].z==0.){
    // Build screen-clipped, inclusive source edges once per vertex.
    // The .5 pixel centre offset is already in the lens. Projecting
    // then flooring gives the software rounded physical pixel.
    vec2 size=round(2./vec2(frame[0].w,frame[1].w));
    vec2 limits=size-vec2(1.,1.+frame[7].z);
    vec3 last=vec3(0.);
    // Include the new edge made when the near plane cuts a face.
    // Without it the paired fill can restart at the viewport boundary.
    vec3 incoming=vec3(0.),outgoing=vec3(0.);
    for(int k=-1;k<7;k++){
     vec3 q=base+texelFetch(contours,ivec2(k<0?5:min(k,5),(ink>>8)&1023),0).xyz;
     vec3 a=vec3(dot(q,frame[2].xyz),dot(q,frame[3].xyz),dot(q,frame[4].xyz));
     vec3 end=vec3(lens.xy*a.xy+lens.zw*a.z,a.z);
     vec3 begin=last;last=end;
     if(k<0)continue;
     edgePoint[k]=vec4(0.,-2.,0.,-2.);
     if(k==6){begin=incoming;end=outgoing;}
     if(max(begin.z,end.z)<32.)continue;
     if(begin.z<32.){begin=mix(begin,end,(32.-begin.z)/(end.z-begin.z));incoming=begin;}
     if(end.z<32.){end=mix(end,begin,(32.-end.z)/(begin.z-end.z));outgoing=end;}
     vec2 p=(begin.xy/begin.z*vec2(.5,-.5)+.5)*size-.5;
     vec2 r=(end.xy/end.z*vec2(.5,-.5)+.5)*size-.5;
     // Keep off-screen left/right boundaries as vertical contributors.
     for(int j=0;j<2;j++){
       float low=j==0?0.:frame[7].z;
       float high=limits[j];
       if(p[j]!=r[j]){
         float u=clamp((clamp(p[j],low,high)-p[j])/(r[j]-p[j]),0.,1.);
         float v=clamp((clamp(r[j],low,high)-p[j])/(r[j]-p[j]),0.,1.);
         if(u<=v){vec2 tmp=mix(p,r,u);r=mix(p,r,v);p=tmp;}
       }
     }
     p=floor(clamp(p,vec2(0.),limits)+.5);
     r=floor(clamp(r,vec2(0.),limits)+.5);
     edgePoint[k]=p.y<=r.y?vec4(p,r):vec4(r,p);
    }
   }
   ink=(((ink>>18)&7)<<16)|(ink&255);
 }
 // The verified coplanar group is painted more than once. Solve one
 // common reciprocal-depth plane in lens coordinates. Use actual points,
 // since the old plane constant is rounded. Panel axes can be unit length.
 if((ink&1048576)!=0){
   int panel=(ink>>16)&3;
   ink&=65535;
   // Ground markings must use precisely the terrain's ray equation.
   // Algebraically equivalent reciprocal planes still round differently.
   if((!moving||actor[0].w==1.) && !(elevation==0. && plane.x==0. && plane.z==0.)){
     bool axial=dot(abs(sign(plane.xyz)),vec3(1.))==1.;
     vec3 axis=axial?sign(plane.xyz):plane.xyz;
     if(panel!=0){
       axial=true;
       axis=vec3(0.);
       axis[panel-1]=sign(plane[panel-1]);
     }
     vec3 normal=moving?axis*axes:axis;
     float offset=dot(normal,base)+(axial?dot(axis,vertexWord.xyz):-plane.w);
     if(abs(offset)>.0001){
       vec3 X=frame[2].xyz,Y=frame[3].xyz,Z=frame[4].xyz;
       sharedZ=vec3(dot(normal,X)/dot(X,X),dot(normal,Y)/dot(Y,Y),dot(normal,Z)/dot(Z,Z))/offset;
     }
   }
 }
}`
const fragmentShader = `
uniform highp sampler2D paletteTex, patterns;
in vec3 ray;
in vec2 disc;
uniform vec4 frame[14];
uniform int mode;
in float elevation;
flat in int ink;
flat in int tile;
flat in vec3 sharedZ;
layout(location=0) out vec4 color;
 layout(location=1) out vec4 indexed;
uniform highp sampler2D behind;
uniform highp sampler2D grain;
uniform vec4 detail[5];
uniform highp sampler2D wave;
flat in vec4 edgePoint[7];

// Match rasterlayout's inverse mapping, including 400-wide quarter pixels.
float logicalX(float x){
 return floor(x*frame[7].x+(frame[7].x==.8?.2:0.)+.00001);
}
ivec2 logicalPixel(vec2 pos){
 float y=floor(frame[7].y-pos.y-frame[7].z);
 return ivec2(logicalX(floor(pos.x)),floor(y*frame[7].w+.00001));
}
// The CPU edge walker visits both endpoints. On a shallow edge one
// physical row can include a run of pixels, not just its intersection.
ivec2 extentAt(vec2 pos,int shift){
 float y=floor(frame[7].y-pos.y);
 float lo=floor(pos.x),hi=lo;
 bool left=false,right=false;
 for(int k=0;k<7;k++){
   vec4 e=edgePoint[k];
   if(y<e.y||y>e.w)continue;
   float x=e.x,z=e.z;
   float dx=abs(z-x),dy=e.w-e.y,row=y-e.y;
   if(dy>0.){
    float dir=sign(z-x);
    if(dx>=dy){
      float a=row==0.?0.:1.+floor((floor(dx*.5)+(row-1.)*dx)/dy);
      float b=row==dy?dx:floor((floor(dx*.5)+row*dx)/dy);
      z=x+dir*b;x+=dir*a;
    }else{
      x+=dir*floor((row*dx+floor((dy-1.)*.5))/dy);
      z=x;
    }
   }
   left=left||min(x,z)<=floor(pos.x);
   right=right||max(x,z)>=floor(pos.x);
   lo=min(lo,min(x,z));hi=max(hi,max(x,z));
 }
 return ivec2(left?logicalX(lo):0.,right?logicalX(hi):319.)>>shift;
}

int prefixAt(int x,int y,int parity){
 if(x<parity)return 0;
 return int(round(texelFetch(patterns,ivec2(x,200+y),0)[parity]*255.));
}
// The paired state advances by (A,H)->(A xor H xor source,A).
// For two different starting states the source cancels. Their XOR
// difference follows a linear period-three transform, independent of x.
int replica(ivec2 xy,ivec2 span,int seed){
 int start=span.x+((span.y-span.x+1)&1);
 if(xy.x<start)return seed;
 int parity=start&1;
 int a=prefixAt(start-2,xy.y,parity)^seed;
 int h=prefixAt(start-1,xy.y,parity)^seed^3;
 int i=xy.x-start;
 int v=(i>>1)%3;
 int delta=(i&1)==0?(v==0?(a^h):(v==1?h:a)):(v==0?a:(v==1?(a^h):h));
 return prefixAt(xy.x,xy.y,parity)^delta;
}
float patchPhase(vec2 p){
 vec2 cell=floor(p);
 return fract(dot(mod(cell,vec2(73.,101.)),vec2(.618034,.414214)));
}
int surfaceInk(vec2 lattice,vec2 uv,int trial,int seed){
 int cycle=0;
 if(trial==1 && frame[9].w>=0.){
   float detail=patchPhase(floor(lattice));
   float delay=patchPhase(floor(uv/96.)+step(vec2(.85),fract(uv/96.))*detail);
   cycle=int(floor(frame[9].w+delay*6.))%6;
 }
 ivec2 ij=ivec2(mod(floor(lattice),vec2(320.,200.)));
 if(cycle!=0){
    int packedInk=int(round(texelFetch(patterns,ij+ivec2(0,200),0)[2+cycle/4]*255.));
    return ((packedInk>>(2*(cycle%4)))&3)^seed;
 }
 return int(round(texelFetch(patterns,ij,0)[seed]*255.));
}
// Integral of 1 - smoothstep(30,120,height) in metres. A segment
// crossing the layer needs just its two endpoints, even at grazing angles.
float fogColumn(float h){
 float u=clamp((h-30.)/90.,0.,1.);
 return min(h,30.)+90.*u*(1.-u*u*(1.-.5*u));
}
float groundFog(float a,float b){
 return abs(b-a)<.1?1.-smoothstep(30.,120.,(a+b)*.5):
        clamp((fogColumn(b)-fogColumn(a))/(b-a),0.,1.);
}
// The cockpit clearance tape advances 15.24 m for 64 vertical units.
const float metresY=.238125;
// The last mip levels can round a nominally neutral channel to 127 or
// 129. Suppress both detail and specular energy as the footprint approaches
// a full repeat. Match the upper bound of the anisotropic sampler.
float resolved(vec2 dx,vec2 dy){
 vec2 span=vec2(dot(dx,dx),dot(dy,dy));
 return 1.-smoothstep(.0625,1.,max(min(span.x,span.y),.0625*max(span.x,span.y)));
}
float surfaceFade(vec4 f,float rangeM){
 float h=f.y==0.?1.:1.-smoothstep(.6*f.y,f.y,f.x);
 float r=f.z==0.?1.:1.-smoothstep(.35*f.z,f.z,rangeM);
 return h*r*f.w;
}
vec2 hillSamples(vec2 pos,vec2 x,vec2 y,int channel){
 float a=textureGrad(grain,pos/16.,x/16.,y/16.)[channel];
 float b=textureGrad(wave,pos/31.,x/31.,y/31.)[channel==1?3:2];
 return ((vec2(a,b)*255.-128.)/127.)*vec2(resolved(x/16.,y/16.),resolved(x/31.,y/31.));
}
float hillside(vec3 pos,vec3 x,vec3 y,int channel){
 // World-aligned projection on the dominant planes. Most faces use
 // only XZ. Fade in side projections before a face becomes vertical.
 vec3 n=abs(cross(x,y));
 vec3 w=max(vec3(0.),n-.42*max(n.x,max(n.y,n.z)));
 w/=max(1e-20,w.x+w.y+w.z);
 vec2 m=vec2(0.);
 if(w.y>0.)m+=w.y*hillSamples(pos.xz,x.xz,y.xz,channel);
 if(w.x>0.)m+=w.x*hillSamples(pos.zy,x.zy,y.zy,channel);
 if(w.z>0.)m+=w.z*hillSamples(pos.xy,x.xy,y.xy,channel);
 return dot(m,vec2(.74,1.05));
}
// Return a contrast multiplier and a light contribution. Apply the same
// sample to both the palette and the clear source used by dense fog.
void ripples(vec2 pos,vec2 x,vec2 y,float power,float light,vec3 base,
             out float mult,out vec3 add){
 const mat2 pool=mat2(.929,.37,-.37,.929);
 const mat2 shortWave=mat2(.71,-.704,.704,.71);
 mult=1.;add=vec3(0.);
 if(detail[1].z==1.){
    vec2 a=pool*x/18.,b=pool*y/18.;
    float v=textureGrad(wave,pool*pos/18.,a,b).a;
    mult+=power*.21*resolved(a,b)*(v*255.-128.)/127.;
    return;
 }
 vec2 a=pool*x/26.,b=pool*y/26.;
 vec2 c=shortWave*x/10.7,d=shortWave*y/10.7;
 float resolve=resolved(a,b);
 if(resolve==0.)return;
 vec2 u=(textureGrad(wave,pool*pos/26.+detail[3].xy,a,b).rg*255.-128.)/127.;
 vec2 v=(textureGrad(wave,shortWave*pos/10.7+detail[4].xy,c,d).rg*255.-128.)/127.;
 v*=resolved(c,d);
 vec2 offset=vec2(.55*u.x+.36*u.y+.28*v.x-.35*v.y,.88*u.y-.2*u.x+.43*v.y+.2*v.x);
 vec3 norm=normalize(vec3(.115*offset.x,1.,.147*offset.y));
 float exposure=smoothstep(.04,.40,dot(base,vec3(.22,.65,.13)));
 float tilt=dot(norm,normalize(vec3(.18,.56,1.)))-.482;
 power*=resolve;
 mult+=power*tilt*.80;
 add=power*vec3(.10,.12,.13)*offset.y*(.35+.65*exposure)*mix(.08,1.,light);
 if(light>0.){
    vec3 sun=normalize(vec3(detail[3].z,.268,detail[3].w));
    vec3 eye=ray*vec3(.125,metresY,.125);
    float glint=dot(reflect(normalize(eye),norm),sun);
    // Analytic pixel width avoids taking fwidth inside a material branch.
    float aa=clamp(.65*(length(x)+length(y))/max(.1,length(eye)),.0001,.004);
    float spark=smoothstep(.9976-aa,.9997+aa,glint);
    add+=power*light*exposure*vec3(.81,.94,1.)*(.074*pow(max(0.,glint),75.)+.46*spark);
 }
}


void main(){
 // Exact authored zero-height layers share one ray-plane depth. This
 // removes tessellation-dependent interpolation error without lifting
 // any vertex or displacing intervening slopes or raised structures.
 gl_FragDepth=gl_FragCoord.z;
 indexed=vec4(166./255.,0.,0.,1.);
 vec2 samplePos=gl_FragCoord.xy+frame[9].xy;
 float altitude=frame[0].y+frame[1].y;
 int effect=int(frame[11].x);
 float amount=frame[11].z;
 float fogAmount=effect==4?amount:frame[12].w;
 if(mode==6){
   // This opaque foreground has no historical destination index. Reserve
   // (0,255) so the later indexed rain cannot punch holes in a streak.
   indexed=vec4(0.,1.,0.,1.);
   vec3 tint=texelFetch(paletteTex,ivec2(174,0),0).rgb;
   vec3 hue=effect>=6?vec3(.94,.97,1.):(effect==5?vec3(.86,.61,.32):vec3(.59,.72,.87));
   color=vec4(mix(tint,hue,min(1.,amount*(.4+.55*disc.x))),1.);
   return;
 }
 if(mode<0){
   vec2 pos=vec2(samplePos.x,frame[7].y-samplePos.y-frame[7].z)*frame[7].xw;
   vec2 normal=frame[8].zw;
   float area=dot(normal,normal);
   if(area<1.){indexed.x=166./255.;color=texelFetch(paletteTex,ivec2(166,0),0);return;}
   float h=dot(pos-frame[8].xy,normal)/area;
   int sky=161+int(clamp(floor(-log2(max(.00001,h))),0.,13.));
   ivec2 address=logicalPixel(samplePos);
   bool bright=((address.x+address.y)&1)==0;
   indexed.x=float(sky+(bright?1:0))/255.;
   vec4 dark=texelFetch(paletteTex,ivec2(sky,0),0);
   vec4 light=texelFetch(paletteTex,ivec2(sky+1,0),0);
   color=frame[2].w>1.5?.5*(light+dark):(bright?light:dark);
   if((frame[6].w>=0. && frame[10].w>0.)||fogAmount>0.){
     // The procedural sky also covers the area beyond the outer ring.
     // Match the opaque distance colour below and just above the horizon.
     vec2 slope=(samplePos*vec2(frame[0].w,frame[1].w)-1.-frame[5].zw)/frame[5].xy;
     float altitudeRay=normalize(frame[4].xyz+4.*(frame[2].xyz*slope.x+frame[3].xyz*slope.y)).y;
     float low=1.-smoothstep(.0,.08+.15*frame[13].z,altitudeRay);
     float strength=frame[10].w;
     if(fogAmount>0.){
        float h=(frame[0].y+frame[1].y)*metresY;
        float mist=groundFog(h,h+altitudeRay*16000.*metresY);
        float skyFog=(1.-smoothstep(.0,.28,altitudeRay))*mist*min(1.,fogAmount);
        strength=max(strength*low,skyFog);
        low=1.;
     }
     color=mix(color,texelFetch(paletteTex,ivec2(174,0),0),strength*low);
     if(strength*low>.5)indexed.x=174./255.;
   }
   if(effect==3){
     // Distant sheet lightning only touches the sky, before composition.
     // Keep a small, comparable lift against both GREY and DARK skies.
     color.rgb=min(vec3(1.),color.rgb+vec3(1.25,1.35,1.5)*frame[11].w*min(1.,amount));
   }
   if(effect==8){
     vec2 slope=(samplePos*vec2(frame[0].w,frame[1].w)-1.-frame[5].zw)/frame[5].xy;
     vec3 dir=normalize(frame[4].xyz+4.*(frame[2].xyz*slope.x+frame[3].xyz*slope.y));
     float t=frame[11].y;
     float curtain=dir.y-.24-.07*sin(8.*dir.x+3.*dir.z+t*.28)-.025*sin(22.*dir.z+t*.46);
     float glow=(1.-smoothstep(.0,.21,abs(curtain)))*smoothstep(.01,.17,dir.y);
     glow*=.63+.23*sin(113.*dir.x+47.*dir.z+t*.5)+.12*sin(192.*dir.x-16.*dir.z-t*.3);
     color.rgb=mix(color.rgb,vec3(.24,.91,.72),min(.94,amount*glow*.76));
   }
   return;
 }
 // Interpolate relative to the camera, add the integral origin last.
 // Use the steep face's dominant plane for the raised jungle skirts.
 vec3 dx=dFdx(ray),dy=dFdy(ray);
 vec3 wp=(ray+frame[1].xyz)+frame[0].xyz;
 vec3 n=abs(cross(dx,dy));
 if(dot(disc,disc)>1.) discard;
 if(any(notEqual(sharedZ,vec3(0.)))){
    vec2 ndc=samplePos*vec2(frame[0].w,frame[1].w)-1.0;
    vec2 slope=(ndc-frame[5].zw)/frame[5].xy;
    gl_FragDepth=0.5+0.5*(frame[6].x+frame[6].y*dot(sharedZ,vec3(slope,1.)));
 }else if(elevation==0.0 && altitude!=0.0){
    vec2 ndc=samplePos*vec2(frame[0].w,frame[1].w)-1.0;
    vec2 slope=(ndc-frame[5].zw)/frame[5].xy;
    float invZ=-(dot(4.0*slope,vec2(frame[2].y,frame[3].y))+frame[4].y)/altitude;
    // A rounded tree base may intersect the ground several cells
    // in front of its actual root at grazing incidence. It is not
    // a decal on that nearer cell. Keep real depth in that case.
    if((ink&8388608)==0 || invZ*(1./gl_FragCoord.w-4096.)<=1.)
      gl_FragDepth=0.5+0.5*(frame[6].x+frame[6].y*invZ);
 }
 int lo=ink&255,hi=(ink>>8)&255,role=(ink>>16)&127;
 // Source mapped spans index by physical pixel, including paired inks.
 ivec2 xy=logicalPixel(samplePos);
 bool odd=((xy.x+xy.y)&1)!=0;
 bool mat=role==7&&hi==236&&lo==0&&detail[1].x>0.;
 if(lo==0&&hi!=0){if(odd&&!(mat&&detail[1].x==2.))discard;lo=hi;}
 if(mode==1){color=vec4(float(lo)/255.,float(hi)/255.,float((lo*17+hi*43)&255)/255.,1.);return;}
 if(mode==2){float v=log2(max(1.,1./gl_FragCoord.w/32.))/log2(frame[6].z/32.);color=vec4(vec3(1.-v),1.);return;}
 if(mode==3){color=vec4(float(tile&255)/255.,float((tile&4095)>>8)/255.,1.,1.);return;}
 // Mode 4 only runs after the indexed attachment has been detached.
 if(ink==0||ink==65535){
  if(mode==5){
    color=vec4(0.);
    indexed=vec4(0.,16./255.,0.,1.);
    return;
  }
  if(mode!=4)discard;
  ivec2 bg=ivec2(round(texelFetch(behind,ivec2(gl_FragCoord.xy),0).rg*255.));
  if(ink==0){
   if(bg.x<96)discard;
   bg.x=(bg.x|2)-1;
  }else{
   if((bg.x&240)!=96)discard;
   bg.x=(bg.x&15)|24;
  }
  color=vec4(texelFetch(paletteTex,bg,0).rgb,1.);
  return;
 }
 int index=odd?hi:lo;
 float mean=0.;
 if(hi==0){
   bool field=role==1;
   if(role==3){mean=1.;index=lo;}
   else if(frame[3].w<0.5||(field&&frame[4].w>1.5))index=odd?(lo^7):lo;
   else if(frame[4].w>0.5 && (field||role==2||role==5||role==6||role==7)){
      int trial=int(frame[9].z);
      if(trial==0 && (field||role==2||role==6)){
        int shift=field?1:0;
        ivec2 span=extentAt(samplePos,shift);
        ivec2 at=clamp(xy,ivec2(0),ivec2(319,199));at.x>>=shift;
        index=(lo&252)+replica(at,span,lo&3);
      }else{
      vec2 uv=wp.xz;
      vec2 footprint=max(abs(dx.xz),abs(dy.xz));
      if((role==2||role==5||role==7)&&max(n.x,n.z)>n.y){
         uv=vec2(n.x>n.z?wp.z:wp.x,wp.y);
         footprint=vec2(n.x>n.z?footprint.y:footprint.x,max(abs(dx.y),abs(dy.y)));
      }
      vec2 pitch=field?vec2(12.,6.):vec2(role==5?6.:10.);
      vec2 lattice=uv/pitch;
      if(role==5 && any(notEqual(disc,vec2(0.))))lattice=disc*24.+wp.xz;
      index=(lo&252)+surfaceInk(lattice,uv,(role==5||role==7)?0:trial,lo&3);
      footprint/=pitch;
      if(role!=5&&role!=7)mean=smoothstep(1.5,4.,field?max(footprint.x,footprint.y):length(footprint)*.70710678);
      }
   }else index=(lo&252)|(((xy.x>>2)^(xy.y>>2))&3);
 }
 int band=0;
 float progress=0.;
 if(frame[6].w>=0.){
    float onset=frame[6].w;
    float full=frame[10].x;
    float distanceToEye=length(ray);
    if(frame[10].y!=0.){
      // Entire Map uses distance to the edge along this ray. Never
      // pull the curtain across nearby terrain as a cell is crossed.
      vec2 eye=frame[0].xz+frame[1].xz;
      vec2 remaining=mix(eye,524288.-eye,step(vec2(0.),ray.xz));
      vec2 toEdge=remaining*distanceToEye/max(abs(ray.xz),vec2(.001));
      float extension=max(0.,min(toEdge.x,toEdge.y)-full);
      onset+=extension;full+=extension;
    }
    progress=15.*clamp((distanceToEye-onset)/(full-onset),0.,1.);
    band=int(round(progress));
 }
 indexed.rg=vec2(float(index),float(band))/255.;
 color=texelFetch(paletteTex,ivec2(index,band),0);
 if(mean>0.){
    vec4 sum=vec4(0.);
    for(int k=0;k<4;k++)sum+=texelFetch(paletteTex,ivec2((lo&252)+k,band),0);
    color=mix(color,sum*.25,mean);
 }
 if(role==4)color=.5*(texelFetch(paletteTex,ivec2(137,band),0)+texelFetch(paletteTex,ivec2(140,band),0));
 if(frame[10].z>0. && progress>0. && progress<15. && mean==0. && role!=4){
   int neighbour=band+(progress>float(band)?1:-1);
   color=mix(color,texelFetch(paletteTex,ivec2(index,neighbour),0),abs(progress-float(band)));
 }
 // Preserve the actual odd/even destination index even for a smoothed
 // checkerboard. Averaging belongs only to the displayed palette colours.
 bool water=tile>=4096&&hi>=16&&hi<=20&&(lo==0||(lo>=16&&lo<=20));
#ifdef PLAIN_WORLD
 bool average=false;
 float modulation=1.;
 vec3 shine=vec3(0.);
#else
 // Mixed relief pairs were historically untouched in On and Original.
 // Only Off promotes them to the existing hill average and strata path.
 if(hi!=0&&hi!=lo&&detail[1].x==2.&&(role==1||role==2))role+=12;
 bool hill=role>=13&&role<=15;
 bool pair=hi!=lo;
 bool land=mat||(tile>=4096&&role>=8&&role<=15&&(!hill||detail[1].y>0.)&&(!pair||detail[1].x>0.));
 bool average=land&&pair&&detail[1].x==2.;
 if(average){
    vec4 other=texelFetch(paletteTex,ivec2(odd?lo:hi,band),0);
    if(frame[10].z>0.&&progress>0.&&progress<15.){
       int nextBand=band+(progress>float(band)?1:-1);
       other=mix(other,texelFetch(paletteTex,ivec2(odd?lo:hi,nextBand),0),abs(progress-float(band)));
    }
    color=.5*(color+other);
 }
 float modulation=1.;
 vec3 shine=vec3(0.);
 if(land&&detail[0].w>0.){
    float weight=surfaceFade(detail[0],length(ray.xz)*.125);
    if(weight>0.){
       if(hill){
          vec3 units=vec3(.125,metresY,.125);
          modulation+=weight*hillside(wp*units,dx*units,dy*units,role-13);
       }else{
          vec2 uv=(ray.xz+frame[1].xz+mod(frame[0].xz,128.))/128.;
          // Paired pavement uses the finer aggregate scale. E0 and F2
          // identify road inks only inside the classified paving role.
          bool paved=role==12&&pair;
          bool asphalt=paved&&(lo==224||hi==224||lo==242||hi==242);
          float repeats=asphalt?3.:(paved?2.:1.);
          vec2 tx=dx.xz*(repeats/128.),ty=dy.xz*(repeats/128.);
          vec4 mask=textureGrad(grain,uv*repeats,tx,ty);
          float gain=weight*(asphalt?.85:(paved?.6:(role==12?.5:1.)))*resolved(tx,ty);
          modulation+=((mask[mat?3:min(3,role-8)]*255.-128.)/127.)*gain;
       }
    }
 }else if(water&&detail[1].z>0.&&elevation<=0.){
    float power=surfaceFade(detail[2],length(ray.xz)*.125);
    if(power>0.){
       float light=detail[1].w*(1.-smoothstep(0.,8.,progress));
       if(effect==3||effect==5||effect==7||fogAmount>0.)light=0.;
       else if(effect==2||effect==6)light*=.15;
       ripples(wp.xz*.125,dx.xz*.125,dy.xz*.125,power,light,color.rgb,modulation,shine);
    }
 }
 if(modulation!=1.||any(notEqual(shine,vec3(0.))))color.rgb=clamp(color.rgb*modulation+shine,0.,1.);

#endif
 // Retain the indexed band for historical destination operations.
 // For dense fog blend directly from the original ink, once, so a
 // sub-100% maximum cannot quantize distant silhouettes out of sight.
 float transmission=1.;
 if(frame[13].z>0.||fogAmount>0.){
    float u=progress/15.;
    float weight=frame[13].y==0.?u*u*(3.-2.*u):u;
    if(frame[13].y==2.)weight=(1.-exp(-4.*u*u))/.98168436;
    float base=weight*frame[13].x;
    float blend=frame[13].z;
    float total=base;
    if(fogAmount>0.){
       // Optical depth, in native world units. The stronger envelope
       // wins. A thin near clear zone keeps the immediate ground legible.
       // Move both horizontal thresholds 15% closer. Keep the vertical
       // component and the terrain-relative density integral unchanged.
       float r=max(0.,length(vec3(ray.xz/.85,ray.y))-600.)/8800.;
       float column=groundFog((frame[0].y+frame[1].y)*metresY,wp.y*metresY);
       float fog=1.-exp(-fogAmount*column*r*r);
       total=max(base,fog);
       blend=max(blend,smoothstep(0.,.04,fog));
    }
    vec3 clearInk=texelFetch(paletteTex,ivec2(index,0),0).rgb;
    if(role==4)clearInk=.5*(texelFetch(paletteTex,ivec2(137,0),0).rgb+texelFetch(paletteTex,ivec2(140,0),0).rgb);
    if(mean>0.){
       vec3 avg=vec3(0.);
       for(int k=0;k<4;k++)avg+=texelFetch(paletteTex,ivec2((lo&252)+k,0),0).rgb;
       clearInk=mix(clearInk,avg*.25,mean);
    }
    if(frame[13].w>0.)transmission=1.-total*blend;
    if(average)clearInk=.5*(clearInk+texelFetch(paletteTex,ivec2(odd?lo:hi,0),0).rgb);
    if(modulation!=1.||any(notEqual(shine,vec3(0.))))clearInk=clamp(clearInk*modulation+shine,0.,1.);
    color.rgb=mix(color.rgb,mix(clearInk,texelFetch(paletteTex,ivec2(174,0),0).rgb,total),blend);
 }
 // European snowfall uses the Gulf blowing veil with white ink.

 if(!water&&(effect==5||(effect==6&&frame[11].w>0.))){
    float drift=.76+.24*sin(dot(wp.xz,vec2(.00039,.00023))+frame[11].y*.25);
    float low=1.-smoothstep(80.,2900.,abs(wp.y));
    if(effect==5){
       // From above, leave the moving veil on distant low ground.
       float below=smoothstep(0.,900.,-ray.y);
       low*=mix(below,1.,frame[11].w);
    }
    float haze=amount*drift*low*smoothstep(300.,9300.,length(ray))*(1.-progress/15.);
    vec3 dust=mix(texelFetch(paletteTex,ivec2(174,0),0).rgb,effect==5?vec3(.91,.67,.36):vec3(1.),.64);
    color.rgb=mix(color.rgb,dust,min(.94,haze*(effect==6?.704:.64)));
 }
 color.a=mat&&detail[1].x==2.?.5:transmission;
}`
